package main

import (
	"bytes"
	"testing"
)

func TestBuildDNSQuestion_SingleLabel(t *testing.T) {
	q := buildDNSQuestion("com", 1)
	// expect: \x03com\x00 + type A (0x0001) + class IN (0x0001)
	want := []byte{3, 'c', 'o', 'm', 0, 0, 1, 0, 1}
	if !bytes.Equal(q, want) {
		t.Errorf("got %v want %v", q, want)
	}
}

func TestBuildDNSQuestion_MultiLabel(t *testing.T) {
	q := buildDNSQuestion("example.com", 28) // AAAA
	// \x07example\x03com\x00 + type AAAA (0x001c) + class IN (0x0001)
	want := []byte{7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', 'm', 0, 0, 28, 0, 1}
	if !bytes.Equal(q, want) {
		t.Errorf("got %v want %v", q, want)
	}
}

func TestBuildDNSQuestion_DeepDomain(t *testing.T) {
	q := buildDNSQuestion("a.b.c", 1)
	want := []byte{1, 'a', 1, 'b', 1, 'c', 0, 0, 1, 0, 1}
	if !bytes.Equal(q, want) {
		t.Errorf("got %v want %v", q, want)
	}
}

// TestDNSWrapUnwrapRoundTrip checks that dnsWrap then dnsUnwrap
// recovers the original ciphertext payload.
func TestDNSWrapUnwrapRoundTrip(t *testing.T) {
	cfg := testConfig()
	payloads := [][]byte{
		{1, 2, 3, 4, 5},
		make([]byte, 100),
		{},
		make([]byte, 1000),
	}
	for _, pay := range payloads {
		for _, resp := range []bool{false, true} {
			wrapped := dnsWrap(pay, resp, cfg)
			got, err := dnsUnwrap(wrapped)
			if err != nil {
				t.Fatalf("dnsUnwrap error (resp=%v, len=%d): %v", resp, len(pay), err)
			}
			if !bytes.Equal(got, pay) {
				t.Fatalf("round-trip mismatch (resp=%v): got %v want %v", resp, got, pay)
			}
		}
	}
}

// TestDNSWrapMinLen ensures the packet is padded to at least DNSMinLen.
func TestDNSWrapMinLen(t *testing.T) {
	cfg := testConfig()
	cfg.DNSPadVariance = 0
	small := []byte{0xAA, 0xBB}
	wrapped := dnsWrap(small, false, cfg)
	if len(wrapped) < cfg.DNSMinLen {
		t.Errorf("wrapped len %d < DNSMinLen %d", len(wrapped), cfg.DNSMinLen)
	}
}

// TestRandomDNSQuestionNoPanic ensures no panic with 1 domain (modulo fix).
func TestRandomDNSQuestionNoPanic(t *testing.T) {
	cfg := testConfig()
	cfg.CDNDomains = []string{"example.com"}
	for i := 0; i < 100; i++ {
		q := randomDNSQuestion(cfg)
		if len(q) == 0 {
			t.Fatal("empty question")
		}
	}
}

// TestRandomDNSQuestionManyDomains exercises domain selection across many calls.
func TestRandomDNSQuestionManyDomains(t *testing.T) {
	cfg := testConfig()
	cfg.CDNDomains = []string{"a.com", "b.com", "c.com"}
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		q := randomDNSQuestion(cfg)
		if len(q) > 0 {
			seen[string(q)] = true
		}
	}
	if len(seen) < 2 {
		t.Error("expected at least 2 distinct questions from 3 domains")
	}
}

// TestDNSUnwrapShortPacket checks error on truncated input.
func TestDNSUnwrapShortPacket(t *testing.T) {
	_, err := dnsUnwrap([]byte{0, 1, 2})
	if err == nil {
		t.Error("expected error for short packet")
	}
}

// testConfig returns a minimal Config suitable for unit tests.
func testConfig() Config {
	return Config{
		DNSMinLen:      256,
		MaxPlaintext:   1200,
		MaxChunk:       1024,
		DNSPadVariance: 16,
		CDNDomains:     []string{"google.com", "cloudflare.com"},
		PSK:            "test-psk-key",
		UDPQueuePackets: 1024,
		UDPQueueBytes:   1 * 1024 * 1024,
		ControlQueuePackets: 256,
		ConnectQueue:        64,
		PerStreamInflight:   32,
		GlobalInflightPackets: 1000,
		GlobalInflightBytes:   100 * 1024 * 1024,
		StreamInQueue:   64,
		StreamInBytes:   2 * 1024 * 1024,
		RTOInitial:      250 * 1000000, // 250ms
		RTOMax:          2500 * 1000000,
		FastRetxDupAck:  3,
		MaxStreams:       100,
		MaxAccepted:     1000,
		MaxConnects:     16,
		ConnectTimeout:  8000 * 1000000,
	}
}
