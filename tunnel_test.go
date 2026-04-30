package main

import (
	"context"
	"testing"
	"time"
)

func newTestTunnelCtx() (context.Context, context.CancelFunc) {
	return context.WithCancel(context.Background())
}

// newTestTunnel returns a client-mode Tunnel with a cancelled context (no loops running).
func newTestTunnel(t *testing.T) *Tunnel {
	t.Helper()
	cfg := testConfig()
	tun, err := NewTunnel(cfg, false)
	if err != nil {
		t.Fatalf("NewTunnel: %v", err)
	}
	return tun
}

// --- rrRegister / rrDeregister ---

func TestRRRegister_Idempotent(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()
	st := newTestStream(1)
	tun.rrRegister(st)
	tun.rrRegister(st)
	tun.rrMu.Lock()
	n := len(tun.rrList)
	tun.rrMu.Unlock()
	if n != 1 {
		t.Errorf("rrList len: got %d want 1 (idempotent register)", n)
	}
}

func TestRRDeregister(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()
	st1 := newTestStream(1)
	st2 := newTestStream(2)
	tun.rrRegister(st1)
	tun.rrRegister(st2)
	tun.rrDeregister(st1)
	tun.rrMu.Lock()
	n := len(tun.rrList)
	contains := false
	for _, s := range tun.rrList {
		if s == st1 {
			contains = true
		}
	}
	tun.rrMu.Unlock()
	if n != 1 {
		t.Errorf("after deregister rrList len: got %d want 1", n)
	}
	if contains {
		t.Error("deregistered stream still in rrList")
	}
}

func TestRRDeregister_NonExistent(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()
	st := newTestStream(5)
	tun.rrDeregister(st) // must not panic
}

func TestRRDeregister_AdjustsIdx(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()
	streams := []*Stream{newTestStream(1), newTestStream(2), newTestStream(3)}
	for _, s := range streams {
		tun.rrRegister(s)
	}
	tun.rrMu.Lock()
	tun.rrIdx = 2
	tun.rrMu.Unlock()
	// Deregister element at index 0 — rrIdx must decrease by 1
	tun.rrDeregister(streams[0])
	tun.rrMu.Lock()
	idx := tun.rrIdx
	tun.rrMu.Unlock()
	if idx > 1 {
		t.Errorf("rrIdx after deregister: got %d, expected <= 1", idx)
	}
}

// --- queueFrame ---

func TestQueueFrame_ControlDropsWhenFull(t *testing.T) {
	cfg := testConfig()
	cfg.ControlQueuePackets = 1
	tun, _ := NewTunnel(cfg, false)
	defer tun.cancel()

	s := makeSession(t, 1)
	// Fill ctrlQ
	tun.queueFrame(s, 0, pktKeepalive, nil, true)
	// Second enqueue must return false (queue full)
	ok := tun.queueFrame(s, 0, pktKeepalive, nil, true)
	if ok {
		t.Error("expected queueFrame to return false when ctrlQ full")
	}
}

func TestQueueFrame_ByteBudget(t *testing.T) {
	cfg := testConfig()
	cfg.UDPQueueBytes = 5 // tiny budget — a single frame will exceed it
	tun, _ := NewTunnel(cfg, false)
	defer tun.cancel()
	tun.queueBytes.Store(5) // simulate budget already consumed

	s := makeSession(t, 1)
	ok := tun.queueFrame(s, 0, pktKeepalive, nil, true)
	if ok {
		t.Error("expected queueFrame to return false when byte budget exhausted")
	}
}

func TestQueueFrame_NilSession(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()
	ok := tun.queueFrame(nil, 0, pktKeepalive, nil, true)
	if ok {
		t.Error("queueFrame with nil session must return false")
	}
}

// --- gracefulClose ---

// TestGracefulClose_NeverOpen verifies that a stream that never reached OPEN
// is finishClose'd immediately without waiting for the 30s backstop.
// This is the fix for Bug 4.
func TestGracefulClose_NeverOpen(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()

	st := newTestStream(1)
	// Do NOT call st.setReady() — stream was never OPEN
	st.markClosing()

	done := make(chan struct{})
	go func() {
		defer close(done)
		tun.gracefulClose(st)
	}()

	select {
	case <-done:
		// Good — returned quickly
	case <-time.After(2 * time.Second):
		t.Error("gracefulClose for never-open stream blocked for >2s (expected immediate)")
	}

	st.mu.Lock()
	state := st.state
	st.mu.Unlock()
	if state != "CLOSED" {
		t.Errorf("state after gracefulClose: got %q want CLOSED", state)
	}
}

// TestGracefulClose_OpenStream verifies that an OPEN stream's gracefulClose
// sends a nil sentinel on inQueue (so tcpWriteLoop can drain and close),
// and does NOT call finishClose itself (that is tcpWriteLoop's job).
func TestGracefulClose_OpenStream(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()

	st := newTestStream(2)
	st.setReady() // stream was OPEN

	done := make(chan struct{})
	go func() {
		defer close(done)
		tun.gracefulClose(st)
	}()

	// gracefulClose should return after enqueuing the nil sentinel
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("gracefulClose for open stream did not return in time")
	}

	// inQueue must have received the nil sentinel
	select {
	case data := <-st.inQueue:
		if data != nil {
			t.Errorf("expected nil sentinel on inQueue, got non-nil data")
		}
	default:
		t.Error("inQueue should contain the nil sentinel after gracefulClose")
	}

	// Stream should NOT yet be CLOSED (finishClose is tcpWriteLoop's job)
	st.mu.Lock()
	state := st.state
	st.mu.Unlock()
	if state == "CLOSED" {
		t.Error("gracefulClose should NOT call finishClose for an OPEN stream")
	}
}

// TestGracefulClose_OpenStream_InQueueFull verifies the fallback: when inQueue
// is full gracefulClose blocks until the closed channel fires (st.finishClose).
func TestGracefulClose_OpenStream_InQueueFull(t *testing.T) {
	cfg := testConfig()
	cfg.StreamInQueue = 1 // tiny capacity
	st := newStream(3, nil, "example.com:80", cfg)
	st.setReady()

	// Fill the queue
	st.inQueue <- []byte("filler")

	ctx, cancel := newTestTunnelCtx()
	tun := &Tunnel{cfg: cfg, ctx: ctx, cancel: cancel}
	defer tun.cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		tun.gracefulClose(st)
	}()

	// Should still be waiting (inQueue full, closed not fired)
	select {
	case <-done:
		t.Error("gracefulClose should be blocked when inQueue is full")
	case <-time.After(50 * time.Millisecond):
	}

	// Fire closed — gracefulClose selects <-st.closed and returns
	st.finishClose()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("gracefulClose did not unblock after finishClose")
	}
}

// --- packRR ---

// TestPackRR_SingleStream checks that packRR pulls frames off a stream's sendCh.
func TestPackRR_SingleStream(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()

	s := makeSession(t, 1)
	st := newTestStream(10)
	st.setReady()
	s.addStream(st)
	tun.rrRegister(st)

	// Push a frame onto the stream's sendCh
	f := Frame{sess: s, sid: 10, typ: pktData, payload: []byte("abc"), bytes: 8}
	st.sendCh <- f

	var frames []Frame
	total := 0
	tun.packRR(&frames, &total, s)

	if len(frames) == 0 {
		t.Fatal("packRR should have pulled at least one frame")
	}
	if frames[0].sid != 10 {
		t.Errorf("frame sid: got %d want 10", frames[0].sid)
	}
}

// TestPackRR_MismatchedSession verifies that frames from a different session
// are not packed into the current batch (they get re-queued via sendOne).
func TestPackRR_MismatchedSession(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()

	s1 := makeSession(t, 1)
	s2 := makeSession(t, 2)

	st := newTestStream(10)
	st.setReady()
	s2.addStream(st)   // stream belongs to s2
	tun.rrRegister(st)

	// Push a frame for s2 onto the stream's sendCh
	f := Frame{sess: s2, sid: 10, typ: pktData, payload: []byte("data"), bytes: 9}
	st.sendCh <- f

	var frames []Frame
	total := 0
	// packRR called with session s1 — frame should NOT land in frames slice
	tun.packRR(&frames, &total, s1)
	if len(frames) != 0 {
		t.Errorf("mismatched-session frame should not be packed, got %d frames", len(frames))
	}
}

// --- signalWork ---

func TestSignalWork_NonBlocking(t *testing.T) {
	tun := newTestTunnel(t)
	defer tun.cancel()
	// Call multiple times — must never block
	for i := 0; i < 10; i++ {
		tun.signalWork()
	}
}
