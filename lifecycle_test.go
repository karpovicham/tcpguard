package tcpguard_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	guard "github.com/karpovicham/tcpguard"
)

func TestLogoutAtLimit(t *testing.T) {
	c := connect(t, start(t, 0, func(s *guard.Server) { s.MessagesPerMinute = 1 }))
	for _, tc := range []struct {
		method string
		want   error
	}{
		{"auth.login", nil}, {"ping", guard.Limited}, {"auth.logout", nil}, {"auth.logout", guard.Limited},
	} {
		if err := c.Call(t.Context(), tc.method, credentials, nil); !errors.Is(err, tc.want) {
			t.Fatalf("%s: %v", tc.method, err)
		}
	}
}

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func TestRecoveryAndLogPrivacy(t *testing.T) {
	var logs logBuffer

	addr := start(t, 0, func(s *guard.Server) {
		s.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
		s.Handle("panic", func(context.Context, guard.Request) (any, error) { panic("private-value") })
		s.Handle("wrapped", func(context.Context, guard.Request) (any, error) {
			return nil, fmt.Errorf("private-value: %w", guard.Invalid)
		})
	})

	c := connect(t, addr)
	if err := c.Call(t.Context(), "auth.login", credentials, nil); err != nil {
		t.Fatal(err)
	}

	for _, method := range []string{"panic", "wrapped"} {
		if err := c.Call(t.Context(), method, "private-value", nil); !errors.Is(err, guard.Internal) {
			t.Fatal(err)
		}
	}

	if err := c.Call(t.Context(), "whoami", nil, nil); !errors.Is(err, guard.Unauthenticated) {
		t.Fatal(err)
	}

	if err := connect(t, addr).Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}

	logs.mu.Lock()
	defer logs.mu.Unlock()

	text := logs.buf.String()
	if !strings.Contains(text, "callback panic") || strings.Contains(text, "private-value") || strings.Contains(text, "password") {
		t.Fatalf("unexpected logs: %s", text)
	}
}

func TestAuthenticatorPanic(t *testing.T) {
	c := connect(t, start(t, 0, func(s *guard.Server) {
		s.Authenticate = func(context.Context, *x509.Certificate, string, string) (string, error) { panic("oops") }
	}))
	if err := c.Call(t.Context(), "auth.login", credentials, nil); !errors.Is(err, guard.Internal) {
		t.Fatal(err)
	}

	if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRequestTimeout(t *testing.T) {
	c := connect(t, start(t, 0, func(s *guard.Server) {
		s.RequestTimeout = 80 * time.Millisecond
		s.Handle("wait", func(ctx context.Context, _ guard.Request) (any, error) { <-ctx.Done(); return nil, ctx.Err() })
	}))

	time.Sleep(120 * time.Millisecond)

	if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}

	if err := c.Call(t.Context(), "wait", nil, nil); !errors.Is(err, guard.TimedOut) {
		t.Fatal(err)
	}

	if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestIdleTimeout(t *testing.T) {
	c := connect(t, start(t, 0, func(s *guard.Server) { s.IdleTimeout = 100 * time.Millisecond }))
	if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}

	time.Sleep(250 * time.Millisecond)

	if err := c.Call(t.Context(), "ping", nil, nil); err == nil {
		t.Fatal("idle client remained open")
	}
}

func TestConnectionCapacity(t *testing.T) {
	addr := start(t, 0, func(s *guard.Server) { s.MaxConnections = 1 })

	c := connect(t, addr)
	if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}

	other, err := guard.Dial(t.Context(), addr, client)
	if err == nil {
		_ = other.Close()

		t.Fatal("admitted excess connection")
	}
}

func TestShutdownActive(t *testing.T) {
	for _, force := range []bool{false, true} {
		var srv *guard.Server

		entered := make(chan struct{})
		release := make(chan struct{})
		addr := start(t, 0, func(s *guard.Server) {
			srv = s
			s.Handle("work", func(ctx context.Context, _ guard.Request) (any, error) {
				close(entered)

				select {
				case <-release:
					return "ok", nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			})
		})
		c := connect(t, addr)

		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()

		result := make(chan error, 1)
		go func() { result <- c.Call(ctx, "work", nil, nil) }()

		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}

		if force {
			expired, stop := context.WithCancel(ctx)
			stop()

			if err := srv.Shutdown(expired); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}

			if err := <-result; err == nil {
				t.Fatal("expected interrupted connection")
			}

			continue
		}

		done := make(chan error, 1)
		go func() { done <- srv.Shutdown(ctx) }()
		// Wait until the listener closes before allowing the handler to reply.
		for {
			probe, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
			if err != nil {
				break
			}

			_ = probe.Close()

			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}

			time.Sleep(time.Millisecond)
		}

		close(release)

		if err := <-result; err != nil {
			t.Fatal(err)
		}

		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestClientCancellation(t *testing.T) {
	entered := make(chan struct{})

	release := make(chan struct{})
	defer close(release)

	c := connect(t, start(t, 0, func(s *guard.Server) {
		s.Handle("wait", func(ctx context.Context, _ guard.Request) (any, error) {
			close(entered)

			select {
			case <-release:
			case <-ctx.Done():
			}

			return nil, nil
		})
	}))

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	result := make(chan error, 1)
	go func() { result <- c.Call(ctx, "wait", nil, nil) }()

	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	cancel()

	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestTLSIdentityChecks(t *testing.T) {
	addr := start(t, 0)
	roots := clientRoots(t)
	_, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: roots, ServerName: "wrong.invalid"})

	var mismatch x509.HostnameError
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected hostname mismatch, got %v", err)
	}

	// In TLS 1.3 the client can finish its handshake before seeing the server alert.
	c, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: roots})
	if err == nil {
		defer func() { _ = c.Close() }()

		if err = c.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}

		_, _ = fmt.Fprintln(c, `{"version":1,"id":1,"method":"ping"}`)
		_, err = c.Read(make([]byte, 1))
	}

	if err == nil || !strings.Contains(err.Error(), "certificate required") {
		t.Fatalf("expected missing certificate alert, got %v", err)
	}
}

func TestIndependentPeers(t *testing.T) {
	// Issue a second leaf with the test CA and a fresh key.
	dir := t.TempDir()
	second := guard.Identity{CAFile: client.CAFile, CertFile: filepath.Join(dir, "client.pem"), KeyFile: filepath.Join(dir, "client.key")}
	csr := filepath.Join(dir, "client.csr")

	caKey := filepath.Join(filepath.Dir(client.CAFile), "ca.key")
	for _, args := range [][]string{
		{"req", "-new", "-newkey", "rsa:2048", "-nodes", "-keyout", second.KeyFile, "-out", csr, "-subj", "/CN=test-peer"},
		{"x509", "-req", "-in", csr, "-CA", second.CAFile, "-CAkey", caKey, "-set_serial", "12345", "-days", "1", "-out", second.CertFile},
	} {
		if out, err := exec.Command("openssl", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}

	for _, capacity := range []int{1, 2} {
		addr := start(t, 0, func(s *guard.Server) { s.MaxPeers = capacity; s.MessagesPerMinute = 1 })

		first := connect(t, addr)
		if err := first.Call(t.Context(), "ping", nil, nil); err != nil {
			t.Fatal(err)
		}

		other, err := guard.Dial(t.Context(), addr, second)
		if err != nil {
			t.Fatal(err)
		}

		err = other.Call(t.Context(), "ping", nil, nil)
		_ = other.Close()

		if capacity == 1 && err == nil {
			t.Fatal("excess peer admitted")
		}

		if capacity == 2 && err != nil {
			t.Fatalf("independent peer rejected: %v", err)
		}
	}
}

func TestMiddlewareOrder(t *testing.T) {
	prefix := func(value string) guard.Middleware {
		return func(next guard.Handler) guard.Handler {
			return func(ctx context.Context, r guard.Request) (any, error) {
				r.User += value
				return next(ctx, r)
			}
		}
	}
	addr := start(t, 0, func(s *guard.Server) {
		s.Handle("order", func(_ context.Context, r guard.Request) (any, error) { return r.User, nil }, prefix("a"), prefix("b"))
	})

	var result string
	if err := connect(t, addr).Call(t.Context(), "order", nil, &result); err != nil || result != "ab" {
		t.Fatal(result, err)
	}
}
