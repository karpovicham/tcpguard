package tcpguard_test

import (
	"context"
	"fmt"
	"net"

	"github.com/karpovicham/tcpguard"
)

func ExampleRequireAuth() {
	who := tcpguard.RequireAuth(func(_ context.Context, r tcpguard.Request) (any, error) {
		return r.User, nil
	})
	ctx := context.Background()
	_, err := who(ctx, tcpguard.Request{})
	fmt.Println(err)
	user, err := who(ctx, tcpguard.Request{User: "alex"})
	fmt.Println(user, err)
	// Output:
	// UNAUTHENTICATED
	// alex <nil>
}

// The test harness provides server and client identities signed by a test CA.
// For local development, use echo.Identity("server") and echo.Identity("client").
func ExampleServer_Handle() {
	s := &tcpguard.Server{Identity: server}
	s.Handle("ping", func(context.Context, tcpguard.Request) (any, error) {
		return "pong", nil
	})

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()

	c, err := tcpguard.Dial(ctx, l.Addr().String(), client)
	if err != nil {
		panic(err)
	}
	defer func() { _ = c.Close() }()

	var reply string
	if err := c.Call(ctx, "ping", nil, &reply); err != nil {
		panic(err)
	}

	fmt.Println(reply)

	cancel()

	if err := <-done; err != nil {
		panic(err)
	}
	// Output: pong
}
