package main

import (
	"net"
	"testing"
	"time"
)

func newTestStream(id uint16) *Stream {
	return newStream(id, nil, "example.com:80", testConfig())
}

// --- State machine ---

func TestStreamInitialState(t *testing.T) {
	st := newTestStream(1)
	st.mu.Lock()
	state := st.state
	st.mu.Unlock()
	if state != "OPENING" {
		t.Errorf("initial state: got %q want OPENING", state)
	}
	if st.isClosed() {
		t.Error("new stream should not be closed")
	}
	if st.wasEverOpen.Load() {
		t.Error("wasEverOpen should be false initially")
	}
}

func TestStreamSetReady(t *testing.T) {
	st := newTestStream(2)
	st.setReady()
	st.mu.Lock()
	state := st.state
	st.mu.Unlock()
	if state != "OPEN" {
		t.Errorf("after setReady: got %q want OPEN", state)
	}
	if !st.wasEverOpen.Load() {
		t.Error("wasEverOpen should be true after setReady")
	}
	// ready channel should be closed
	select {
	case <-st.ready:
	default:
		t.Error("ready channel should be closed after setReady")
	}
}

func TestStreamSetReadyIdempotent(t *testing.T) {
	st := newTestStream(3)
	st.setReady()
	st.setReady() // second call must not panic or double-close
	st.mu.Lock()
	state := st.state
	st.mu.Unlock()
	if state != "OPEN" {
		t.Errorf("state after double setReady: %q", state)
	}
}

func TestStreamMarkClosing(t *testing.T) {
	st := newTestStream(4)
	ok := st.markClosing()
	if !ok {
		t.Error("first markClosing should return true")
	}
	if !st.isClosed() {
		t.Error("isClosed should return true after markClosing")
	}
	ok2 := st.markClosing()
	if ok2 {
		t.Error("second markClosing should return false")
	}
}

func TestStreamFinishClose(t *testing.T) {
	conn1, conn2 := net.Pipe()
	defer conn2.Close()
	st := newTestStream(5)
	st.conn = conn1
	st.markClosing()
	st.finishClose()

	st.mu.Lock()
	state := st.state
	st.mu.Unlock()
	if state != "CLOSED" {
		t.Errorf("state after finishClose: %q", state)
	}
	// closed channel should be closed
	select {
	case <-st.closed:
	default:
		t.Error("closed channel should be closed after finishClose")
	}
	// underlying conn should be closed (write should fail)
	_, err := conn1.Write([]byte("x"))
	if err == nil {
		t.Error("expected write on closed conn to fail")
	}
}

func TestStreamFinishCloseIdempotent(t *testing.T) {
	st := newTestStream(6)
	st.finishClose()
	st.finishClose() // must not panic (closeOnce)
}

func TestStreamSetGetConn(t *testing.T) {
	st := newTestStream(7)
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	st.setConn(c1)
	if st.getConn() != c1 {
		t.Error("getConn mismatch")
	}
}

// --- RTT estimation ---

func TestUpdateRTT_FirstSample(t *testing.T) {
	st := newTestStream(10)
	sample := 100 * time.Millisecond
	st.updateRTT(sample)
	if st.srtt != sample {
		t.Errorf("srtt: got %v want %v", st.srtt, sample)
	}
	if st.rttvar != sample/2 {
		t.Errorf("rttvar: got %v want %v", st.rttvar, sample/2)
	}
}

func TestUpdateRTT_Converges(t *testing.T) {
	st := newTestStream(11)
	for i := 0; i < 20; i++ {
		st.updateRTT(100 * time.Millisecond)
	}
	// After many identical samples, srtt should stabilise near 100ms
	if st.srtt < 90*time.Millisecond || st.srtt > 110*time.Millisecond {
		t.Errorf("srtt not converging: %v", st.srtt)
	}
}

func TestUpdateRTT_ZeroIgnored(t *testing.T) {
	st := newTestStream(12)
	st.updateRTT(0)
	if st.srtt != 0 {
		t.Error("zero sample should not update srtt")
	}
}

func TestComputeRTO_NoSamples(t *testing.T) {
	st := newTestStream(13)
	cfg := testConfig()
	rto := st.computeRTO(cfg)
	if rto != cfg.RTOInitial {
		t.Errorf("got %v want RTOInitial=%v", rto, cfg.RTOInitial)
	}
}

func TestComputeRTO_Clamps(t *testing.T) {
	st := newTestStream(14)
	cfg := testConfig()
	// Set a tiny SRTT
	st.srtt = 1 * time.Millisecond
	st.rttvar = 0
	rto := st.computeRTO(cfg)
	floor := cfg.RTOInitial / 4
	if floor < 50*time.Millisecond {
		floor = 50 * time.Millisecond
	}
	if rto < floor {
		t.Errorf("RTO below floor: got %v floor=%v", rto, floor)
	}
}

func TestComputeRTO_MaxClamp(t *testing.T) {
	st := newTestStream(15)
	cfg := testConfig()
	// Huge SRTT
	st.srtt = 10 * time.Second
	st.rttvar = 5 * time.Second
	rto := st.computeRTO(cfg)
	if rto > cfg.RTOMax {
		t.Errorf("RTO exceeds max: got %v max=%v", rto, cfg.RTOMax)
	}
}

// TestWasEverOpenFlagNeverSet confirms a stream that never calls setReady()
// has wasEverOpen == false (critical for gracefulClose fast-path).
func TestWasEverOpenFlagNeverSet(t *testing.T) {
	st := newTestStream(20)
	if st.wasEverOpen.Load() {
		t.Error("wasEverOpen must be false for a stream that never opened")
	}
	st.markClosing()
	st.finishClose()
	if st.wasEverOpen.Load() {
		t.Error("wasEverOpen must remain false even after close")
	}
}

// TestWasEverOpenFlagSet confirms setReady sets the flag.
func TestWasEverOpenFlagSet(t *testing.T) {
	st := newTestStream(21)
	st.setReady()
	if !st.wasEverOpen.Load() {
		t.Error("wasEverOpen must be true after setReady")
	}
	st.finishClose()
	if !st.wasEverOpen.Load() {
		t.Error("wasEverOpen must remain true after close")
	}
}
