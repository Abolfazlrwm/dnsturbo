//go:build stress

package main

import (
	"sync"
	"sync/atomic"
	"testing"
)

// TestStressDNS_ConcurrentWrapUnwrap runs dnsWrap/dnsUnwrap in parallel across
// many goroutines, verifying round-trip correctness and no data races.
func TestStressDNS_ConcurrentWrapUnwrap(t *testing.T) {
	const goroutines = 64
	const itersPerGoroutine = 200

	cfg := testConfig()
	payload := make([]byte, 256)
	for i := range payload {
		payload[i] = byte(i)
	}

	var failures atomic.Int64
	var wg sync.WaitGroup

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(response bool) {
			defer wg.Done()
			for i := 0; i < itersPerGoroutine; i++ {
				wrapped := dnsWrap(payload, response, cfg)
				got, err := dnsUnwrap(wrapped)
				if err != nil {
					failures.Add(1)
					return
				}
				if len(got) != len(payload) {
					failures.Add(1)
					return
				}
				for j := range payload {
					if got[j] != payload[j] {
						failures.Add(1)
						return
					}
				}
			}
		}(g%2 == 0)
	}
	wg.Wait()

	if n := failures.Load(); n > 0 {
		t.Errorf("%d DNS wrap/unwrap round-trip failures", n)
	}
}

// TestStressDNS_VaryingPayloadSizes tests wrap/unwrap under concurrent load
// with payloads of different sizes to catch boundary-condition races.
func TestStressDNS_VaryingPayloadSizes(t *testing.T) {
	cfg := testConfig()
	sizes := []int{1, 16, 64, 128, 256, 512, 900}

	var failures atomic.Int64
	var wg sync.WaitGroup

	for _, sz := range sizes {
		sz := sz
		wg.Add(1)
		go func() {
			defer wg.Done()
			pl := make([]byte, sz)
			for i := range pl {
				pl[i] = byte(sz + i)
			}
			for iter := 0; iter < 300; iter++ {
				w := dnsWrap(pl, iter%2 == 0, cfg)
				got, err := dnsUnwrap(w)
				if err != nil || len(got) != sz {
					failures.Add(1)
					return
				}
			}
		}()
	}
	wg.Wait()

	if n := failures.Load(); n > 0 {
		t.Errorf("%d failures in varying-size wrap/unwrap stress", n)
	}
}

// BenchmarkDNSWrap measures dnsWrap throughput for a 256-byte payload.
func BenchmarkDNSWrap(b *testing.B) {
	cfg := testConfig()
	cfg.DNSPadVariance = 0
	payload := make([]byte, 256)
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = dnsWrap(payload, false, cfg)
	}
}

// BenchmarkDNSUnwrap measures dnsUnwrap throughput.
func BenchmarkDNSUnwrap(b *testing.B) {
	cfg := testConfig()
	cfg.DNSPadVariance = 0
	payload := make([]byte, 256)
	wrapped := dnsWrap(payload, false, cfg)
	b.SetBytes(int64(len(wrapped)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = dnsUnwrap(wrapped)
	}
}
