package limiter

import (
	"container/list"
	"sync"
	"time"
)

type bucket struct {
	key   [32]byte
	until time.Time
	count int
}

// limiter uses a fixed one-minute window per client certificate. The first
// request starts the window. Reconnecting with the same certificate shares
// the remaining budget. One mutex per limiter protects all peer counters
// so concurrent requests cannot race between checking and incrementing.
type limiter struct {
	max     int
	mu      sync.Mutex
	peers   map[[32]byte]*list.Element
	windows list.List
}

func newLimiter(max int) *limiter {
	return &limiter{
		max:   max,
		peers: make(map[[32]byte]*list.Element),
	}
}

// Allow consumes one message from this certificate's budget if available.
func (g *Limits) Allow(key [32]byte) bool {
	l := g.messages
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()

	// Fixed windows expire in insertion order. Retire at most one old
	// window per request, enough to admit a new peer even at capacity.
	if oldest := l.windows.Front(); oldest != nil {
		b := oldest.Value.(*bucket)
		if !now.Before(b.until) {
			l.windows.Remove(oldest)
			delete(l.peers, b.key)
		}
	}

	entry := l.peers[key]
	if entry == nil {
		if len(l.peers) >= maxTrackedPeers || l.max <= 0 {
			return false
		}

		entry = l.windows.PushBack(&bucket{key: key, until: now.Add(time.Minute)})
		l.peers[key] = entry
	}

	b := entry.Value.(*bucket)
	if !now.Before(b.until) {
		b.until = now.Add(time.Minute)
		b.count = 0

		l.windows.MoveToBack(entry)
	}

	if b.count >= l.max {
		return false
	}

	b.count++

	return true
}
