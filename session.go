package main

import (
	"crypto/cipher"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Phase 2 (G): explicit session state machine.
const (
	stateNew     uint32 = 0
	stateActive  uint32 = 1
	stateSuspect uint32 = 2
	stateExpired uint32 = 3
)

type Session struct {
	id            uint32
	bootstrapAEAD cipher.AEAD // PSK-derived; used only for HELLO/HELLO_ACK
	aead          cipher.AEAD // ECDH-derived; nil until handshake completes

	handshakeDone atomic.Bool
	state         atomic.Uint32 // see state* constants

	txSeq  atomic.Uint32
	lastRx atomic.Int64
	// Phase 7 (S4): unix-nanos when the session entered stateSuspect.
	// 0 means "not currently suspect"; transitions back to ACTIVE clear it.
	suspectSince atomic.Int64

	mu              sync.RWMutex
	streams         map[uint16]*Stream
	nextSID         uint32
	inflightPackets atomic.Int64
	inflightBytes   atomic.Int64

	peerMu sync.RWMutex
	peer   *net.UDPAddr

	// inflightCond is per-session so signalInflight only wakes goroutines for
	// this session; that addresses the "thundering herd" worry from Phase 2 (Y).
	inflightMu   sync.Mutex
	inflightCond *sync.Cond

	replay ReplayWindow

	// Phase 1 (K): handshake material.
	hsMu        sync.Mutex
	localPriv   [32]byte
	localPub    [32]byte
	remotePub   [32]byte
	cNonce      [16]byte
	sNonce      [16]byte

	// Phase 1 (J): set when txSeq nears the wraparound threshold; the session
	// must be torn down before the AES-GCM nonce repeats.
	nonceWrapped atomic.Bool
}

// newSession allocates a Session in the NEW state. The session AEAD is set
// later by activate() once both peers have exchanged HELLOs.
func newSession(id uint32, bootstrapAEAD cipher.AEAD) *Session {
	s := &Session{
		id:            id,
		bootstrapAEAD: bootstrapAEAD,
		streams:       map[uint16]*Stream{},
		nextSID:       1,
	}
	s.inflightCond = sync.NewCond(&s.inflightMu)
	// txSeq starts at 0; nextSeq() returns 1 on first call. seq=0 is reserved
	// (never on the wire) which keeps the replay window's 0-sentinel valid.
	s.txSeq.Store(0)
	s.lastRx.Store(time.Now().UnixNano())
	s.state.Store(stateNew)
	return s
}

// activate derives the session AEAD from the ECDH shared secret + nonces and
// flips handshakeDone, transitioning the session into ACTIVE.
func (s *Session) activate(psk string, ecdhShared []byte) error {
	key, err := deriveSessionKey(psk, ecdhShared, s.cNonce[:], s.sNonce[:], s.id)
	if err != nil {
		return err
	}
	aead, err := newAEAD(key)
	if err != nil {
		return err
	}
	s.aead = aead
	s.handshakeDone.Store(true)
	s.state.Store(stateActive)
	return nil
}

func (s *Session) nextSeq() uint32 {
	for {
		v := s.txSeq.Add(1)
		if v != 0 {
			return v
		}
	}
}

func (s *Session) touch()                { s.lastRx.Store(time.Now().UnixNano()) }
func (s *Session) lastRxTime() time.Time { return time.Unix(0, s.lastRx.Load()) }

func (s *Session) allocSID() uint16 {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < maxStreamID; i++ {
		v := uint16(s.nextSID & 0xffff)
		s.nextSID++
		if v == 0 {
			continue
		}
		if _, ok := s.streams[v]; !ok {
			return v
		}
	}
	return 0
}

func (s *Session) addStream(st *Stream) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.streams[st.id]; ok {
		return false
	}
	s.streams[st.id] = st
	return true
}

func (s *Session) getStream(id uint16) *Stream {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.streams[id]
}

func (s *Session) removeStream(id uint16) { s.mu.Lock(); delete(s.streams, id); s.mu.Unlock() }
func (s *Session) streamCount() int       { s.mu.RLock(); defer s.mu.RUnlock(); return len(s.streams) }

func (s *Session) eachStream(fn func(*Stream)) {
	s.mu.RLock()
	list := make([]*Stream, 0, len(s.streams))
	for _, st := range s.streams {
		list = append(list, st)
	}
	s.mu.RUnlock()
	for _, st := range list {
		fn(st)
	}
}

func (s *Session) setPeer(a *net.UDPAddr) {
	s.peerMu.Lock()
	s.peer = cloneUDPAddr(a)
	s.peerMu.Unlock()
}

func (s *Session) getPeer() *net.UDPAddr {
	s.peerMu.RLock()
	a := cloneUDPAddr(s.peer)
	s.peerMu.RUnlock()
	return a
}

func (s *Session) signalInflight() {
	s.inflightMu.Lock()
	s.inflightCond.Broadcast()
	s.inflightMu.Unlock()
}

// Phase 2 (Y): sharded session map. shardCount must be a power of two so the
// shard index is a cheap bitmask of the session id.
const sessionShardCount = 16

type sessionShard struct {
	mu sync.RWMutex
	m  map[uint32]*Session
}

type shardedSessions [sessionShardCount]sessionShard

func newShardedSessions() *shardedSessions {
	var ss shardedSessions
	for i := range ss {
		ss[i].m = map[uint32]*Session{}
	}
	return &ss
}

func (ss *shardedSessions) shard(id uint32) *sessionShard {
	return &ss[id&(sessionShardCount-1)]
}

func (ss *shardedSessions) get(id uint32) *Session {
	sh := ss.shard(id)
	sh.mu.RLock()
	s := sh.m[id]
	sh.mu.RUnlock()
	return s
}

// loadOrStore atomically returns an existing session, or stores and returns
// the supplied one if no entry exists for that id.
func (ss *shardedSessions) loadOrStore(s *Session) (*Session, bool) {
	sh := ss.shard(s.id)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if existing, ok := sh.m[s.id]; ok {
		return existing, true
	}
	sh.m[s.id] = s
	return s, false
}

func (ss *shardedSessions) delete(id uint32) {
	sh := ss.shard(id)
	sh.mu.Lock()
	delete(sh.m, id)
	sh.mu.Unlock()
}

func (ss *shardedSessions) forEach(fn func(*Session)) {
	for i := range ss {
		ss[i].mu.RLock()
		list := make([]*Session, 0, len(ss[i].m))
		for _, s := range ss[i].m {
			list = append(list, s)
		}
		ss[i].mu.RUnlock()
		for _, s := range list {
			fn(s)
		}
	}
}

func (ss *shardedSessions) count() int {
	n := 0
	for i := range ss {
		ss[i].mu.RLock()
		n += len(ss[i].m)
		ss[i].mu.RUnlock()
	}
	return n
}
