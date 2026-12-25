package limiter

import (
	"testing"
	"time"
)

func TestPeerSlots(t *testing.T) {
	for _, n := range []int{1, 2} {
		g := New(n, 1)
		for i := range n {
			if !g.Acquire([32]byte{byte(i)}) {
				t.Fatal("rejected early")
			}
		}

		var first [32]byte

		extra := [32]byte{99}
		if !g.Acquire(first) || g.Acquire(extra) {
			t.Fatal("incorrect distinct peer count")
		}

		g.Release(first)

		if g.Acquire(extra) {
			t.Fatal("released active peer")
		}

		g.Release(first)

		if !g.Acquire(extra) {
			t.Fatal("slot not reused")
		}
	}
}

func TestWindowReset(t *testing.T) {
	g := New(2, 1)

	peer := [32]byte{1}
	if !g.Allow(peer) || g.Allow(peer) {
		t.Fatal("message budget")
	}

	if !g.Allow([32]byte{2}) {
		t.Fatal("shared budget")
	}

	g.messages.peers[peer].Value.(*bucket).until = time.Now().Add(-time.Second)
	if !g.Allow(peer) {
		t.Fatal("expired budget")
	}
}

func TestZeroLimitsAreEnforced(t *testing.T) {
	g := New(0, 0)

	var key [32]byte
	if g.Acquire(key) || g.Allow(key) {
		t.Fatal("zero limits must deny admission and messages")
	}
}

func TestCapacityCleanup(t *testing.T) {
	g := New(1, 1)
	for i := range maxTrackedPeers {
		if !g.Allow([32]byte{byte(i), byte(i >> 8)}) {
			t.Fatal(i)
		}
	}

	extra := [32]byte{255, 255}
	if g.Allow(extra) {
		t.Fatal("capacity exceeded")
	}

	for _, key := range [][32]byte{{0}, {1}, {2}} {
		g.messages.peers[key].Value.(*bucket).until = time.Now().Add(-time.Minute)
	}

	if !g.Allow(extra) || !g.Allow([32]byte{2}) || g.Allow(extra) {
		t.Fatal("incorrect expiry")
	}

	if len(g.messages.peers) != g.messages.windows.Len() {
		t.Fatal("stale window")
	}
}

func BenchmarkMessageLimiter(b *testing.B) {
	g := New(1, int(^uint(0)>>1))
	for b.Loop() {
		g.Allow([32]byte{})
	}
}

func BenchmarkMessageLimiterParallel(b *testing.B) {
	g := New(1, int(^uint(0)>>1))

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			g.Allow([32]byte{})
		}
	})
}

func BenchmarkPeerAcquireRelease(b *testing.B) {
	g := New(1, 1)
	for b.Loop() {
		g.Acquire([32]byte{})
		g.Release([32]byte{})
	}
}
