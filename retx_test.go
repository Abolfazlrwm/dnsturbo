package main

import (
	"testing"
	"time"
)

func makeInflight(seq uint32) *Inflight {
	return &Inflight{seq: seq, bytes: 100}
}

func TestRetxManager_AddAndRemove(t *testing.T) {
	r := NewRetxManager()
	inf := makeInflight(1)
	due := time.Now().Add(100 * time.Millisecond)
	r.Add(inf, due)
	if r.Remove(inf) == false {
		t.Error("Remove should succeed for an added item")
	}
	if r.Remove(inf) == true {
		t.Error("Remove should fail for an already-removed item")
	}
}

func TestRetxManager_SkipsAcked(t *testing.T) {
	r := NewRetxManager()
	inf := makeInflight(2)
	inf.acked.Store(true)
	r.Add(inf, time.Now().Add(time.Second))
	// Should not be in the heap
	r.mu.Lock()
	n := r.h.Len()
	r.mu.Unlock()
	if n != 0 {
		t.Errorf("acked inflight should not be added to heap, got len=%d", n)
	}
}

func TestRetxManager_UpdateDue(t *testing.T) {
	r := NewRetxManager()
	inf := makeInflight(3)
	due1 := time.Now().Add(500 * time.Millisecond)
	due2 := time.Now().Add(100 * time.Millisecond)
	r.Add(inf, due1)
	r.Add(inf, due2) // update: should replace due1 with due2
	r.mu.Lock()
	top := r.h[0]
	r.mu.Unlock()
	if !top.due.Equal(due2) {
		t.Errorf("expected updated due time, got %v want %v", top.due, due2)
	}
}

func TestRetxManager_HeapOrdering(t *testing.T) {
	r := NewRetxManager()
	now := time.Now()
	infs := []*Inflight{makeInflight(1), makeInflight(2), makeInflight(3)}
	// Insert in reverse order
	r.Add(infs[2], now.Add(300*time.Millisecond))
	r.Add(infs[0], now.Add(100*time.Millisecond))
	r.Add(infs[1], now.Add(200*time.Millisecond))

	r.mu.Lock()
	top := r.h[0]
	r.mu.Unlock()
	// Minimum due should be at top (infs[0] with 100ms)
	if top.inf != infs[0] {
		t.Errorf("heap top should be earliest due, got seq=%d", top.inf.seq)
	}
}

func TestRetxManager_RemoveNonExistent(t *testing.T) {
	r := NewRetxManager()
	inf := makeInflight(99)
	if r.Remove(inf) {
		t.Error("Remove on never-added item should return false")
	}
}

func TestRetxManager_Stop(t *testing.T) {
	r := NewRetxManager()
	r.Stop()
	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if !closed {
		t.Error("Stop should set closed=true")
	}
}

func TestRetxManager_DetachPopped(t *testing.T) {
	r := NewRetxManager()
	inf := makeInflight(5)
	due := time.Now().Add(50 * time.Millisecond)
	r.Add(inf, due)
	r.mu.Lock()
	it := r.h[0]
	r.mu.Unlock()
	r.DetachPopped(inf, it)
	r.mu.Lock()
	_, inMap := r.infMap[inf]
	r.mu.Unlock()
	if inMap {
		t.Error("DetachPopped should remove from infMap")
	}
	inf.retxMu.Lock()
	retxIt := inf.retxIt
	inf.retxMu.Unlock()
	if retxIt != nil {
		t.Error("DetachPopped should nil out inf.retxIt")
	}
}
