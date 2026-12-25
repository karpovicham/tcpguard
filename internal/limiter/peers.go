// Package limiter tracks active peers and fixed-window message budgets.
package limiter

import "sync"

// maxTrackedPeers bounds rate-limit records retained across reconnects.
const maxTrackedPeers = 10_000

// Limits.mu protects active connection counts per certificate. The message
// limiter has its own mutex, so checking a budget does not block peer admission.
type Limits struct {
	mu       sync.Mutex
	active   map[[32]byte]int
	maxPeers int
	messages *limiter
}

func New(maxPeers, messagesPerMinute int) *Limits {
	return &Limits{
		active:   make(map[[32]byte]int),
		maxPeers: maxPeers,
		messages: newLimiter(messagesPerMinute),
	}
}

// Track live connections separately from budgets, which survive reconnects.
func (g *Limits) Acquire(key [32]byte) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.active[key] == 0 && len(g.active) >= g.maxPeers {
		return false
	}

	g.active[key]++

	return true
}

func (g *Limits) Release(key [32]byte) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.active[key]--
	if g.active[key] == 0 {
		delete(g.active, key)
	}
}
