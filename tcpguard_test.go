package tcpguard_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	guard "github.com/karpovicham/tcpguard"
	"github.com/karpovicham/tcpguard/internal/demo"
)

var server, client, foreign guard.Identity

func fixtures(root string) (guard.Identity, guard.Identity) {
	script, err := os.ReadFile("scripts/gen_certs.sh")
	if err != nil {
		panic(err)
	}

	dir := filepath.Join(root, "scripts")
	if err = os.MkdirAll(dir, 0700); err != nil {
		panic(err)
	}

	path := filepath.Join(dir, "gen_certs.sh")
	if err = os.WriteFile(path, script, 0700); err != nil {
		panic(err)
	}

	if b, err := exec.Command("sh", path).CombinedOutput(); err != nil {
		panic(string(b) + err.Error())
	}

	id := func(name string) guard.Identity {
		d := filepath.Join(root, "etc") + "/"

		return guard.Identity{
			CertFile: d + name + ".pem",
			KeyFile:  d + name + ".key",
			CAFile:   d + "ca.pem",
		}
	}

	return id("server"), id("client")
}

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "guard-test")
	if err != nil {
		panic(err)
	}

	server, client = fixtures(root)
	_, foreign = fixtures(filepath.Join(root, "foreign"))
	foreign.CAFile = client.CAFile
	code := m.Run()

	if err := os.RemoveAll(root); err != nil {
		panic(err)
	}

	os.Exit(code)
}

func start(t testing.TB, ttl time.Duration, configure ...func(*guard.Server)) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	s := demo.Server()
	s.Identity = server

	s.SessionTTL = ttl
	for _, fn := range configure {
		fn(s)
	}

	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()

	t.Cleanup(func() {
		cancel()

		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("shutdown timeout")
		}
	})

	return l.Addr().String()
}

func connect(t *testing.T, addr string) *guard.Client {
	c, err := guard.Dial(t.Context(), addr, client)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = c.Close() })

	return c
}

var credentials = map[string]string{"username": "alex", "password": "password"}

func TestSessions(t *testing.T) {
	addr := start(t, 0)
	c := connect(t, addr)
	ctx := t.Context()
	check := func(c *guard.Client, m string, data any, want error) {
		t.Helper()

		if err := c.Call(ctx, m, data, nil); !errors.Is(err, want) {
			t.Fatalf("%s: got %v want %v", m, err, want)
		}
	}
	check(c, "whoami", nil, guard.Unauthenticated)
	check(c, "missing", nil, guard.Unknown)
	check(c, "auth.login", credentials, nil)
	check(c, "whoami", nil, nil)
	check(connect(t, addr), "whoami", nil, guard.Unauthenticated)
	check(c, "auth.logout", nil, nil)
	check(c, "whoami", nil, guard.Unauthenticated)
}

func TestExpiry(t *testing.T) {
	c := connect(t, start(t, time.Nanosecond))
	if err := c.Call(t.Context(), "auth.login", credentials, nil); err != nil {
		t.Fatal(err)
	}

	if err := c.Call(t.Context(), "whoami", nil, nil); !errors.Is(err, guard.Unauthenticated) {
		t.Fatal(err)
	}
}

func TestLoginSharesMessageBudget(t *testing.T) {
	addr := start(t, 0)

	c := connect(t, addr)

	for range 6 {
		invalid := map[string]string{"username": "alex", "password": "bad"}
		if err := c.Call(t.Context(), "auth.login", invalid, nil); !errors.Is(err, guard.Unauthenticated) {
			t.Fatalf("failed login: %v", err)
		}
	}

	_ = c.Close()

	c = connect(t, addr)
	for range guard.DefaultMessagesPerMinute - 6 {
		if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
			t.Fatal(err)
		}
	}

	if err := c.Call(t.Context(), "auth.login", credentials, nil); !errors.Is(err, guard.Limited) {
		t.Fatalf("expected shared limit, got %v", err)
	}
}

func TestRejectForeignCertificate(t *testing.T) {
	addr := start(t, 0)
	// Force the foreign leaf onto the wire even though its issuer isn't requested.
	pair, err := tls.LoadX509KeyPair(foreign.CertFile, foreign.KeyFile)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &tls.Config{
		RootCAs: clientRoots(t),
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return &pair, nil
		},
	}

	c, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()

	if err := c.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// The server may reject the certificate before this write completes.
	_, _ = fmt.Fprintln(c, `{"version":1,"id":1,"method":"ping"}`)

	var b [1]byte
	if _, err = c.Read(b[:]); err == nil || !strings.Contains(err.Error(), "unknown certificate authority") {
		t.Fatalf("expected TLS unknown CA alert, got %v", err)
	}
}

func clientRoots(t *testing.T) *x509.CertPool {
	b, err := os.ReadFile(client.CAFile)
	if err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(b) {
		t.Fatal("bad CA")
	}

	return roots
}

func TestConcurrentEcho(t *testing.T) {
	addr := start(t, 0, func(s *guard.Server) { s.MessagesPerMinute = 600 })
	results := make(chan error, 30)

	for n := range 30 {
		go func() {
			c, err := guard.Dial(t.Context(), addr, client)
			if err != nil {
				results <- err
				return
			}
			defer func() { _ = c.Close() }()

			for i := range 20 {
				want := fmt.Sprintf("%d:%d", n, i)

				var got string
				if err = c.Call(t.Context(), "echo", want, &got); err != nil {
					results <- err
					return
				}

				if got != want {
					results <- fmt.Errorf("%s got %s", want, got)
					return
				}
			}

			results <- nil
		}()
	}

	for range 30 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
}

func TestFailedLoginClearsIdentity(t *testing.T) {
	c := connect(t, start(t, 0))
	if err := c.Call(t.Context(), "auth.login", credentials, nil); err != nil {
		t.Fatal(err)
	}

	invalid := map[string]string{"username": "alex", "password": "wrong"}
	if err := c.Call(t.Context(), "auth.login", invalid, nil); !errors.Is(err, guard.Unauthenticated) {
		t.Fatal(err)
	}

	if err := c.Call(t.Context(), "whoami", nil, nil); !errors.Is(err, guard.Unauthenticated) {
		t.Fatal(err)
	}
}

func TestShutdownInterruptsIdleConnection(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	s := demo.Server()
	s.Identity = server

	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()

	c := connect(t, l.Addr().String())
	if err := c.Call(ctx, "ping", nil, nil); err != nil {
		t.Fatal(err)
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestMessageBudget(t *testing.T) {
	for _, n := range []int{0, 2} {
		addr := start(t, 0, func(s *guard.Server) { s.MessagesPerMinute = n })

		if n == 0 {
			n = guard.DefaultMessagesPerMinute
		}

		c := connect(t, addr)
		for range n {
			if err := c.Call(t.Context(), "ping", nil, nil); err != nil {
				t.Fatal(err)
			}
		}

		_ = c.Close()

		if err := connect(t, addr).Call(t.Context(), "ping", nil, nil); !errors.Is(err, guard.Limited) {
			t.Fatalf("after %d requests: %v", n, err)
		}
	}
}
