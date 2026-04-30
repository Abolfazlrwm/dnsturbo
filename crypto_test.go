package main

import (
	"bytes"
	"testing"
)

func TestDeriveBootstrapKey_Length(t *testing.T) {
	k, err := deriveBootstrapKey("my-psk")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(k) != 32 {
		t.Errorf("expected 32-byte key, got %d", len(k))
	}
}

func TestDeriveBootstrapKey_Deterministic(t *testing.T) {
	k1, _ := deriveBootstrapKey("psk123")
	k2, _ := deriveBootstrapKey("psk123")
	if !bytes.Equal(k1, k2) {
		t.Error("same PSK should produce the same key")
	}
}

func TestDeriveBootstrapKey_DifferentPSKs(t *testing.T) {
	k1, _ := deriveBootstrapKey("psk-a")
	k2, _ := deriveBootstrapKey("psk-b")
	if bytes.Equal(k1, k2) {
		t.Error("different PSKs should produce different keys")
	}
}

func TestDeriveSessionKey_Deterministic(t *testing.T) {
	shared := []byte("shared-secret-32-bytes-padding!!") // 32 bytes
	cNonce := []byte("cnonce-16-bytes!")                 // 16 bytes
	sNonce := []byte("snonce-16-bytes!")
	k1, err := deriveSessionKey("psk", shared, cNonce, sNonce, 0x0001)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	k2, err := deriveSessionKey("psk", shared, cNonce, sNonce, 0x0001)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !bytes.Equal(k1, k2) {
		t.Error("same inputs should produce same session key")
	}
}

func TestDeriveSessionKey_DifferentSID(t *testing.T) {
	shared := []byte("shared-secret-32-bytes-padding!!")
	cNonce := []byte("cnonce-16-bytes!")
	sNonce := []byte("snonce-16-bytes!")
	k1, _ := deriveSessionKey("psk", shared, cNonce, sNonce, 1)
	k2, _ := deriveSessionKey("psk", shared, cNonce, sNonce, 2)
	if bytes.Equal(k1, k2) {
		t.Error("different session IDs should produce different keys")
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key, _ := deriveBootstrapKey("test-psk")
	aead, err := newAEAD(key)
	if err != nil {
		t.Fatalf("newAEAD: %v", err)
	}
	plain := []byte("hello, this is a test payload!")
	sessionID := uint32(0xDEADBEEF)
	seq := uint32(42)

	ct := encryptWith(aead, dirC2S, sessionID, seq, plain)
	got, err := decryptWith(aead, dirC2S, sessionID, seq, ct)
	if err != nil {
		t.Fatalf("decryptWith: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Error("decrypted data does not match original")
	}
}

func TestEncryptDecrypt_WrongDirection(t *testing.T) {
	key, _ := deriveBootstrapKey("test-psk")
	aead, _ := newAEAD(key)
	plain := []byte("test data")
	ct := encryptWith(aead, dirC2S, 1, 1, plain)
	_, err := decryptWith(aead, dirS2C, 1, 1, ct)
	if err == nil {
		t.Error("expected decrypt failure for wrong direction")
	}
}

func TestEncryptDecrypt_WrongSeq(t *testing.T) {
	key, _ := deriveBootstrapKey("test-psk")
	aead, _ := newAEAD(key)
	plain := []byte("test data")
	ct := encryptWith(aead, dirC2S, 1, 1, plain)
	_, err := decryptWith(aead, dirC2S, 1, 2, ct)
	if err == nil {
		t.Error("expected decrypt failure for wrong seq")
	}
}

func TestEncryptDecrypt_EmptyPayload(t *testing.T) {
	key, _ := deriveBootstrapKey("test-psk")
	aead, _ := newAEAD(key)
	ct := encryptWith(aead, dirC2S, 1, 1, []byte{})
	got, err := decryptWith(aead, dirC2S, 1, 1, ct)
	if err != nil {
		t.Fatalf("decryptWith: %v", err)
	}
	if len(got) != 0 {
		t.Error("expected empty plaintext")
	}
}

// TestBuildNonce checks the nonce layout: [dir, 0, 0, 0, sessionID:4, seq:4].
func TestBuildNonce(t *testing.T) {
	var dst [12]byte
	n := buildNonce(&dst, dirC2S, 0xAABBCCDD, 0x11223344)
	if n[0] != dirC2S {
		t.Errorf("direction byte: got %x want %x", n[0], dirC2S)
	}
	if n[1] != 0 || n[2] != 0 || n[3] != 0 {
		t.Error("padding bytes should be 0")
	}
	// sessionID at bytes 4-7
	sid := uint32(n[4])<<24 | uint32(n[5])<<16 | uint32(n[6])<<8 | uint32(n[7])
	if sid != 0xAABBCCDD {
		t.Errorf("sessionID in nonce: got %x want AABBCCDD", sid)
	}
	// seq at bytes 8-11
	seq := uint32(n[8])<<24 | uint32(n[9])<<16 | uint32(n[10])<<8 | uint32(n[11])
	if seq != 0x11223344 {
		t.Errorf("seq in nonce: got %x want 11223344", seq)
	}
}

// --- ReplayWindow tests ---

func TestReplayWindow_AcceptsNew(t *testing.T) {
	var rw ReplayWindow
	for seq := uint32(1); seq <= 10; seq++ {
		if !rw.CheckAndMark(seq) {
			t.Errorf("seq %d should be accepted", seq)
		}
	}
}

func TestReplayWindow_RejectsZero(t *testing.T) {
	var rw ReplayWindow
	if rw.CheckAndMark(0) {
		t.Error("seq=0 must always be rejected")
	}
}

func TestReplayWindow_RejectsDuplicate(t *testing.T) {
	var rw ReplayWindow
	if !rw.CheckAndMark(1) {
		t.Fatal("first check should pass")
	}
	if rw.CheckAndMark(1) {
		t.Error("duplicate seq=1 must be rejected")
	}
}

func TestReplayWindow_OutOfOrder(t *testing.T) {
	var rw ReplayWindow
	rw.CheckAndMark(100)
	// seq=50 is within window (100-50=50 < 256)
	if !rw.CheckAndMark(50) {
		t.Error("in-window out-of-order seq should be accepted")
	}
	if rw.CheckAndMark(50) {
		t.Error("replayed out-of-order seq should be rejected")
	}
}

func TestReplayWindow_TooOld(t *testing.T) {
	var rw ReplayWindow
	rw.CheckAndMark(300)
	// seq=1 is 299 behind high=300, outside 256-bit window
	if rw.CheckAndMark(1) {
		t.Error("seq far below window should be rejected")
	}
}

func TestReplayWindow_JumpAhead(t *testing.T) {
	var rw ReplayWindow
	rw.CheckAndMark(1)
	// Jump 500 ahead — window should slide
	if !rw.CheckAndMark(501) {
		t.Error("large forward jump should be accepted")
	}
	// seq=1 now too old
	if rw.CheckAndMark(1) {
		t.Error("old seq should be rejected after forward jump")
	}
}

func TestReplayWindow_Concurrent(t *testing.T) {
	var rw ReplayWindow
	done := make(chan struct{})
	accepted := make(chan uint32, 1000)
	for i := uint32(1); i <= 100; i++ {
		go func(seq uint32) {
			if rw.CheckAndMark(seq) {
				accepted <- seq
			}
			done <- struct{}{}
		}(i)
	}
	for i := 0; i < 100; i++ {
		<-done
	}
	close(accepted)
	seen := map[uint32]bool{}
	for seq := range accepted {
		if seen[seq] {
			t.Errorf("seq %d accepted twice", seq)
		}
		seen[seq] = true
	}
	if len(seen) != 100 {
		t.Errorf("expected 100 unique accepts, got %d", len(seen))
	}
}

func TestGenerateX25519Keypair(t *testing.T) {
	priv1, pub1, err := generateX25519Keypair()
	if err != nil {
		t.Fatalf("keypair 1: %v", err)
	}
	priv2, pub2, err := generateX25519Keypair()
	if err != nil {
		t.Fatalf("keypair 2: %v", err)
	}
	// Different keypairs
	if priv1 == priv2 || pub1 == pub2 {
		t.Error("two fresh keypairs should differ")
	}
	// ECDH: both sides derive the same shared secret
	shared1, err := computeECDH(priv1, pub2)
	if err != nil {
		t.Fatalf("ecdh1: %v", err)
	}
	shared2, err := computeECDH(priv2, pub1)
	if err != nil {
		t.Fatalf("ecdh2: %v", err)
	}
	if !bytes.Equal(shared1, shared2) {
		t.Error("ECDH shared secrets must match")
	}
}
