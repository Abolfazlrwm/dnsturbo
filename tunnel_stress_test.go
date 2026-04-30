//go:build stress

package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestStressTunnel_ConcurrentRRRegisterDeregister exercises rrRegister and
// rrDeregister from many goroutines simultaneously to surface lock bugs.
func TestStressTunnel_ConcurrentRRRegisterDeregister(t *testing.T) {
	const goroutines = 32
	const streamsPerGoroutine = 50

	tun := newTestTunnel(t)
	defer tun.cancel()

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			streams := make([]*Stream, streamsPerGoroutine)
			for i := range streams {
				streams[i] = newTestStream(uint16(gid*streamsPerGoroutine + i + 1))
			}
			// Register all
			for _, st := range streams {
				tun.rrRegister(st)
			}
			// Deregister all
			for _, st := range streams {
				tun.rrDeregister(st)
			}
		}(g)
	}
	wg.Wait()

	// After all goroutines finish, rrList must have no entries belonging to
	// the goroutines (some may transiently remain due to interleaving, but
	// all deregisters must have completed by now).
	tun.rrMu.Lock()
	n := len(tun.rrList)
	tun.rrMu.Unlock()
	if n != 0 {
		t.Errorf("rrList should be empty after all deregisters, got len=%d", n)
	}
}

// TestStressTunnel_ConcurrentSignalWork calls signalWork from many goroutines
// simultaneously; the non-blocking channel send must never deadlock or panic.
func TestStressTunnel_ConcurrentSignalWork(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()

	const goroutines = 128
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				tun.signalWork()
			}
		}()
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("signalWork stress test timed out — likely deadlock")
	}
}

// TestStressTunnel_ConcurrentQueueFrame fires queueFrame from many goroutines
// sharing one session to verify atomic counter correctness and no panics.
func TestStressTunnel_ConcurrentQueueFrame(t *testing.T) {
	const goroutines = 16
	const framesPerGoroutine = 50

	cfg := testConfig()
	// Large queues so most sends succeed; we only care about race-freedom.
	cfg.ControlQueuePackets = goroutines * framesPerGoroutine * 2
	cfg.UDPQueueBytes = 1 << 24

	tun, _ := NewTunnel(cfg, false)
	defer tun.cancel()

	s := makeSession(t, 1)
	var accepted atomic.Int64

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < framesPerGoroutine; i++ {
				if tun.queueFrame(s, 0, pktKeepalive, nil, true) {
					accepted.Add(1)
				}
			}
		}()
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("queueFrame stress test timed out")
	}

	total := int64(goroutines * framesPerGoroutine)
	if a := accepted.Load(); a == 0 || a > total {
		t.Errorf("accepted %d of %d frames (expected >0 and <=%d)", a, total, total)
	}
}

// TestStressTunnel_GracefulCloseRace exercises gracefulClose concurrently with
// finishClose, which is the real-world race between the write-loop and a remote
// reset. There must be no panic or deadlock.
func TestStressTunnel_GracefulCloseRace(t *testing.T) {
	const n = 200

	tun := newTestTunnel(t)
	defer tun.cancel()

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		st := newTestStream(uint16(i + 1))
		st.setReady()

		wg.Add(2)
		// Simulate tcpWriteLoop calling finishClose
		go func(s *Stream) {
			defer wg.Done()
			time.Sleep(time.Millisecond) // small delay so gracefulClose starts first
			s.finishClose()
		}(st)
		// Simulate tunnel teardown calling gracefulClose
		go func(s *Stream) {
			defer wg.Done()
			tun.gracefulClose(s)
		}(st)
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("gracefulClose/finishClose race test timed out — likely deadlock")
	}
}

// BenchmarkRRRegisterDeregister measures the round-trip cost of registering
// and deregistering a single stream (lock overhead).
func BenchmarkRRRegisterDeregister(b *testing.B) {
	cfg := testConfig()
	tun, _ := NewTunnel(cfg, false)
	defer tun.cancel()
	st := newTestStream(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tun.rrRegister(st)
		tun.rrDeregister(st)
	}
}
