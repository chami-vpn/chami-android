package libv2ray

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/xtls/xray-core/app/stats"
	"github.com/xtls/xray-core/common/buf"
	"github.com/xtls/xray-core/proxy/tun"
)

// A hint to verify the tunnel, never a reason to tear it down. Keep no addresses,
// payloads or per-connection timers. In particular a DNS reply must not clear
// a missing TCP response. Idle tunnels have no recurring native or network work.
const (
	tcpTraffic uint32 = 1 << iota
	udpTraffic
	windowOpen
)

type tunHealth struct {
	ctx    context.Context
	hint   func()
	window atomic.Uint32
}

func newTunHealth(ctx context.Context, hint func()) *tunHealth {
	return &tunHealth{ctx: ctx, hint: hint}
}

func (h *tunHealth) sent(protocol uint32) {
	if h == nil || h.window.Load()&protocol != 0 {
		return
	}
	if h.window.Or(windowOpen|protocol)&windowOpen == 0 {
		time.AfterFunc(6*time.Second, func() {
			if h.window.Swap(0)&(tcpTraffic|udpTraffic) != 0 && h.ctx.Err() == nil {
				h.hint()
			}
		})
	}
}

func (h *tunHealth) answered(protocol uint32) {
	if h != nil && h.window.Load()&protocol != 0 {
		h.window.And(^protocol)
	}
}

// Reuse the TUN's existing byte accounting hooks. Keep the link, its concrete
// reader/writer types, deadlines, cancellation and configured statistics intact.
func (h *tunHealth) observeTCP(link *buf.Link) {
	if h == nil {
		return
	}
	r, rok := link.Reader.(*buf.TimeoutWrapperReader)
	w, wok := link.Writer.(*tun.TCPWriter)
	if !rok || !wok {
		return
	}
	r.Counter = &healthCounter{r.Counter, h, false}
	w.Counter = &healthCounter{w.Counter, h, true}
}

type healthCounter struct {
	base   stats.Counter
	health *tunHealth
	reply  bool
}

func (c *healthCounter) Add(n int64) int64 {
	if n > 0 {
		if c.reply {
			c.health.answered(tcpTraffic)
		} else {
			c.health.sent(tcpTraffic)
		}
	}
	if c.base != nil {
		return c.base.Add(n)
	}
	return 0
}

func (c *healthCounter) Set(n int64) int64 {
	if c.base != nil {
		return c.base.Set(n)
	}
	return 0
}

func (c *healthCounter) Value() int64 {
	if c.base != nil {
		return c.base.Value()
	}
	return 0
}
