package tcpguard_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	guard "github.com/karpovicham/tcpguard"
)

func BenchmarkEchoRequest(b *testing.B) {
	addr := start(b, 0, func(s *guard.Server) { s.MessagesPerMinute = math.MaxInt })

	c, err := guard.Dial(b.Context(), addr, client)
	if err != nil {
		b.Fatal(err)
	}

	defer func() { _ = c.Close() }()

	var reply string
	for b.Loop() {
		if err := c.Call(b.Context(), "echo", "hello", &reply); err != nil || reply != "hello" {
			b.Fatal(reply, err)
		}
	}
}

func BenchmarkConcurrentConnections(b *testing.B) {
	addr := start(b, 0, func(s *guard.Server) { s.MessagesPerMinute = math.MaxInt; s.MaxConnections = 1024 })
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c, err := guard.Dial(b.Context(), addr, client)
			if err != nil {
				b.Error(err)
				return
			}

			err = c.Call(b.Context(), "ping", nil, nil)
			_ = c.Close()

			if err != nil {
				b.Error(err)
				return
			}
		}
	})
}

// BenchmarkMiddlewareChain isolates the cost of successful authorization checks.
func BenchmarkMiddlewareChain(b *testing.B) {
	for _, depth := range []int{0, 1, 5, 10} {
		b.Run(fmt.Sprintf("%d", depth), func(b *testing.B) {
			var handler guard.Handler = func(context.Context, guard.Request) (any, error) { return nil, nil }
			for range depth {
				handler = guard.RequireAuth(handler)
			}
			ctx := b.Context()
			req := guard.Request{User: "alex"}
			for b.Loop() {
				if _, err := handler(ctx, req); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
