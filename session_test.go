package main

import (
	"net"
	"testing"
)

// makeSession creates a ready-to-use session for tests.
func makeSession(t *testing.T, id uint32) *Session {
	t.Helper()
	key, err := deriveBootstrapKey("test-psk")
	if err != nil {
		t.Fatalf("deriveBootstrapKey: %v", err)
	}
	aead, err := newAEAD(key)
	if err != nil {
		t.Fatalf("newAEAD: %v", err)
	}
	return newSession(id, aead)
}

func TestSessionInitial(t *testing.T) {
	s := makeSession(t, 1)
	if s.id != 1 {
		t.Errorf("id: got %d want 1", s.id)
	}
	if s.state.Load() != stateNew {
		t.Errorf("initial state should be stateNew")
	}
	if s.handshakeDone.Load() {
		t.Error("handshakeDone should be false")
	}
	if s.streamCount() != 0 {
		t.Error("no streams initially")
	}
}

func TestSessionNextSeq(t *testing.T) {
	s := makeSession(t, 1)
	for i := 0; i < 5; i++ {
		seq := s.nextSeq()
		if seq == 0 {
			t.Errorf("nextSeq returned 0 on iteration %d", i)
		}
	}
	// Monotonically increasing
	s2 := makeSession(t, 2)
	a := s2.nextSeq()
	b := s2.nextSeq()
	if b <= a {
		t.Errorf("seq not monotonic: %d >= %d", b, a)
	}
}

func TestSessionAllocSID_Unique(t *testing.T) {
	s := makeSession(t, 1)
	seen := map[uint16]bool{}
	for i := 0; i < 100; i++ {
		sid := s.allocSID()
		if sid == 0 {
			t.Fatalf("allocSID returned 0 at iteration %d", i)
		}
		if seen[sid] {
			t.Errorf("duplicate SID %d", sid)
		}
		seen[sid] = true
		// Register it so allocSID avoids it
		st := newTestStream(sid)
		s.streams[sid] = st
	}
}

func TestSessionAddGetRemoveStream(t *testing.T) {
	s := makeSession(t, 1)
	st := newTestStream(42)

	if !s.addStream(st) {
		t.Fatal("addStream should succeed")
	}
	// Duplicate add should fail
	if s.addStream(st) {
		t.Error("duplicate addStream should return false")
	}
	got := s.getStream(42)
	if got != st {
		t.Error("getStream mismatch")
	}
	s.removeStream(42)
	if s.getStream(42) != nil {
		t.Error("getStream after remove should return nil")
	}
	if s.streamCount() != 0 {
		t.Errorf("streamCount: got %d want 0", s.streamCount())
	}
}

func TestSessionEachStream(t *testing.T) {
	s := makeSession(t, 1)
	for _, id := range []uint16{1, 2, 3} {
		s.addStream(newTestStream(id))
	}
	var visited []uint16
	s.eachStream(func(st *Stream) {
		visited = append(visited, st.id)
	})
	if len(visited) != 3 {
		t.Errorf("eachStream visited %d streams, want 3", len(visited))
	}
}

func TestSessionSetGetPeer(t *testing.T) {
	s := makeSession(t, 1)
	addr, _ := net.ResolveUDPAddr("udp", "10.0.0.1:1234")
	s.setPeer(addr)
	got := s.getPeer()
	if got == nil || got.String() != addr.String() {
		t.Errorf("getPeer: got %v want %v", got, addr)
	}
	// Ensure it is a copy, not a pointer alias
	got.Port = 9999
	got2 := s.getPeer()
	if got2.Port == 9999 {
		t.Error("setPeer must store a copy, not a reference")
	}
}

func TestSessionActivate(t *testing.T) {
	s := makeSession(t, 42)
	// Generate a real ECDH shared secret
	priv1, pub1, _ := generateX25519Keypair()
	priv2, pub2, _ := generateX25519Keypair()
	shared1, _ := computeECDH(priv1, pub2)
	shared2, _ := computeECDH(priv2, pub1)

	// Both sides should derive the same session key
	s.cNonce = [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	s.sNonce = [16]byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}

	if err := s.activate("test-psk", shared1); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if !s.handshakeDone.Load() {
		t.Error("handshakeDone should be true after activate")
	}
	if s.state.Load() != stateActive {
		t.Error("state should be stateActive after activate")
	}

	// The other session should derive the same key and be able to decrypt
	s2 := makeSession(t, 42)
	s2.cNonce = s.cNonce
	s2.sNonce = s.sNonce
	if err := s2.activate("test-psk", shared2); err != nil {
		t.Fatalf("activate s2: %v", err)
	}
	plain := []byte("hello from s1")
	seq := s.nextSeq()
	ct := encryptWith(s.aead, dirC2S, s.id, seq, plain)
	got, err := decryptWith(s2.aead, dirC2S, s2.id, seq, ct)
	if err != nil {
		t.Fatalf("decrypt with s2.aead: %v", err)
	}
	if string(got) != string(plain) {
		t.Errorf("round-trip mismatch: got %q", got)
	}
}

// --- Sharded session map ---

func TestShardedSessions_StoreAndGet(t *testing.T) {
	ss := newShardedSessions()
	s := makeSession(t, 99)
	got, existed := ss.loadOrStore(s)
	if existed {
		t.Error("should not exist before store")
	}
	if got != s {
		t.Error("loadOrStore should return the stored session")
	}
	got2 := ss.get(99)
	if got2 != s {
		t.Error("get should return the stored session")
	}
}

func TestShardedSessions_LoadOrStoreExisting(t *testing.T) {
	ss := newShardedSessions()
	s1 := makeSession(t, 10)
	s2 := makeSession(t, 10) // same id
	ss.loadOrStore(s1)
	got, existed := ss.loadOrStore(s2)
	if !existed {
		t.Error("should detect existing entry")
	}
	if got != s1 {
		t.Error("should return the first stored session")
	}
}

func TestShardedSessions_Delete(t *testing.T) {
	ss := newShardedSessions()
	s := makeSession(t, 5)
	ss.loadOrStore(s)
	ss.delete(5)
	if ss.get(5) != nil {
		t.Error("session should be gone after delete")
	}
}

func TestShardedSessions_Count(t *testing.T) {
	ss := newShardedSessions()
	for i := uint32(1); i <= 10; i++ {
		ss.loadOrStore(makeSession(t, i))
	}
	if ss.count() != 10 {
		t.Errorf("count: got %d want 10", ss.count())
	}
}

func TestShardedSessions_ForEach(t *testing.T) {
	ss := newShardedSessions()
	ids := []uint32{1, 2, 3, 4, 5}
	for _, id := range ids {
		ss.loadOrStore(makeSession(t, id))
	}
	seen := map[uint32]bool{}
	ss.forEach(func(s *Session) { seen[s.id] = true })
	for _, id := range ids {
		if !seen[id] {
			t.Errorf("forEach missed id %d", id)
		}
	}
}
