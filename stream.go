package main

import (
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type Stream struct {
	id           uint16
	conn         net.Conn
	mu           sync.Mutex
	state        string
	ready        chan struct{}
	closed       chan struct{}
	closeOnce    sync.Once
	wasEverOpen  atomic.Bool
	target       string
	sendSeq      uint32
	recvNext     uint32
	recvBuffer   map[uint32][]byte
	recvBitmap   uint64
	inflight     map[uint32]*Inflight
	inQueue      chan []byte
	inBytes      atomic.Int64
	lastActivity time.Time

	// Phase 3 (A): per-stream RTT estimator (Jacobson/Karels, RFC 6298).
	srtt   time.Duration
	rttvar time.Duration

	// Phase 3 (B): fast-retransmit state.
	lastCum          uint32
	dupAckCount      int
	lastCumRetxCount int

	// Phase 3 (C): delayed-ACK aggregator.
	pendingAck     bool
	ackPacketCount int
	ackDeadline    time.Time
	ackEchoMs      uint32 // sendMs of the most recent in-order DATA we owe an ACK for

	// Phase 4 (E): congestion window. cwnd grows in slow-start until it
	// reaches ssthresh, then enters AIMD; halves on fast-retransmit; resets
	// to 1 on RTO timeout.
	cwnd     float64
	ssthresh float64

	// Phase 4 (F): per-stream outbound frame queue. Replaces the global
	// Tunnel.dataQ so a slow stream can no longer head-of-line block other
	// streams sharing the same UDP session.
	sendCh chan Frame
}

func newStream(id uint16, conn net.Conn, target string, cfg Config) *Stream {
	// Initial cwnd of 10 segments (RFC 6928 IW10) and ssthresh equal to the
	// per-stream inflight cap so slow start can fill the pipe quickly on
	// healthy paths and fall back to AIMD only after the first loss.
	ssthresh := float64(cfg.PerStreamInflight)
	if ssthresh < 4 {
		ssthresh = 4
	}
	return &Stream{
		id:           id,
		conn:         conn,
		state:        "OPENING",
		ready:        make(chan struct{}),
		closed:       make(chan struct{}),
		target:       target,
		sendSeq:      1,
		recvNext:     1,
		recvBuffer:   map[uint32][]byte{},
		inflight:     map[uint32]*Inflight{},
		inQueue:      make(chan []byte, cfg.StreamInQueue),
		lastActivity: time.Now(),
		cwnd:         10,
		ssthresh:     ssthresh,
		sendCh:       make(chan Frame, 64),
	}
}

func (s *Stream) setReady() {
	s.mu.Lock()
	if s.state == "OPENING" {
		s.state = "OPEN"
		s.wasEverOpen.Store(true)
		close(s.ready)
	}
	s.mu.Unlock()
}

func (s *Stream) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state == "CLOSED" || s.state == "CLOSING"
}

func (s *Stream) markClosing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == "CLOSING" || s.state == "CLOSED" {
		return false
	}
	s.state = "CLOSING"
	return true
}

func (s *Stream) setConn(c net.Conn) {
	s.mu.Lock()
	s.conn = c
	s.mu.Unlock()
}

func (s *Stream) getConn() net.Conn {
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	return c
}

func (s *Stream) finishClose() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.state = "CLOSED"
		c := s.conn
		s.conn = nil
		s.mu.Unlock()
		if c != nil {
			_ = c.Close()
		}
		close(s.closed)
	})
}

// updateRTT folds a fresh RTT sample into SRTT and RTTVAR using the
// classic alpha=1/8, beta=1/4 weighting (RFC 6298 §2). Caller holds s.mu.
func (s *Stream) updateRTT(sample time.Duration) {
	if sample <= 0 {
		return
	}
	if s.srtt == 0 {
		s.srtt = sample
		s.rttvar = sample / 2
		return
	}
	diff := s.srtt - sample
	if diff < 0 {
		diff = -diff
	}
	s.rttvar = (s.rttvar*3 + diff) / 4
	s.srtt = (s.srtt*7 + sample) / 8
}

// computeRTO returns the dynamic retransmission timeout. Callers may hold
// s.mu but this function does not touch any field that requires it.
func (s *Stream) computeRTO(cfg Config) time.Duration {
	if s.srtt == 0 {
		return cfg.RTOInitial
	}
	rto := s.srtt + 4*s.rttvar
	floor := cfg.RTOInitial / 4
	if floor < 50*time.Millisecond {
		floor = 50 * time.Millisecond
	}
	if rto < floor {
		rto = floor
	}
	if rto > cfg.RTOMax {
		rto = cfg.RTOMax
	}
	return rto
}
