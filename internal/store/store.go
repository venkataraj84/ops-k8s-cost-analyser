// Package store provides a lock-free, read-optimized snapshot store.
//
// The whole point of the engine's "no latency" design: background collectors
// build a fresh *model.Snapshot on each refresh tick and atomically swap it in.
// API and WebSocket readers do a single atomic load (O(1), no mutex), so reads
// never block on collection or contend with each other.
package store

import (
	"sync"
	"sync/atomic"

	"ops-engine/internal/model"
)

// Store holds the current snapshot plus a tiny pub/sub for live updates.
type Store struct {
	current atomic.Pointer[model.Snapshot]

	mu          sync.Mutex
	subscribers map[chan *model.Snapshot]struct{}
}

// New returns an empty store with a placeholder snapshot so readers never get nil.
func New() *Store {
	s := &Store{subscribers: make(map[chan *model.Snapshot]struct{})}
	s.current.Store(&model.Snapshot{DataSource: "initializing"})
	return s
}

// Load returns the current snapshot. Lock-free and safe for concurrent use.
func (s *Store) Load() *model.Snapshot {
	return s.current.Load()
}

// Publish swaps in a new snapshot and notifies subscribers without blocking.
func (s *Store) Publish(snap *model.Snapshot) {
	s.current.Store(snap)

	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subscribers {
		// Non-blocking send: a slow consumer simply misses an intermediate
		// snapshot rather than stalling the publisher.
		select {
		case ch <- snap:
		default:
		}
	}
}

// Subscribe registers a channel for live snapshot pushes. The returned
// unsubscribe func must be called to release resources.
func (s *Store) Subscribe() (<-chan *model.Snapshot, func()) {
	ch := make(chan *model.Snapshot, 1)

	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()

	unsub := func() {
		s.mu.Lock()
		if _, ok := s.subscribers[ch]; ok {
			delete(s.subscribers, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
	return ch, unsub
}
