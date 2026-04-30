//go:build stress

package main

import (
	"sync"
	"testing"
	"time"
)

// TestStressRetxManager_ConcurrentAddRemove hammers Add and Remove from many
// goroutines at once, checking that the race detector finds no issues and that
// the manager never panics or deadlocks.
func TestStressRetxManager_ConcurrentAddRemove(t *testing.T) {
	const goroutines = 32
	const ops = 200

	r := NewRetxManager()
	defer r.Stop()

	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			infs := make([]*Inflight, ops)
			for i := range infs {
				infs[i] = &Inflight{seq: uint32(gid*ops + i + 1), bytes: 100}
			}
			// Add all
			now := time.Now()
			for i, inf := range infs {
				r.Add(inf, now.Add(time.Duration(i)*time.Millisecond))
			}
			// Remove all
			for _, inf := range infs {
				r.Remove(inf)
			}
		}(g)
	}
	wg.Wait()
}

// TestStressRetxManager_ConcurrentUpdateAndRemove exercises the case where one
// goroutine calls Add (update) on an inflight while another calls Remove on it.
// Both outcomes are valid; there must be no panic, deadlock, or data race.
func TestStressRetxManager_ConcurrentUpdateAndRemove(t *testing.T) {
	const pairs = 500

	r := NewRetxManager()
	defer r.Stop()

	infs := make([]*Inflight, pairs)
	for i := range infs {
		infs[i] = &Inflight{seq: uint32(i + 1), bytes: 64}
		r.Add(infs[i], time.Now().Add(time.Second))
	}

	var wg sync.WaitGroup
	for i := range infs {
		inf := infs[i]
		wg.Add(2)
		// Updater
		go func() {
			defer wg.Done()
			r.Add(inf, time.Now().Add(50*time.Millisecond))
		}()
		// Remover
		go func() {
			defer wg.Done()
			r.Remove(inf)
		}()
	}
	wg.Wait()
}

// TestStressRetxManager_AckedBeforeAdd verifies that marking an inflight acked
// before Add is called causes Add to skip it, even under concurrent load.
func TestStressRetxManager_AckedBeforeAdd(t *testing.T) {
	const n = 1000

	r := NewRetxManager()
	defer r.Stop()

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		inf := &Inflight{seq: uint32(i + 1), bytes: 50}
		inf.acked.Store(true)
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.Add(inf, time.Now().Add(time.Second))
		}()
	}
	wg.Wait()

	r.mu.Lock()
	heapLen := r.h.Len()
	r.mu.Unlock()
	if heapLen != 0 {
		t.Errorf("heap should be empty for all-acked inflights, got len=%d", heapLen)
	}
}

// BenchmarkRetxManager_Add measures throughput of adding unique inflights.
func BenchmarkRetxManager_Add(b *testing.B) {
	r := NewRetxManager()
	defer r.Stop()
	infs := make([]*Inflight, b.N)
	for i := range infs {
		infs[i] = &Inflight{seq: uint32(i + 1), bytes: 100}
	}
	due := time.Now().Add(time.Second)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Add(infs[i], due)
	}
}

// BenchmarkRetxManager_AddRemove measures round-trip Add+Remove throughput.
func BenchmarkRetxManager_AddRemove(b *testing.B) {
	r := NewRetxManager()
	defer r.Stop()
	due := time.Now().Add(time.Second)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inf := &Inflight{seq: uint32(i + 1), bytes: 100}
		r.Add(inf, due)
		r.Remove(inf)
	}
}
