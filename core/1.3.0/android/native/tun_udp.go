package libv2ray

import (
	"context"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xtls/xray-core/app/dispatcher"
	"github.com/xtls/xray-core/app/outbound"
	"github.com/xtls/xray-core/app/routing"
	"github.com/xtls/xray-core/app/stats"
	"github.com/xtls/xray-core/common"
	"github.com/xtls/xray-core/common/buf"
	c "github.com/xtls/xray-core/common/ctx"
	"github.com/xtls/xray-core/common/log"
	"github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/pipe"
	"github.com/xtls/xray-core/common/serial"
	"github.com/xtls/xray-core/common/session"
	"github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/proxy/freedom"
	"github.com/xtls/xray-core/proxy/hysteria"
	"github.com/xtls/xray-core/proxy/tun"
	vless "github.com/xtls/xray-core/proxy/vless/outbound"
)

// TUN captures its dispatcher at construction. Attach just that inbound before
// Start, leaving DNS, internal HTTP, health checks and all other inbounds alone.
func (x *CoreController) newMobileCore(ctx context.Context, config *core.Config) (*core.Instance, error) {
	var tunnels []*core.InboundHandlerConfig
	var other []*core.InboundHandlerConfig
	for _, in := range config.Inbound {
		if in.GetProxySettings().GetType() == serial.GetMessageType(&tun.Config{}) {
			tunnels = append(tunnels, in)
		} else {
			other = append(other, in)
		}
	}
	if len(tunnels) == 0 {
		return core.NewWithContext(ctx, config)
	}
	all := config.Inbound
	config.Inbound = other
	instance, err := core.NewWithContext(ctx, config)
	config.Inbound = all
	if err != nil {
		return nil, err
	}
	original := instance.Dispatcher
	defer func() { instance.Dispatcher = original }()
	udp := new(dispatcher.DefaultDispatcher)
	routes := &udpManager{Manager: instance.Outbound}
	udp.Init(routes, instance.Router, instance.Policy, instance.Stats, instance.FakeDNS)
	var health *tunHealth
	if handler := x.CallbackHandler; handler != nil {
		health = newTunHealth(ctx, func() { handler.OnEmitStatus(0, "tun-unanswered") })
	}
	instance.Dispatcher = tunDispatcher{original, udp, &x.udp, health}
	for _, in := range tunnels {
		if err := core.AddInboundHandler(instance, in); err != nil {
			_ = instance.Close()
			return nil, err
		}
	}
	return instance, nil
}

// Each branch needs its own mutable metadata. A distinct inbound name avoids
// re-binding sibling XUDP sessions on the server via a source-only global ID.
// The real source, TUN tag (including DNS rules) and sniffing policy stay intact.
func udpContext(ctx context.Context, dst net.Destination) context.Context {
	in := *session.InboundFromContext(ctx)
	in.Name = "chami-udp"
	ctx = c.ContextWithID(ctx, session.NewID())
	ctx = session.ContextWithInbound(ctx, &in)
	ctx = session.ContextWithOutbound(ctx, new(session.Outbound))
	ctx = session.ContextWithContent(ctx, &session.Content{SniffingRequest: session.ContentFromContext(ctx).SniffingRequest})
	return log.ContextWithAccessMessage(ctx, &log.AccessMessage{From: in.Source, To: dst, Status: log.AccessAccepted})
}

// This is a hint for choosing a quiet handoff point, not a delivery
// guarantee. Keep no packet data and never replay traffic on another route.
type udpActivity struct {
	last    atomic.Int64
	waiting atomic.Pointer[chan struct{}]
}

// Stop the old reader first. Canceling the entire instance first leaves
// a window where the TUN can dequeue packets after dispatch has stopped.
// Handler.Close is idempotent and only closes Xray's duplicate fd.
func (x *CoreController) prepareTunSwitch() {
	instance := x.coreInstance
	if instance == nil || instance.Inbound == nil {
		return
	}
	x.awaitUDPReply()
	for _, h := range instance.Inbound.ListHandlers(instance.Ctx) {
		if _, ok := h.Proxy.(*tun.Handler); ok {
			_ = h.Close()
		}
	}
}

// awaitUDPReply gives a recent in-flight datagram a short chance to return.
// Only the serial VPN worker calls it before an explicit server switch.
// Regular shutdown, recovery, and changes of routing policy never wait.
func (x *CoreController) awaitUDPReply() {
	a := &x.udp
	last := a.last.Load()
	if last == 0 || time.Now().UnixNano()-last >= int64(udpReplyGrace) {
		return
	}
	wake := make(chan struct{}, 1)
	a.waiting.Store(&wake)
	defer a.waiting.Store(nil)
	timer := time.NewTimer(12 * time.Millisecond)
	defer timer.Stop()
	for a.last.Load() != 0 {
		select {
		case <-wake:
		case <-timer.C:
			return
		}
	}
}

func (a *udpActivity) replied(sent int64) {
	if !a.last.CompareAndSwap(sent, 0) {
		return
	}
	if wake := a.waiting.Load(); wake != nil {
		select {
		case *wake <- struct{}{}:
		default:
		}
	}
}

type tunDispatcher struct {
	routing.Dispatcher
	udp      *dispatcher.DefaultDispatcher
	activity *udpActivity
	health   *tunHealth
}

// Only the UDP dispatcher's outbound selection is wrapped. Xray still owns
// sniffing, FakeDNS, rule order, balancers, and all transport implementations.
type udpManager struct {
	outbound.Manager
	cache sync.Map
}

func (m *udpManager) GetHandler(tag string) outbound.Handler {
	return m.wrap(m.Manager.GetHandler(tag))
}
func (m *udpManager) GetDefaultHandler() outbound.Handler {
	return m.wrap(m.Manager.GetDefaultHandler())
}

type udpHandler struct {
	outbound.Handler
	xudp bool
}

func (m *udpManager) wrap(h outbound.Handler) outbound.Handler {
	if h == nil {
		return nil
	}
	if v, ok := m.cache.Load(h); ok {
		return v.(outbound.Handler)
	}
	var wrapped outbound.Handler = h
	// Only share transports that preserve the peer address on every reply.
	// In particular a freedom redirect discards this information. A firewall
	// can also make decisions on the initial destination when opening a socket.
	if settings := h.ProxySettings(); settings != nil {
		config, _ := settings.GetInstance()
		switch v := config.(type) {
		case *freedom.Config:
			if v.DestinationOverride == nil && len(v.Firewall) == 0 {
				wrapped = &udpHandler{h, false}
			}
		case *hysteria.ClientConfig:
			wrapped = &udpHandler{h, false}
		case *vless.Config:
			if v.Multiplex == nil {
				wrapped = &udpHandler{h, true}
			}
		}
	}
	v, _ := m.cache.LoadOrStore(h, wrapped)
	return v.(outbound.Handler)
}

func (h *udpHandler) Dispatch(ctx context.Context, link *buf.Link) {
	b, ok := link.Writer.(*udpBranch)
	ob := session.OutboundFromContext(ctx)
	// VLESS treats 443 and DNS specially (Vision may reject 443 altogether).
	if ok && ob.Target == b.target && b.target.Address.Family().IsIP() &&
		b.target.Port != 53 && (!h.xudp || b.target.Port != 443) &&
		b.join(udpRoute{h, b.target.Address.Family()}, link.Reader) {
		return
	}
	h.Handler.Dispatch(ctx, link)
}

// A bounded cache per original TUN socket. Entries sharing a route reference
// the same writer. Give in-flight datagrams a short head start over eviction.
// DNS has its own branch and can take longer than a burst to resolve.
const (
	maxUDPDestinations = 128
	// Leave room for a primary and secondary resolver even when every
	// non-DNS destination is waiting for its first reply.
	udpResolverSlots    = 2
	maxUDPQueuedPackets = 256
	maxUDPQueuedBytes   = 64 * 1024
	udpReplyGrace       = 250 * time.Millisecond
	udpDNSGrace         = 5 * time.Second
)

type udpRoute struct {
	handler *udpHandler
	family  net.AddressFamily
}
type udpPeer struct {
	branch *udpBranch
	sent   time.Time
	// UDP has no request IDs here. Use the outstanding count only to
	// rank eviction candidates, never to accept or reject a datagram.
	pending uint16
	// Anchor the grace period to the start of the burst. Further writes
	// to silent destinations must not postpone admission indefinitely.
	pendingSince time.Time
}
type udpBatch struct {
	dst     net.Destination
	packets buf.MultiBuffer
}

type udpFlows struct {
	health                     *tunHealth
	activity                   *udpActivity
	mu                         sync.Mutex
	destinations               map[net.Destination]*udpPeer
	routes                     map[udpRoute]*udpBranch
	queue                      []udpBatch
	queuedPackets, queuedBytes int
	space                      chan struct{}
	idle                       *time.Timer
	replies                    sync.Mutex
	link                       *buf.Link
}
type udpBranch struct {
	flows  *udpFlows
	target net.Destination
	writer *pipe.Writer
	cancel context.CancelFunc
	route  udpRoute
	refs   int
}

func (d tunDispatcher) DispatchLink(ctx context.Context, first net.Destination, link *buf.Link) error {
	if first.Network != net.Network_UDP {
		if first.Network == net.Network_TCP {
			d.health.observeTCP(link)
		}
		return d.Dispatcher.DispatchLink(ctx, first, link)
	}
	f := &udpFlows{health: d.health, activity: d.activity, destinations: make(map[net.Destination]*udpPeer), routes: make(map[udpRoute]*udpBranch), link: link}
	defer f.close()
	for {
		mb, err := link.Reader.ReadMultiBuffer()
		for i, packet := range mb {
			target := first
			if packet.UDP != nil {
				target = *packet.UDP
			}
			if ctx.Err() != nil || !target.IsValid() || target.Network != net.Network_UDP || packet.IsEmpty() {
				packet.Release()
				continue
			}
			// Transfer the original single-packet slice to the pipe. Limit its
			// capacity so appending in another goroutine cannot touch the next packet.
			f.send(ctx, d.udp, target, mb[i:i+1:i+1])
		}
		if err != nil {
			return err
		}
	}
}

func (f *udpFlows) send(ctx context.Context, d routing.Dispatcher, dst net.Destination, packet buf.MultiBuffer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.destinations == nil || ctx.Err() != nil {
		buf.ReleaseMulti(packet)
		return
	}
	if peer := f.destinations[dst]; peer != nil {
		peer.write(packet)
		return
	}
	// DNS can use the reserved slots ahead of regular destinations. If
	// another resolver is waiting, preserve arrival order within its class.
	dns := dst.Port == 53
	if (len(f.queue) == 0 || (dns && f.queue[0].dst.Port != 53)) && f.trySlot(dns) == 0 {
		f.forward(ctx, d, dst, packet)
		return
	}
	f.enqueue(ctx, d, dst, packet)
}

// Called under mu. Only the pressure path allocates a backlog or a worker.
func (f *udpFlows) enqueue(ctx context.Context, d routing.Dispatcher, dst net.Destination, packet buf.MultiBuffer) {
	size := int(packet.Len())
	if f.queuedPackets+len(packet) > maxUDPQueuedPackets || f.queuedBytes+size > maxUDPQueuedBytes {
		buf.ReleaseMulti(packet)
		return
	}
	f.queuedPackets += len(packet)
	f.queuedBytes += size
	at := len(f.queue)
	for i := range f.queue {
		batch := &f.queue[i]
		if batch.dst == dst {
			batch.packets = append(batch.packets, packet...)
			return
		}
		if dst.Port == 53 && batch.dst.Port != 53 {
			at = i
			break
		}
	}
	f.queue = slices.Insert(f.queue, at, udpBatch{dst, packet})
	if len(f.queue) == 1 {
		go f.drain(ctx, d)
	}
}

func (f *udpFlows) drain(ctx context.Context, d routing.Dispatcher) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for len(f.queue) > 0 && f.destinations != nil && ctx.Err() == nil && f.makeRoom(ctx) {
		batch := f.queue[0]
		f.queue[0] = udpBatch{}
		f.queue = f.queue[1:]
		f.queuedPackets -= len(batch.packets)
		f.queuedBytes -= int(batch.packets.Len())
		f.forward(ctx, d, batch.dst, batch.packets)
	}
	f.clearQueue()
}

func (f *udpFlows) clearQueue() {
	for _, batch := range f.queue {
		buf.ReleaseMulti(batch.packets)
	}
	f.queue = nil
	f.queuedBytes, f.queuedPackets = 0, 0
}

func (f *udpFlows) forward(ctx context.Context, d routing.Dispatcher, dst net.Destination, packet buf.MultiBuffer) {
	if f.idle != nil {
		f.idle.Stop()
		f.idle = nil
	}
	child, cancel := context.WithCancel(udpContext(ctx, dst))
	// A datagram shorter than a uTP header cannot be a uTP handshake
	// or a QUIC Initial. Keep metadata sniffing, including FakeDNS.
	if packet[0].Len() < 20 {
		session.ContentFromContext(child).SniffingRequest.MetadataOnly = true
	}
	reader, writer := pipe.New(pipe.WithSizeLimit(64*1024), pipe.DiscardOverflow())
	b := &udpBranch{flows: f, target: dst, writer: writer, cancel: cancel, refs: 1}
	peer := &udpPeer{branch: b}
	f.destinations[dst] = peer
	go func() {
		defer b.finish()
		r := &udpReader{Reader: reader}
		defer r.Interrupt()
		_ = d.DispatchLink(child, dst, &buf.Link{Reader: r, Writer: b})
	}()
	peer.write(packet)
}

func (peer *udpPeer) write(packet buf.MultiBuffer) {
	now := time.Now()
	if peer.pending == 0 || now.Sub(peer.sent) >= udpReplyGrace {
		peer.pendingSince = now
		peer.pending = 0
	}
	peer.sent = now
	peer.branch.flows.health.sent(udpTraffic)
	if a := peer.branch.flows.activity; a != nil {
		a.last.Store(now.UnixNano())
	}
	peer.pending = uint16(min(65535, int(peer.pending)+len(packet)))
	_ = peer.branch.writer.WriteMultiBuffer(packet)
}

// pipe.Reader already supports deadlines. Avoid Xray's generic timeout
// wrapper spawning two goroutines for each read during sniffing.
type udpReader struct {
	*pipe.Reader
	counter stats.Counter
	mu      sync.Mutex
	pending buf.MultiBuffer
}

func (r *udpReader) SetUplinkCounter(c stats.Counter) { r.counter = c }
func (r *udpReader) ReadMultiBuffer() (buf.MultiBuffer, error) {
	return r.next(0)
}
func (r *udpReader) ReadMultiBufferTimeout(d time.Duration) (buf.MultiBuffer, error) {
	return r.next(d)
}

// Match TUN datagram boundaries even when the pipe coalesces a burst.
func (r *udpReader) next(d time.Duration) (buf.MultiBuffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pending) == 0 {
		var m buf.MultiBuffer
		var err error
		if d > 0 {
			m, err = r.Reader.ReadMultiBufferTimeout(d)
		} else {
			m, err = r.Reader.ReadMultiBuffer()
		}
		if err != nil || len(m) == 0 {
			return m, err
		}
		r.pending = m
	}
	packet := r.pending[:1:1]
	if len(r.pending) > 1 {
		r.pending = r.pending[1:]
	} else {
		r.pending = nil
	}
	if r.counter != nil {
		r.counter.Add(int64(packet.Len()))
	}
	return packet, nil
}
func (r *udpReader) Interrupt() {
	r.Reader.Interrupt()
	r.mu.Lock()
	r.pending = buf.ReleaseMulti(r.pending)
	r.mu.Unlock()
}

// Drain the sniffed prefix and any queued packets before the next write.
// The closed, bounded pipe never waits for more input. No socket I/O here.
func (b *udpBranch) join(key udpRoute, reader buf.Reader) bool {
	f := b.flows
	f.mu.Lock()
	defer f.mu.Unlock()
	if b.refs == 0 {
		return true
	}
	other := f.routes[key]
	if other == nil {
		b.route = key
		f.routes[key] = b
		return false
	}
	b.writer.Close()
	_ = buf.Copy(reader, other.writer)
	f.destinations[b.target].branch = other
	other.refs++
	f.notifySpace()
	b.refs = 0
	return true
}

// Claim a slot or report how long the oldest exchange is protected.
// Never hold up the TUN reader waiting for space.
func (f *udpFlows) trySlot(dns bool) time.Duration {
	if len(f.destinations) < maxUDPDestinations-udpResolverSlots || (dns && len(f.destinations) < maxUDPDestinations) {
		return 0
	}
	const (
		complete = iota
		shared
		inFlight
		recentDNS
	)
	var resolvers int
	now := time.Now()
	var cold net.Destination
	var oldest *udpPeer
	var oldestAt time.Time
	var rank int
	for dst, p := range f.destinations {
		if dst.Port == 53 {
			resolvers++
		}
		// A shared transport stays open and can still accept full-cone
		// replies from an evicted peer. Never close its last reference early.
		priority := inFlight
		switch {
		// A new resolver can reuse a finished DNS slot. Keep outstanding
		// queries protected, even if a different resolver has become active.
		case dst.Port == 53 && (!dns || p.pending > 0) && now.Sub(p.sent) < udpDNSGrace:
			priority = recentDNS
		case p.pending == 0:
			priority = complete
		case p.branch.refs > 1 && p.branch.route.handler != nil:
			priority = shared
		}
		at := p.sent
		if priority == inFlight || (priority == recentDNS && p.pending > 0) {
			at = p.pendingSince
		}
		if oldest == nil || priority < rank || (priority == rank && at.Before(oldestAt)) {
			cold, oldest, oldestAt, rank = dst, p, at, priority
		}
	}
	if len(f.destinations) < maxUDPDestinations && len(f.destinations)-resolvers < maxUDPDestinations-udpResolverSlots {
		return 0
	}
	if wait := udpReplyGrace - now.Sub(oldestAt); wait > 0 && rank >= inFlight && oldest.pending != 0 {
		return wait
	}
	delete(f.destinations, cold)
	b := oldest.branch
	b.refs--
	if b.refs == 0 {
		b.stop()
	}
	return 0
}

// Only the pressure worker waits, with the lock released. Re-evaluate the
// candidates on a reply, route shutdown or timeout.
func (f *udpFlows) makeRoom(ctx context.Context) bool {
	for {
		// A DNS query may have moved to the front while the lock was released.
		wait := f.trySlot(len(f.queue) > 0 && f.queue[0].dst.Port == 53)
		if wait == 0 {
			return true
		}
		ready := make(chan struct{})
		f.space = ready
		f.mu.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-ready:
		case <-timer.C:
		case <-ctx.Done():
		}
		timer.Stop()
		f.mu.Lock()
		f.space = nil
		if f.destinations == nil || ctx.Err() != nil {
			return false
		}
	}
}

// Called with mu held. Only the pressure worker can wait for a slot.
func (f *udpFlows) notifySpace() {
	if f.space != nil {
		close(f.space)
		f.space = nil
	}
}

func (b *udpBranch) stop() {
	if b.flows.routes[b.route] == b {
		delete(b.flows.routes, b.route)
	}
	b.writer.Interrupt()
	b.cancel()
}

func (b *udpBranch) finish() {
	f := b.flows
	f.mu.Lock()
	defer f.mu.Unlock()
	b.stop()
	if b.refs == 0 {
		return
	}
	for dst, peer := range f.destinations {
		if peer.branch == b {
			delete(f.destinations, dst)
		}
	}
	b.refs = 0
	f.notifySpace()
	if len(f.destinations) == 0 && f.idle == nil {
		f.idle = time.AfterFunc(time.Second, func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.destinations != nil && len(f.destinations) == 0 {
				_ = common.Interrupt(f.link.Reader)
			}
		})
	}
}
func (f *udpFlows) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.idle != nil {
		f.idle.Stop()
	}
	for _, p := range f.destinations {
		if p.branch.refs > 0 {
			p.branch.refs = 0
			p.branch.stop()
		}
	}
	f.destinations = nil
	f.clearQueue()
	f.notifySpace()
}

func (b *udpBranch) WriteMultiBuffer(mb buf.MultiBuffer) error {
	f := b.flows
	f.replies.Lock()
	defer f.replies.Unlock()
	// Recheck ownership after waiting for the preceding TUN write. A canceled
	// handler can still have an asynchronous DNS or UDP response on its way.
	f.mu.Lock()
	if b.refs == 0 || f.destinations == nil {
		f.mu.Unlock()
		buf.ReleaseMulti(mb)
		return io.ErrClosedPipe
	}
	var replied int64
	var answered bool
	valid := mb[:0]
	for _, p := range mb {
		if p.UDP == nil || p.UDP.Address.Family().IsDomain() {
			p.UDP = &b.target
		}
		// Preserve unsolicited full-cone replies from unknown peers. Never let a
		// previous route claim an address already assigned to another branch.
		if peer := f.destinations[*p.UDP]; peer != nil {
			if peer.branch != b {
				p.Release()
				continue
			}
			if peer.pending > 0 {
				answered = true
				peer.pending--
				if peer.pending == 0 {
					replied = max(replied, peer.sent.UnixNano())
					f.notifySpace()
				}
			}
		}
		valid = append(valid, p)
	}
	f.mu.Unlock()
	if len(valid) == 0 {
		return nil
	}
	err := f.link.Writer.WriteMultiBuffer(valid)
	if err == nil && answered {
		f.health.answered(udpTraffic)
		if replied != 0 && f.activity != nil {
			f.activity.replied(replied)
		}
	}
	return err
}
