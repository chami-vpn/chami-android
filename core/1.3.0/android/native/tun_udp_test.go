package libv2ray

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xtls/xray-core/app/routing"
	"github.com/xtls/xray-core/common/buf"
	xn "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/pipe"
	"github.com/xtls/xray-core/common/session"
	"github.com/xtls/xray-core/common/xudp"
	"github.com/xtls/xray-core/proxy/tun"
)

type testTUN struct {
	tun.Tun
	replies chan []byte
}

func (m testTUN) WritePacket(h, p []byte) error {
	m.replies <- append(append([]byte{}, h...), p...)
	return nil
}

// Synthetic IPv4 datagrams from one Android app. X shares its IP with A,
// but must never reach either echo service. N exercises the TUN DNS rule.
func udpFixturePacket(ch byte, port uint16, id byte) []byte {
	b := make([]byte, 30)
	b[0], b[3], b[8], b[9] = 0x45, 30, 64, 17
	copy(b[12:], []byte{10, 0, 0, 2, 198, 51, 100, 23})
	if ch == 'B' {
		b[19] = 24
	}
	binary.BigEndian.PutUint16(b[20:], port)
	dest := 18081
	if ch == 'X' {
		dest = 443
	}
	if ch == 'N' {
		dest = 53
	}
	binary.BigEndian.PutUint16(b[22:], uint16(dest))
	b[25], b[28], b[29] = 10, id, ch
	return b
}

// Both socket tests bind the client and echo servers to IPv4 loopback.
// macOS can lose local replies on dual-stack wildcard sockets under load.
func TestTunUDPDestinations(t *testing.T) {
	var forbidden atomic.Int32
	server := func(tag byte) string {
		c, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		go func() {
			b := make([]byte, 1500)
			for {
				n, a, err := c.ReadFrom(b)
				if err != nil {
					return
				}
				if n == 2 && b[1] == 'X' {
					forbidden.Add(1)
				}
				c.WriteTo(append([]byte{tag}, b[:n]...), a)
			}
		}()
		return c.LocalAddr().String()
	}
	raw := fmt.Sprintf(`{
 "log":{"loglevel":"none"},
 "inbounds":[{"tag":"tun","protocol":"tun","settings":{"mtu":1500},"sniffing":{"enabled":true,"destOverride":["http","tls","quic"],"routeOnly":true}}],
 "outbounds":[
 {"tag":"proxy","protocol":"freedom","sendThrough":"127.0.0.1","settings":{"redirect":"%s"}},
 {"tag":"direct","protocol":"freedom","sendThrough":"127.0.0.1","settings":{"redirect":"%s"}},
 {"tag":"dns","protocol":"freedom","sendThrough":"127.0.0.1","settings":{"redirect":"%s"}},
 {"tag":"block","protocol":"blackhole"}],
 "routing":{"rules":[
 {"type":"field","inboundTag":["tun"],"port":53,"outboundTag":"dns"},
 {"type":"field","ip":["198.51.100.24/32"],"outboundTag":"direct"},
 {"type":"field","network":"udp","port":443,"outboundTag":"block"}]}}`, server('P'), server('D'), server('N'))
	cfg, err := buildMobileConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	x, err := new(CoreController).newMobileCore(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	h, err := x.Inbound.GetHandler(x.Ctx, "tun")
	if err != nil {
		t.Fatal(err)
	}
	m := testTUN{replies: make(chan []byte, 512)}
	stack, err := tun.NewStack(x.Ctx, tun.StackOptions{Tun: m, MTU: 1500, IdleTimeout: 30 * time.Second}, h.Proxy.(*tun.Handler))
	if err != nil {
		t.Fatal(err)
	}
	defer stack.Close()
	for i, seq := range []string{"ABNXBAN", "BXANA", "XANBA", "NABXA", strings.Repeat("ABNXBAN", 25)} {
		port := uint16(40100 + i)
		expected := map[byte]byte{}
		for j := range seq {
			ch := seq[j]
			if ch != 'X' {
				expected[byte(j)] = map[byte]byte{'A': 'P', 'B': 'D', 'N': 'N'}[ch]
			}
			stack.Input(udpFixturePacket(ch, port, byte(j)))
		}
		timeout := time.After(3 * time.Second)
		for len(expected) > 0 {
			select {
			case reply := <-m.replies:
				if len(reply) != 31 {
					t.Fatalf("invalid UDP reply length %d", len(reply))
				}
				id := reply[29]
				if expected[id] != reply[28] {
					t.Fatalf("sequence %d reply %d via %c, expected %q", i, id, reply[28], expected[id])
				}
				original := udpFixturePacket(seq[id], port, id)
				if string(reply[12:16]) != string(original[16:20]) || string(reply[16:20]) != string(original[12:16]) || string(reply[20:22]) != string(original[22:24]) || string(reply[22:24]) != string(original[20:22]) {
					t.Fatal("incorrect UDP return address")
				}
				delete(expected, id)
			case <-timeout:
				t.Fatalf("sequence %d missing %d replies", i, len(expected))
			}
		}
	}
	select {
	case <-m.replies:
		t.Error("unexpected UDP reply")
	case <-time.After(300 * time.Millisecond):
	}
	if forbidden.Load() != 0 {
		t.Error("blocked datagram reached local outbound")
	}
}

func TestTunUDPBranchContext(t *testing.T) {
	src := xn.UDPDestination(xn.ParseAddress("10.0.0.2"), 31001)
	ctx := session.ContextWithInbound(context.Background(), &session.Inbound{Name: "tun", Source: src, Tag: "tun"})
	ctx = session.ContextWithContent(ctx, &session.Content{SniffingRequest: session.SniffingRequest{Enabled: true, RouteOnly: true}})
	a := udpContext(ctx, xn.UDPDestination(xn.ParseAddress("198.51.100.23"), 53))
	b := udpContext(ctx, xn.UDPDestination(xn.ParseAddress("198.51.100.23"), 443))
	if session.InboundFromContext(a).Source != src || session.InboundFromContext(a).Tag != "tun" || !session.ContentFromContext(a).SniffingRequest.RouteOnly {
		t.Fatal("lost TUN metadata")
	}
	if session.ContentFromContext(a) == session.ContentFromContext(b) || session.OutboundFromContext(a) == session.OutboundFromContext(b) {
		t.Fatal("shared mutable state")
	}
	if xudp.GetGlobalID(a) != [8]byte{} || xudp.GetGlobalID(b) != [8]byte{} {
		t.Fatal("source-only XUDP ID could rejoin two destinations")
	}
}

// Inject at the TUN handler boundary so local loopback echoes can stand in for
// two real peers. The IP stack intentionally refuses packets to loopback.
type udpTestConn struct {
	net.Conn
	buf.Reader
	buf.Writer
}

func (c *udpTestConn) RemoteAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4(10, 0, 0, 2), Port: 41233}
}
func (c *udpTestConn) Close() error { c.Reader.(*pipe.Reader).Interrupt(); return nil }

func TestTunUDPSameRoute(t *testing.T) {
	echo := func() xn.Destination {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		go func() {
			var data [16]byte
			for {
				n, peer, err := conn.ReadFromUDP(data[:])
				if err != nil {
					return
				}
				binary.BigEndian.PutUint16(data[n:], uint16(peer.Port))
				_, _ = conn.WriteToUDP(data[:n+2], peer)
			}
		}()
		return xn.DestinationFromAddr(conn.LocalAddr())
	}
	a, b, c := echo(), echo(), echo()
	cfg, err := buildMobileConfig(fmt.Sprintf(`{"log":{"loglevel":"none"},"inbounds":[{"tag":"tun","protocol":"tun","settings":{"mtu":1500},"sniffing":{"enabled":true,"destOverride":["quic"],"routeOnly":true}}],"outbounds":[{"tag":"one","protocol":"freedom","sendThrough":"127.0.0.1"},{"tag":"two","protocol":"freedom","sendThrough":"127.0.0.1"}],"routing":{"rules":[{"type":"field","port":%d,"outboundTag":"two"}]}}`, c.Port))
	if err != nil {
		t.Fatal(err)
	}
	x, err := new(CoreController).newMobileCore(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	h, err := x.Inbound.GetHandler(x.Ctx, "tun")
	if err != nil {
		t.Fatal(err)
	}
	input, send := pipe.New()
	recv, output := pipe.New()
	conn := &udpTestConn{Reader: input, Writer: output}
	done := make(chan struct{})
	go func() { defer close(done); h.Proxy.(*tun.Handler).HandleConnection(conn, a) }()
	defer func() {
		send.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("TUN did not close")
		}
		recv.Interrupt()
	}()
	var ports []uint16
	start := time.Now()
	for i, peer := range []xn.Destination{a, b, c, b, a, c} {
		p := buf.New()
		p.UDP = &peer
		p.Write([]byte{byte(i), 1})
		if err := send.WriteMultiBuffer(buf.MultiBuffer{p}); err != nil {
			t.Fatal(err)
		}
		mb, err := recv.ReadMultiBufferTimeout(time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if len(mb) != 1 || mb[0].UDP == nil || *mb[0].UDP != peer || mb[0].Len() != 4 || mb[0].Byte(0) != byte(i) {
			buf.ReleaseMulti(mb)
			t.Fatalf("incorrect reply for %d", i)
		}
		ports = append(ports, binary.BigEndian.Uint16(mb[0].Bytes()[2:]))
		buf.ReleaseMulti(mb)
	}
	if ports[0] != ports[1] || ports[0] == ports[2] || ports[3] != ports[1] || ports[4] != ports[0] || ports[5] != ports[2] {
		t.Fatalf("source ports per route: %v", ports)
	}
	t.Logf("6 short datagrams: %s", time.Since(start))
}

// Keep every branch open until the adapter releases it. No OS packet loss or
// ephemeral port limits should influence cache and timeout regression tests.
type testUDPRoute struct {
	routing.Dispatcher
	seen chan xn.Destination
	live atomic.Int32
}

func (d *testUDPRoute) DispatchLink(ctx context.Context, dst xn.Destination, link *buf.Link) error {
	d.live.Add(1)
	defer d.live.Add(-1)
	for {
		mb, err := link.Reader.ReadMultiBuffer()
		if err != nil {
			return err
		}
		for _, p := range mb {
			correct := p.UDP != nil && *p.UDP == dst && session.ContentFromContext(ctx).SniffingRequest.MetadataOnly == (p.Len() < 20)
			p.Release()
			if correct {
				d.seen <- dst
			} else {
				d.seen <- xn.Destination{}
			}
		}
	}
}
func TestUDPBoundedRouteCache(t *testing.T) {
	ctx := session.ContextWithInbound(context.Background(), &session.Inbound{Name: "tun", Tag: "tun"})
	ctx = session.ContextWithContent(ctx, &session.Content{SniffingRequest: session.SniffingRequest{Enabled: true}})
	f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), routes: make(map[udpRoute]*udpBranch), link: &buf.Link{}}
	defer f.close()
	d := &testUDPRoute{seen: make(chan xn.Destination, 1)}
	send := func(port uint16, size int32) {
		t.Helper()
		dst := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), xn.Port(port))
		p := buf.New()
		p.UDP = &dst
		p.Extend(size)
		f.send(ctx, d, dst, buf.MultiBuffer{p})
		select {
		case got := <-d.seen:
			if got != dst {
				t.Fatalf("incorrect destination or sniffing for %v", dst)
			}
		case <-time.After(time.Second):
			t.Fatalf("lost packet to %v", dst)
		}
		f.mu.Lock()
		n := len(f.destinations)
		f.mu.Unlock()
		if n > maxUDPDestinations {
			t.Fatalf("unbounded cache: %d", n)
		}
	}
	for i := 0; i < maxUDPDestinations*2; i++ {
		send(uint16(22000+i), 12)
	}
	send(53, 32)
	send(22000, 2)
	send(443, 1200)
	f.close()
	deadline := time.Now().Add(time.Second)
	for d.live.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if n := d.live.Load(); n != 0 {
		t.Fatalf("%d branches still live", n)
	}
}

func TestTunUDPBurstBoundaries(t *testing.T) {
	reader, writer := pipe.New()
	r := &udpReader{Reader: reader}
	defer r.Interrupt()
	var burst buf.MultiBuffer
	for i := 0; i < 8; i++ {
		burst = append(burst, buf.FromBytes([]byte{byte(i), 1}))
	}
	if err := writer.WriteMultiBuffer(burst); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	for i := 0; i < 8; i++ {
		var m buf.MultiBuffer
		var err error
		if i == 0 {
			m, err = r.ReadMultiBufferTimeout(time.Second)
		} else {
			m, err = r.ReadMultiBuffer()
		}
		ok := err == nil && len(m) == 1 && cap(m) == 1 && m[0].Byte(0) == byte(i)
		buf.ReleaseMulti(m)
		if !ok {
			t.Fatalf("unexpected datagram at index %d (%v)", i, err)
		}
	}
	if m, err := r.ReadMultiBuffer(); err == nil || len(m) != 0 {
		buf.ReleaseMulti(m)
		t.Fatal("expected end of closed queue")
	}
}

// Preserve outstanding requests even when their first replies are slower
// than a burst of independent destinations on the same socket.
func TestUDPSlotPressure(t *testing.T) {
	ctx := session.ContextWithInbound(context.Background(), &session.Inbound{Name: "tun", Tag: "tun"})
	ctx = session.ContextWithContent(ctx, &session.Content{})
	incoming, output := pipe.New()
	defer incoming.Interrupt()
	f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), routes: make(map[udpRoute]*udpBranch), link: &buf.Link{Writer: output}}
	defer f.close()
	d := &testUDPRoute{seen: make(chan xn.Destination, 1)}
	send := func(port xn.Port) *udpBranch {
		t.Helper()
		dst := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), port)
		pkt := buf.FromBytes([]byte{1, 2})
		pkt.UDP = &dst
		f.send(ctx, d, dst, buf.MultiBuffer{pkt})
		select {
		case got := <-d.seen:
			if got != dst {
				t.Fatal("unexpected destination", got)
			}
		case <-time.After(time.Second):
			t.Fatal("missing destination", dst)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.destinations) > maxUDPDestinations {
			t.Fatal("UDP cache grew past its bound")
		}
		return f.destinations[dst].branch
	}
	reply := func(b *udpBranch) {
		t.Helper()
		if err := b.WriteMultiBuffer(buf.MultiBuffer{buf.FromBytes([]byte{7})}); err != nil {
			t.Fatal(err)
		}
		m, err := incoming.ReadMultiBufferTimeout(time.Second)
		defer buf.ReleaseMulti(m)
		if err != nil || len(m) != 1 || m[0].UDP == nil || *m[0].UDP != b.target || m[0].Byte(0) != 7 {
			t.Fatalf("missing or misdirected reply to %v: %v", b.target, err)
		}
	}
	dns := send(53)
	slow := send(21000)
	// Two datagrams were sent before the first reply. Do not treat
	// this peer as finished while there are better eviction candidates.
	pair := send(20999)
	send(20999)
	reply(pair)
	old := send(21001)
	reply(old)
	for i := 2; i < maxUDPDestinations+48; i++ {
		reply(send(xn.Port(21000 + i)))
	}
	if send(53) != dns || send(21000) != slow {
		t.Fatal("evicted a request before its first reply")
	}
	reply(dns)
	reply(slow)
	reply(pair)
	current := send(21001)
	if current == old {
		t.Fatal("oldest completed request was never replaced")
	}
	stale := func(b *udpBranch) {
		t.Helper()
		_ = b.WriteMultiBuffer(buf.MultiBuffer{buf.FromBytes([]byte{99})})
		m, err := incoming.ReadMultiBufferTimeout(10 * time.Millisecond)
		defer buf.ReleaseMulti(m)
		if len(m) != 0 || err != buf.ErrReadTimeout {
			t.Fatalf("received stale reply for %v", b.target)
		}
	}
	stale(old)
	reply(current)
	f.close()
	stale(current)
}

// A full socket must wake when the first reply arrives or the VPN stops.
// No network or scheduler-dependent packet ordering is needed here.
func TestUDPSlotWakeup(t *testing.T) {
	for _, event := range []string{"reply", "cancel", "close"} {
		t.Run(event, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r, w := pipe.New()
			defer r.Interrupt()
			f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{Writer: w}}
			defer f.close()
			addr := xn.ParseAddress("198.51.100.23")
			_, writer := pipe.New()
			branch := &udpBranch{flows: f, refs: maxUDPDestinations, writer: writer, cancel: func() {}}
			now := time.Now()
			for i := 0; i < maxUDPDestinations; i++ {
				dst := xn.UDPDestination(addr, xn.Port(17000+i))
				f.destinations[dst] = &udpPeer{sent: now, pendingSince: now, branch: branch, pending: 1}
			}
			done := make(chan bool, 1)
			go func() {
				f.mu.Lock()
				defer f.mu.Unlock()
				done <- f.makeRoom(ctx)
			}()
			deadline := time.Now().Add(time.Second)
			for {
				f.mu.Lock()
				waiting := f.space != nil
				f.mu.Unlock()
				if waiting {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("did not wait for outstanding replies")
				}
				time.Sleep(time.Millisecond)
			}
			dst := xn.UDPDestination(addr, 17003)
			switch event {
			case "reply":
				p := buf.FromBytes([]byte{7})
				p.UDP = &dst
				if err := branch.WriteMultiBuffer(buf.MultiBuffer{p}); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				cancel()
			case "close":
				f.close()
			}
			select {
			case ok := <-done:
				if ok != (event == "reply") {
					t.Fatalf("incorrect slot result %v", ok)
				}
			case <-time.After(time.Second):
				t.Fatal("stuck waiting for a slot")
			}
			if event == "reply" && (len(f.destinations) != maxUDPDestinations-1 || f.destinations[dst] != nil) {
				t.Fatal("wrong peer evicted")
			}
		})
	}
}

func TestUDPSharedReplyOwnership(t *testing.T) {
	r, w := pipe.New()
	defer r.Interrupt()
	f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{Writer: w}}
	old, current := &udpBranch{flows: f, refs: 1}, &udpBranch{flows: f, refs: 1}
	dst := xn.UDPDestination(xn.ParseAddress("198.51.100.24"), 17000)
	f.destinations[dst] = &udpPeer{branch: current, pending: 1}
	other := xn.UDPDestination(xn.ParseAddress("198.51.100.25"), 17000)
	f.destinations[other] = &udpPeer{branch: old, pending: 1}
	bad, ok := buf.FromBytes([]byte{1}), buf.FromBytes([]byte{2})
	bad.UDP, ok.UDP = &dst, &other
	if err := old.WriteMultiBuffer(buf.MultiBuffer{bad, ok}); err != nil {
		t.Fatal(err)
	}
	m, err := r.ReadMultiBufferTimeout(time.Second)
	defer buf.ReleaseMulti(m)
	if err != nil || len(m) != 1 || m[0].Byte(0) != 2 || f.destinations[dst].pending != 1 || f.destinations[other].pending != 0 {
		t.Fatal("wrong branch acknowledged a reply")
	}
}

// A socket with many silent destinations must still forward DNS and traffic
// to previously routed peers. Use virtual time so no scheduler jitter can
// change the result, and check that all deferred packets eventually leave.
func TestUDPBusySocket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := session.ContextWithInbound(context.Background(), &session.Inbound{Name: "tun", Tag: "tun"})
		ctx = session.ContextWithContent(ctx, &session.Content{})
		r, out := pipe.New()
		defer r.Interrupt()
		f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{Writer: out}}
		defer f.close()
		d := &testUDPRoute{seen: make(chan xn.Destination, 512)}
		send := func(port xn.Port) {
			dst := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), port)
			p := buf.FromBytes([]byte{1, 2})
			p.UDP = &dst
			f.send(ctx, d, dst, buf.MultiBuffer{p})
		}
		start := time.Now()
		for i := 0; i < 256; i++ {
			send(xn.Port(20000 + i))
		}
		send(53)
		send(20025)
		synctest.Wait()
		counts := map[xn.Port]int{}
		for len(d.seen) > 0 {
			counts[(<-d.seen).Port]++
		}
		if delta := time.Since(start); delta > 10*time.Millisecond || counts[53] != 1 || counts[20025] != 2 {
			t.Fatalf("delay %v, DNS=%d, existing=%d", delta, counts[53], counts[20025])
		}
		// Two busy resolvers occupy the reserved slots. Check both orders
		// of events: a third query just before and just after a reply.
		first := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), 53)
		second := xn.UDPDestination(xn.ParseAddress("198.51.100.24"), 53)
		third := xn.UDPDestination(xn.ParseAddress("198.51.100.25"), 53)
		query := func(dst xn.Destination) {
			p := buf.FromBytes([]byte{7, 2})
			p.UDP = &dst
			f.send(ctx, d, dst, buf.MultiBuffer{p})
			synctest.Wait()
		}
		expect := func(dst xn.Destination) {
			t.Helper()
			select {
			case got := <-d.seen:
				if got != dst {
					t.Fatal("wrong DNS peer", got)
				}
			default:
				t.Fatal("delayed DNS during resolver change", dst)
			}
		}
		reply := func(dst xn.Destination) {
			t.Helper()
			f.mu.Lock()
			peer := f.destinations[dst]
			f.mu.Unlock()
			if peer == nil {
				t.Fatal("replaced a busy resolver")
			}
			if err := peer.branch.WriteMultiBuffer(buf.MultiBuffer{buf.FromBytes([]byte{7})}); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		query(second)
		expect(second)
		query(third)
		if len(d.seen) != 0 {
			t.Fatal("evicted an outstanding request")
		}
		reply(first)
		expect(third)
		reply(second)
		query(first)
		expect(first)
		f.mu.Lock()
		ok := f.destinations[second] == nil && f.destinations[third] != nil && len(f.destinations) <= maxUDPDestinations
		f.mu.Unlock()
		if !ok {
			t.Fatal("replaced an active resolver or exceeded the cache bound")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		for len(d.seen) > 0 {
			counts[(<-d.seen).Port]++
		}
		if len(counts) != 257 {
			t.Fatalf("reached %d of 257 destinations", len(counts))
		}
	})
}

// A burst can arrive between a route closing and the pressure worker
// resuming. Never let a later packet open the same peer ahead of the queue.
func TestUDPQueueOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := session.ContextWithInbound(context.Background(), &session.Inbound{Name: "tun", Tag: "tun"})
		ctx = session.ContextWithContent(ctx, &session.Content{})
		d := &testUDPRoute{seen: make(chan xn.Destination, 512)}
		f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{}}
		defer f.close()
		dst := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), 20201)
		send := func(target xn.Destination, id byte) {
			p := buf.FromBytes([]byte{id, 2})
			p.UDP = &target
			f.send(ctx, d, target, buf.MultiBuffer{p})
		}
		f.queue = []udpBatch{{dst, buf.MultiBuffer{buf.FromBytes([]byte{1, 2})}}}
		f.queuedBytes = 2
		f.queuedPackets = 1
		send(dst, 2)
		synctest.Wait()
		if len(d.seen) != 0 || len(f.queue) != 1 || len(f.queue[0].packets) != 2 || f.queue[0].packets[1].Byte(0) != 2 {
			t.Fatal("later packet bypassed its queued peer")
		}
		for i := 0; i < 512; i++ {
			send(dst, 3)
		}
		if f.queuedPackets != maxUDPQueuedPackets || f.queuedBytes != 2*maxUDPQueuedPackets {
			t.Fatal("packet limit not enforced")
		}
		f.close()
		if len(f.queue) != 0 || f.queuedBytes != 0 || f.queuedPackets != 0 {
			t.Fatal("retained packets after close")
		}
	})
}

func TestUDPBacklogByteLimit(t *testing.T) {
	ctx := session.ContextWithInbound(context.Background(), &session.Inbound{Name: "tun", Tag: "tun"})
	ctx = session.ContextWithContent(ctx, &session.Content{})
	dst := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), 20201)
	f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), queue: []udpBatch{{dst: dst}}}
	defer f.close()
	for i := 0; i < maxUDPQueuedBytes/1024+1; i++ {
		pkt := buf.NewWithSize(1024)
		pkt.Extend(1024)
		pkt.UDP = &dst
		f.send(ctx, nil, dst, buf.MultiBuffer{pkt})
		if i == maxUDPQueuedBytes/1024 && pkt.Cap() != 0 {
			t.Fatal("overflow packet was not released")
		}
	}
	if f.queuedBytes != maxUDPQueuedBytes || f.queuedPackets != maxUDPQueuedBytes/1024 {
		t.Fatal("byte limit not enforced")
	}
	first := f.queue[0].packets[0]
	f.close()
	if first.Cap() != 0 {
		t.Fatal("retained buffer after close")
	}
}

// A manual switch should leave time for a recent reply to reach the TUN,
// but an idle socket or a silent server must never stall the switch.
func TestUDPSwitch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := new(CoreController)
		recv, output := pipe.New()
		defer recv.Interrupt()
		upstream, writer := pipe.New()
		defer upstream.Interrupt()
		dst := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), 18081)
		f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{Writer: output}, activity: &x.udp}
		b := &udpBranch{flows: f, refs: 1, writer: writer, target: dst, cancel: func() {}}
		f.destinations[dst] = &udpPeer{branch: b}
		defer f.close()
		send := func() {
			f.send(context.Background(), nil, dst, buf.MultiBuffer{buf.FromBytes([]byte{7})})
		}
		wait := func() time.Duration {
			start := time.Now()
			x.awaitUDPReply()
			return time.Since(start)
		}
		if wait() != 0 {
			t.Fatal("delayed an idle switch")
		}
		send()
		go func() {
			time.Sleep(2 * time.Millisecond)
			_ = b.WriteMultiBuffer(buf.MultiBuffer{buf.FromBytes([]byte{9})})
		}()
		if d := wait(); d != 2*time.Millisecond {
			t.Errorf("did not hand off on reply: %v", d)
		}
		m, err := recv.ReadMultiBufferTimeout(time.Millisecond)
		defer buf.ReleaseMulti(m)
		if err != nil || len(m) != 1 || m[0].Byte(0) != 9 {
			t.Fatal("reply lost at switch")
		}
		if wait() != 0 {
			t.Fatal("delayed a completed exchange")
		}
		send()
		if d := wait(); d <= 0 || d > 15*time.Millisecond {
			t.Fatalf("unbounded wait for silent peer: %v", d)
		}
		time.Sleep(time.Second)
		if wait() != 0 {
			t.Fatal("waited for stale traffic")
		}
	})
}

func TestUDPSwitchDetachesOnlyTUN(t *testing.T) {
	cfg, err := buildMobileConfig(`{"log":{"loglevel":"none"},"inbounds":[{"tag":"app-tun","protocol":"tun","settings":{"mtu":1500}},{"tag":"local","protocol":"http","listen":"127.0.0.1","port":19834}],"outbounds":[{"tag":"one","protocol":"freedom"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	x := new(CoreController)
	instance, err := x.newMobileCore(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Close()
	x.coreInstance = instance
	tunIn, err := instance.Inbound.GetHandler(instance.Ctx, "app-tun")
	if err != nil {
		t.Fatal(err)
	}
	local, err := instance.Inbound.GetHandler(instance.Ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	x.prepareTunSwitch()
	if tunIn.Ctx.Err() == nil || local.Ctx.Err() != nil || instance.Ctx.Err() != nil {
		t.Fatal("the old TUN must stop reading before teardown of other components")
	}
	if err := instance.Close(); err != nil {
		t.Fatal(err)
	}
}

// A shared transport preserves the sender address. Reclaim a slot without
// destroying that transport or losing a late reply from the evicted peer.
func TestUDPSharedSlot(t *testing.T) {
	recv, out := pipe.New()
	defer recv.Interrupt()
	_, w := pipe.New()
	f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{Writer: out}}
	defer f.close()
	addr := xn.ParseAddress("198.51.100.23")
	b := &udpBranch{flows: f, refs: maxUDPDestinations, route: udpRoute{handler: &udpHandler{}}, writer: w, cancel: func() {}}
	now := time.Now()
	for i := 0; i < maxUDPDestinations; i++ {
		dst := xn.UDPDestination(addr, xn.Port(20000+i))
		f.destinations[dst] = &udpPeer{branch: b, sent: now.Add(time.Duration(i)*time.Microsecond - time.Millisecond), pendingSince: now, pending: 1}
	}
	if delay := f.trySlot(false); delay != 0 {
		t.Fatalf("shared route blocked dispatch for %s", delay)
	}
	first := xn.UDPDestination(addr, 20000)
	if f.destinations[first] != nil || b.refs != maxUDPDestinations-1 {
		t.Fatal("failed to release oldest shared peer")
	}
	pkt := buf.FromBytes([]byte{74})
	pkt.UDP = &first
	if err := b.WriteMultiBuffer(buf.MultiBuffer{pkt}); err != nil {
		t.Fatal(err)
	}
	mb, err := recv.ReadMultiBufferTimeout(time.Second)
	defer buf.ReleaseMulti(mb)
	if err != nil || len(mb) != 1 || mb[0].UDP == nil || *mb[0].UDP != first || mb[0].Byte(0) != 74 {
		t.Fatal("lost late reply from shared peer")
	}
}

// A continuous stream of writes to silent, independent peers must not
// extend the protected interval forever and starve every new address.
func TestUDPBusyPeerDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := session.ContextWithInbound(context.Background(), &session.Inbound{Name: "tun", Tag: "tun"})
		ctx = session.ContextWithContent(ctx, &session.Content{})
		f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{}}
		defer f.close()
		d := &testUDPRoute{seen: make(chan xn.Destination, 1024)}
		send := func(port xn.Port) {
			dst := xn.UDPDestination(xn.ParseAddress("198.51.100.23"), port)
			p := buf.FromBytes([]byte{1, 2})
			p.UDP = &dst
			f.send(ctx, d, dst, buf.MultiBuffer{p})
		}
		for i := 0; i < 4; i++ {
			for j := 0; j < 126; j++ {
				send(xn.Port(20000 + j))
			}
			if i == 0 {
				send(30000)
			}
			time.Sleep(100 * time.Millisecond)
		}
		synctest.Wait()
		for len(d.seen) > 0 {
			if (<-d.seen).Port == 30000 {
				return
			}
		}
		t.Error("a busy socket indefinitely postponed a new route")
	})
}

// UDP replies are not one-for-one. An active stream with outstanding datagrams
// must not generate a background probe, or release a still-busy route slot.
func TestUDPHealthPartialReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var hints atomic.Int32
		r, w := pipe.New()
		defer r.Interrupt()
		f := &udpFlows{destinations: make(map[xn.Destination]*udpPeer), link: &buf.Link{Writer: w},
			health: newTunHealth(t.Context(), func() { hints.Add(1) })}
		dst := xn.UDPDestination(xn.ParseAddress("198.51.100.24"), 17000)
		b := &udpBranch{flows: f, refs: 1, target: dst}
		f.destinations[dst] = &udpPeer{branch: b, pending: 2, sent: time.Now()}
		f.health.sent(udpTraffic)
		if err := b.WriteMultiBuffer(buf.MultiBuffer{buf.FromBytes([]byte{1})}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second)
		if hints.Load() != 0 || f.destinations[dst].pending != 1 {
			t.Fatal("a delivered UDP response must count even while other packets are in flight")
		}
	})
}
