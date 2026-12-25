package tcpguard_test

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	guard "github.com/karpovicham/tcpguard"
	"github.com/karpovicham/tcpguard/internal/demo"
)

type temporaryAcceptError struct{}

func (temporaryAcceptError) Error() string   { return "temporary accept failure" }
func (temporaryAcceptError) Timeout() bool   { return false }
func (temporaryAcceptError) Temporary() bool { return true }

type retryListener struct {
	net.Listener
	failed atomic.Bool
	err    error
}

func (l *retryListener) Accept() (net.Conn, error) {
	if l.failed.CompareAndSwap(false, true) {
		return nil, l.err
	}
	return l.Listener.Accept()
}

func TestAcceptRetriesTemporaryError(t *testing.T) {
	base, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &retryListener{Listener: base, err: temporaryAcceptError{}}
	s := demo.Server()
	s.Identity = server
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()

	c, err := guard.Dial(t.Context(), base.Addr().String(), client)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestHandlePanicsWhileServing(t *testing.T) {
	var srv *guard.Server
	addr := start(t, 0, func(s *guard.Server) { srv = s })
	c := connect(t, addr)
	if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Handle during Serve did not panic")
		}
	}()
	srv.Handle("late", func(context.Context, guard.Request) (any, error) { return nil, nil })
}

func TestShutdownBeforeServe(t *testing.T) {
	s := new(guard.Server)
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(context.Background(), l); !errors.Is(err, guard.ErrServerClosed) {
		t.Fatalf("Serve after Shutdown: %v", err)
	}
}

func TestAcceptReturnsPermanentError(t *testing.T) {
	base, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	want := errors.New("permanent accept failure")
	l := &retryListener{Listener: base, err: want}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	s := &guard.Server{Identity: server}
	if err := s.Serve(ctx, l); !errors.Is(err, want) {
		t.Fatalf("Serve returned %v, want %v", err, want)
	}
}
