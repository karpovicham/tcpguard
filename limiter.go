package tcpguard

import (
	"crypto/sha256"
	"crypto/x509"
	"sync"
	"time"
)

// Count attempts before authentication, including concurrent attempts on other connections.
type bucket struct {
	until time.Time
	count int
}
type limiter struct {
	mu    sync.Mutex
	peers map[[32]byte]bucket
}

func newLimiter() *limiter { return &limiter{peers: make(map[[32]byte]bucket)} }
func (l *limiter) allow(peer *x509.Certificate) bool {
	key := sha256.Sum256(peer.Raw)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, found := l.peers[key]
	if !found && len(l.peers) >= 10000 {
		for k, v := range l.peers {
			if !now.Before(v.until) {
				delete(l.peers, k)
			}
		}
		if len(l.peers) >= 10000 {
			return false
		}
	}
	if !now.Before(b.until) {
		b = bucket{until: now.Add(time.Minute)}
	}
	if b.count >= 5 {
		return false
	}
	b.count++
	l.peers[key] = b
	return true
}
