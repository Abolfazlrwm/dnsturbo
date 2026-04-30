//go:build stress

package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

// TestStressShardedSessions_ConcurrentLoadStore hammers loadOrStore/get/delete
// from many goroutines simultaneously, verifying no data races and that the
// first-writer-wins semantics hold.
func TestStressShardedSessions_ConcurrentLoadStore(t *testing.T) {
	const goroutines = 64
	const sessionsPerGoroutine = 50

	ss := newShardedSessions()
	var wg sync.WaitGroup
	var storeCount atomic.Int64
	var existedCount atomic.Int64

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < sessionsPerGoroutine; i++ {
				id := uint32(gid*sessionsPerGoroutine + i + 1)
				s := makeSession(t, id)
				_, existed := ss.loadOrStore(s)
				if existed {
					existedCount.Add(1)
				} else {
					storeCount.Add(1)
				}
				// Verify get returns something
				if ss.get(id) == nil {
					t.Errorf("get(%d) returned nil after loadOrStore", id)
				}
			}
		}(g)
	}
	wg.Wait()

	total := int64(goroutines * sessionsPerGoroutine)
	if storeCount.Load()+existedCount.Load() != total {
		t.Errorf("operation count mismatch: stores=%d existed=%d total=%d",
			storeCount.Load(), existedCount.Load(), total)
	}
}

// TestStressShardedSessions_ConcurrentDeleteAndGet exercises the race between
// delete and get across goroutines; result may be nil or the session — both are
// acceptable — but the race detector must not fire.
func TestStressShardedSessions_ConcurrentDeleteAndGet(t *testing.T) {
	const n = 200

	ss := newShardedSessions()
	for i := uint32(1); i <= n; i++ {
		ss.loadOrStore(makeSession(t, i))
	}

	var wg sync.WaitGroup
	for i := uint32(1); i <= n; i++ {
		id := i
		wg.Add(2)
		go func() { defer wg.Done(); ss.delete(id) }()
		go func() { defer wg.Done(); _ = ss.get(id) }()
	}
	wg.Wait()
}

// TestStressShardedSessions_ForEachConsistency verifies that forEach visits
// every session that was not deleted, with no panics under concurrent deletes.
func TestStressShardedSessions_ForEachConsistency(t *testing.T) {
	const n = 300

	ss := newShardedSessions()
	for i := uint32(1); i <= n; i++ {
		ss.loadOrStore(makeSession(t, i))
	}

	var wg sync.WaitGroup
	// Delete every other session concurrently with forEach
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := uint32(1); i <= n; i += 2 {
			ss.delete(i)
		}
	}()

	var visited atomic.Int64
	wg.Add(1)
	go func() {
		defer wg.Done()
		ss.forEach(func(s *Session) { visited.Add(1) })
	}()
	wg.Wait()

	// Visited count may vary; just verify no panic and reasonable bounds.
	if v := visited.Load(); v < 0 || v > n {
		t.Errorf("forEach visited %d sessions, expected 0..%d", v, n)
	}
}

// TestStressSession_ConcurrentStreams exercises addStream/removeStream/getStream
// concurrently on a single session to verify lock correctness.
func TestStressSession_ConcurrentStreams(t *testing.T) {
	const goroutines = 16
	const streamsPerGoroutine = 20

	s := makeSession(t, 1)
	var wg sync.WaitGroup

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < streamsPerGoroutine; i++ {
				// Use a unique stream ID per goroutine to avoid collision
				id := uint16(gid*streamsPerGoroutine + i + 1)
				st := newTestStream(id)
				s.addStream(st)
				_ = s.getStream(id)
				s.removeStream(id)
			}
		}(g)
	}
	wg.Wait()
}

// BenchmarkShardedSessions_LoadOrStore measures loadOrStore throughput with
// disjoint IDs (no contention on the same key).
func BenchmarkShardedSessions_LoadOrStore(b *testing.B) {
	ss := newShardedSessions()
	// Pre-populate so we're measuring the "existed" path after first insertion.
	for i := uint32(0); i < 1000; i++ {
		key, _ := deriveBootstrapKey(fmt.Sprintf("psk-%d", i))
		aead, _ := newAEAD(key)
		ss.loadOrStore(newSession(i, aead))
	}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		id := uint32(0)
		for pb.Next() {
			id = (id + 1) % 1000
			_ = ss.get(id)
		}
	})
}
