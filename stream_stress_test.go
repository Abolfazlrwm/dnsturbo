//go:build stress

package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestStressStream_ConcurrentSendCh verifies that many producers can write to
// a stream's sendCh without deadlock or data races while a consumer drains it.
func TestStressStream_ConcurrentSendCh(t *testing.T) {
	const producers = 32
	const framesPerProducer = 50

	st := newTestStream(1)
	st.setReady()

	var produced atomic.Int64
	var consumed atomic.Int64

	var wg sync.WaitGroup

	// Consumer
	wg.Add(1)
	go func() {
		defer wg.Done()
		expected := int64(producers * framesPerProducer)
		for consumed.Load() < expected {
			select {
			case <-st.sendCh:
				consumed.Add(1)
			case <-time.After(5 * time.Second):
				return
			}
		}
	}()

	// Producers
	s := makeSession(t, 1)
	for g := 0; g < producers; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < framesPerProducer; i++ {
				f := Frame{
					sess:    s,
					sid:     1,
					typ:     pktData,
					payload: []byte("stress"),
					bytes:   10,
				}
				select {
				case st.sendCh <- f:
					produced.Add(1)
				case <-time.After(5 * time.Second):
					t.Errorf("producer %d timed out on frame %d", gid, i)
					return
				}
			}
		}(g)
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatalf("stream sendCh stress timed out (produced=%d consumed=%d)",
			produced.Load(), consumed.Load())
	}

	if p, c := produced.Load(), consumed.Load(); p != c {
		t.Errorf("produced=%d consumed=%d mismatch", p, c)
	}
}

// TestStressStream_ConcurrentStateTransitions tests that calling setReady and
// markClosing and finishClose concurrently on many streams does not panic.
func TestStressStream_ConcurrentStateTransitions(t *testing.T) {
	const n = 500

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		st := newTestStream(uint16(i + 1))
		wg.Add(3)
		go func(s *Stream) {
			defer wg.Done()
			s.setReady()
		}(st)
		go func(s *Stream) {
			defer wg.Done()
			s.markClosing()
		}(st)
		go func(s *Stream) {
			defer wg.Done()
			s.finishClose()
		}(st)
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent state transition stress timed out")
	}
}

// TestStressStream_ConcurrentInQueue verifies that sending to and receiving
// from st.inQueue concurrently does not cause races or panics.
func TestStressStream_ConcurrentInQueue(t *testing.T) {
	const senders = 16
	const msgsPerSender = 30

	cfg := testConfig()
	cfg.StreamInQueue = senders * msgsPerSender * 2
	st := newStream(1, nil, "stress:80", cfg)
	st.setReady()

	var wg sync.WaitGroup
	var sent atomic.Int64
	var received atomic.Int64

	// Senders
	for g := 0; g < senders; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < msgsPerSender; i++ {
				select {
				case st.inQueue <- []byte("data"):
					sent.Add(1)
				case <-time.After(5 * time.Second):
					return
				}
			}
		}()
	}

	// Receiver
	total := int64(senders * msgsPerSender)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for received.Load() < total {
			select {
			case b := <-st.inQueue:
				if b != nil {
					received.Add(1)
				}
			case <-time.After(5 * time.Second):
				return
			}
		}
	}()

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatalf("inQueue stress timed out (sent=%d received=%d)", sent.Load(), received.Load())
	}
}

// BenchmarkStreamSendCh measures the throughput of enqueueing frames to a
// stream's sendCh with a concurrent drainer.
func BenchmarkStreamSendCh(b *testing.B) {
	st := newTestStream(1)
	st.setReady()
	key, _ := deriveBootstrapKey("bench-psk")
	aead, _ := newAEAD(key)
	s := newSession(1, aead)

	// Drain goroutine
	go func() {
		for range st.sendCh {
		}
	}()

	f := Frame{sess: s, sid: 1, typ: pktData, payload: []byte("bench"), bytes: 9}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st.sendCh <- f
	}
}
