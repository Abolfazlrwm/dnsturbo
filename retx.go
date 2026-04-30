package main

import (
	"container/heap"
	"sync"
	"sync/atomic"
	"time"
)

type Inflight struct {
	sess      *Session
	stream    *Stream
	seq       uint32
	payload   []byte // [seq:4][sendMs:4][data]
	sent      time.Time
	rto       time.Duration
	retxCount int // Phase 3: tracks retransmissions for Karn's algorithm
	bytes     int64
	acked     atomic.Bool
	retxMu    sync.Mutex
	retxIt    *retxItem
}

type retxItem struct {
	due   time.Time
	inf   *Inflight
	index int
}
type retxHeap []*retxItem

func (h retxHeap) Len() int           { return len(h) }
func (h retxHeap) Less(i, j int) bool { return h[i].due.Before(h[j].due) }
func (h retxHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i]; h[i].index = i; h[j].index = j }
func (h *retxHeap) Push(x any)        { it := x.(*retxItem); it.index = len(*h); *h = append(*h, it) }
func (h *retxHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

type RetxManager struct {
	mu     sync.Mutex
	cond   *sync.Cond
	h      retxHeap
	infMap map[*Inflight]*retxItem
	closed bool
}

func NewRetxManager() *RetxManager {
	r := &RetxManager{
		infMap: make(map[*Inflight]*retxItem),
	}
	r.cond = sync.NewCond(&r.mu)
	heap.Init(&r.h)
	return r
}

func (r *RetxManager) Add(inf *Inflight, due time.Time) {
	r.mu.Lock()
	inf.retxMu.Lock()
	if inf.acked.Load() {
		inf.retxMu.Unlock()
		r.mu.Unlock()
		return
	}
	if inf.retxIt != nil {
		inf.retxIt.due = due
		heap.Fix(&r.h, inf.retxIt.index)
		inf.retxMu.Unlock()
		r.cond.Signal()
		r.mu.Unlock()
		return
	}
	it := &retxItem{due: due, inf: inf}
	heap.Push(&r.h, it)
	inf.retxIt = it
	r.infMap[inf] = it
	inf.retxMu.Unlock()
	r.cond.Signal()
	r.mu.Unlock()
}

func (r *RetxManager) Remove(inf *Inflight) bool {
	r.mu.Lock()
	inf.retxMu.Lock()
	it, ok := r.infMap[inf]
	if !ok {
		inf.retxMu.Unlock()
		r.mu.Unlock()
		return false
	}
	delete(r.infMap, inf)
	inf.retxIt = nil
	idx := it.index
	if idx >= 0 && idx < len(r.h) && r.h[idx] == it {
		heap.Remove(&r.h, idx)
	}
	inf.retxMu.Unlock()
	r.mu.Unlock()
	return true
}

func (r *RetxManager) DetachPopped(inf *Inflight, it *retxItem) {
	r.mu.Lock()
	delete(r.infMap, inf)
	r.mu.Unlock()
	inf.retxMu.Lock()
	if inf.retxIt == it {
		inf.retxIt = nil
	}
	inf.retxMu.Unlock()
}

func (r *RetxManager) Stop() {
	r.mu.Lock()
	r.closed = true
	r.cond.Broadcast()
	r.mu.Unlock()
}
