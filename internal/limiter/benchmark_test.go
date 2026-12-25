package limiter

import (
	"encoding/binary"
	"math"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func BenchmarkMultiplePeers(b *testing.B) {
	g := New(runtime.GOMAXPROCS(0), math.MaxInt)
	var next atomic.Uint64

	b.RunParallel(func(pb *testing.PB) {
		var key [32]byte
		binary.LittleEndian.PutUint64(key[:], next.Add(1))
		for pb.Next() {
			g.Allow(key)
		}
	})
}

func BenchmarkLimiterCleanup(b *testing.B) {
	g := New(1, 1)
	var key [32]byte
	for i := range maxTrackedPeers {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		if !g.Allow(key) {
			b.Fatal("failed to fill the window queue")
		}
	}

	next := uint64(maxTrackedPeers)
	for b.Loop() {
		// Force one expiry per admission without sleeping or reading a fake clock.
		g.messages.windows.Front().Value.(*bucket).until = time.Time{}
		binary.LittleEndian.PutUint64(key[:], next)
		next++
		if !g.Allow(key) {
			b.Fatal("failed to replace expired peer")
		}
	}

	if len(g.messages.peers) != maxTrackedPeers || g.messages.windows.Len() != maxTrackedPeers {
		b.Fatal("record count changed")
	}
}
