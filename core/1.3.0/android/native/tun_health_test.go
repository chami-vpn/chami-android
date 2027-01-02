package libv2ray

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/xtls/xray-core/common/buf"
	"github.com/xtls/xray-core/proxy/tun"
)

func TestTunHealthSleepsUntilUnansweredPayload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		w := newTunHealth(t.Context(), func() { calls.Add(1) })
		time.Sleep(time.Minute)
		w.sent(tcpTraffic)
		w.answered(tcpTraffic)
		w.sent(udpTraffic)
		w.answered(udpTraffic)
		time.Sleep(time.Minute)
		if calls.Load() != 0 {
			t.Fatal("probed idle or answered traffic")
		}
		for range 20000 {
			w.sent(tcpTraffic)
		}
		w.answered(udpTraffic) // DNS must not mask a stalled TCP stream.
		time.Sleep(3 * time.Second)
		if calls.Load() != 0 {
			t.Fatal("probed before the response window closed")
		}
		time.Sleep(time.Minute)
		if calls.Load() != 1 {
			t.Fatalf("unanswered TCP burst, got %d hints", calls.Load())
		}
		w.sent(udpTraffic)
		w.answered(tcpTraffic)
		time.Sleep(10 * time.Second)
		if calls.Load() != 2 {
			t.Fatal("unanswered UDP was ignored")
		}
	})
}

func TestTunHealthCancellationAndConcurrentSignals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var calls atomic.Int32
		w := newTunHealth(ctx, func() { calls.Add(1) })
		var wg sync.WaitGroup
		for range 24 {
			wg.Go(func() {
				for range 200 {
					w.sent(udpTraffic)
					w.answered(udpTraffic)
					w.sent(tcpTraffic)
				}
			})
		}
		wg.Wait()
		cancel()
		time.Sleep(time.Minute)
		if calls.Load() != 0 {
			t.Fatal("retired core signalled the next session")
		}
	})
}

type testTrafficCounter struct{ atomic.Int64 }

func (c *testTrafficCounter) Value() int64      { return c.Load() }
func (c *testTrafficCounter) Set(v int64) int64 { return c.Swap(v) }
func (c *testTrafficCounter) Add(v int64) int64 { return c.Int64.Add(v) - v }

func TestTunHealthPreservesXrayTCPStats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		w := newTunHealth(t.Context(), func() { calls.Add(1) })
		up, down := &testTrafficCounter{}, &testTrafficCounter{}
		r, wr := &buf.TimeoutWrapperReader{Counter: up}, &tun.TCPWriter{Counter: down}
		w.observeTCP(&buf.Link{Reader: r, Writer: wr})
		r.Counter.Add(42)
		wr.Counter.Add(90)
		r.Counter.Add(0)
		time.Sleep(12 * time.Second)
		if up.Value() != 42 || down.Value() != 90 || calls.Load() != 0 {
			t.Fatal("metering or reply signal lost")
		}
		r.Counter.Add(11)
		time.Sleep(12 * time.Second)
		if calls.Load() != 1 {
			t.Fatal("no signal for an unanswered TCP payload")
		}
	})
}
