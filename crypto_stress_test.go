//go:build stress

package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

// TestStressCrypto_ConcurrentEncryptDecrypt launches N goroutines each
// independently encrypting and decrypting their own stream of packets.
// The race detector must find no data races.
func TestStressCrypto_ConcurrentEncryptDecrypt(t *testing.T) {
	const goroutines = 64
	const packetsPerGoroutine = 500

	key, err := deriveBootstrapKey("stress-psk")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var failures atomic.Int64

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			aead, _ := newAEAD(key)
			plain := fmt.Sprintf("goroutine-%d payload data with some length to exercise the cipher", gid)
			for seq := uint32(1); seq <= packetsPerGoroutine; seq++ {
				ct := encryptWith(aead, dirC2S, uint32(gid), seq, []byte(plain))
				got, err := decryptWith(aead, dirC2S, uint32(gid), seq, ct)
				if err != nil || string(got) != plain {
					failures.Add(1)
				}
			}
		}(g)
	}

	wg.Wait()
	if n := failures.Load(); n > 0 {
		t.Errorf("%d encrypt/decrypt failures across %d goroutines", n, goroutines)
	}
}

// TestStressCrypto_ReplayWindowConcurrent runs 200 goroutines each sending a
// unique sequence through a shared ReplayWindow. With 200 < 256 (window size),
// all sequences must be accepted exactly once — the key invariant being that no
// sequence is ever double-accepted regardless of goroutine scheduling.
//
// This is a scale-up of the existing TestReplayWindow_Concurrent (100 goroutines)
// to approach the window boundary while still guaranteeing full acceptance.
func TestStressCrypto_ReplayWindowConcurrent(t *testing.T) {
	const goroutines = 200 // < 256 window; all seqs must fit

	var rw ReplayWindow
	accepted := make(chan uint32, goroutines)
	done := make(chan struct{}, goroutines)

	for i := uint32(1); i <= goroutines; i++ {
		go func(seq uint32) {
			if rw.CheckAndMark(seq) {
				accepted <- seq
			}
			done <- struct{}{}
		}(i)
	}
	for i := 0; i < goroutines; i++ {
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
	if len(seen) != goroutines {
		t.Errorf("expected %d unique accepts, got %d", goroutines, len(seen))
	}
}

// TestStressCrypto_ReplayWindowDuplicates sends the same sequence from many
// goroutines simultaneously; exactly one must succeed.
func TestStressCrypto_ReplayWindowDuplicates(t *testing.T) {
	const goroutines = 100
	const seq = uint32(42)

	var rw ReplayWindow
	var wins atomic.Int64

	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rw.CheckAndMark(seq) {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()

	if wins.Load() != 1 {
		t.Errorf("duplicate seq %d accepted %d times, want exactly 1", seq, wins.Load())
	}
}

// BenchmarkEncryptDecrypt measures round-trip encrypt+decrypt throughput.
func BenchmarkEncryptDecrypt(b *testing.B) {
	key, _ := deriveBootstrapKey("bench-psk")
	aead, _ := newAEAD(key)
	plain := make([]byte, 512)
	b.SetBytes(int64(len(plain)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ct := encryptWith(aead, dirC2S, 1, uint32(i+1), plain)
		_, _ = decryptWith(aead, dirC2S, 1, uint32(i+1), ct)
	}
}

// BenchmarkReplayWindowCheck measures CheckAndMark throughput on sequential seqs.
func BenchmarkReplayWindowCheck(b *testing.B) {
	var rw ReplayWindow
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rw.CheckAndMark(uint32(i + 1))
	}
}
