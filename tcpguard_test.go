package tcpguard_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	guard "gitlab.com/karpovicham/tcpguard"
	"gitlab.com/karpovicham/tcpguard/examples/echo"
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
	if b, e := exec.Command("sh", path).CombinedOutput(); e != nil {
		panic(string(b) + e.Error())
	}
	id := func(name string) guard.Identity {
		d := filepath.Join(root, "etc") + "/"
		return guard.Identity{CertFile: d + name + ".pem", KeyFile: d + name + ".key", CAFile: d + "ca.pem"}
	}
	return id("server"), id("client")
}

func TestMain(m *testing.M) {
	root, e := os.MkdirTemp("", "guard-test")
	if e != nil {
		panic(e)
	}
	server, client = fixtures(root)
	_, foreign = fixtures(filepath.Join(root, "foreign"))
	foreign.CAFile = client.CAFile
	code := m.Run()
	os.RemoveAll(root)
	os.Exit(code)
}

func start(t *testing.T, ttl time.Duration) string {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	s := echo.Server()
	s.Identity = server
	s.SessionTTL = ttl
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()
	t.Cleanup(func() {
		cancel()
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(3 * time.Second):
			t.Error("shutdown timeout")
		}
	})
	return l.Addr().String()
}
func connect(t *testing.T, addr string) *guard.Client {
	c, e := guard.Dial(t.Context(), addr, client)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

var credentials = map[string]string{"username": "alex", "password": "password"}

func TestSessions(t *testing.T) {
	addr := start(t, 0)
	c := connect(t, addr)
	ctx := t.Context()
	check := func(c *guard.Client, m string, data any, want error) {
		t.Helper()
		if e := c.Call(ctx, m, data, nil); e != want {
			t.Fatalf("%s: got %v want %v", m, e, want)
		}
	}
	check(c, "whoami", nil, guard.Unauthorized)
	check(c, "missing", nil, guard.Unknown)
	check(c, "auth.login", credentials, nil)
	check(c, "whoami", nil, nil)
	check(connect(t, addr), "whoami", nil, guard.Unauthorized)
	check(c, "auth.logout", nil, nil)
	check(c, "whoami", nil, guard.Unauthorized)
}
func TestExpiry(t *testing.T) {
	c := connect(t, start(t, time.Nanosecond))
	if e := c.Call(t.Context(), "auth.login", credentials, nil); e != nil {
		t.Fatal(e)
	}
	if e := c.Call(t.Context(), "whoami", nil, nil); e != guard.Unauthorized {
		t.Fatal(e)
	}
}
func TestLimitAcrossConnections(t *testing.T) {
	addr := start(t, 0)
	for i := 0; i < 6; i++ {
		want := guard.Unauthorized
		if i == 5 {
			want = guard.Limited
		}
		if e := connect(t, addr).Call(t.Context(), "auth.login", map[string]string{"username": "alex", "password": "bad"}, nil); e != want {
			t.Fatalf("attempt %d: %v", i, e)
		}
	}
}
func TestRejectForeignCertificate(t *testing.T) {
	addr := start(t, 0)
	// Force the foreign leaf onto the wire even though its issuer isn't requested.
	pair, e := tls.LoadX509KeyPair(foreign.CertFile, foreign.KeyFile)
	if e != nil {
		t.Fatal(e)
	}
	roots := clientRoots(t)
	c, e := tls.Dial("tcp", addr, &tls.Config{RootCAs: roots, GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &pair, nil }})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	fmt.Fprintln(c, `{"version":1,"id":1,"method":"ping"}`)
	var b [1]byte
	if _, e = c.Read(b[:]); e == nil || !strings.Contains(e.Error(), "unknown certificate authority") {
		t.Fatalf("expected TLS unknown CA alert, got %v", e)
	}
}
func clientRoots(t *testing.T) *x509.CertPool {
	b, e := os.ReadFile(client.CAFile)
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(b) {
		t.Fatal("bad CA")
	}
	return roots
}
func TestConcurrentEcho(t *testing.T) {
	addr := start(t, 0)
	results := make(chan error, 30)
	for n := range 30 {
		go func() {
			c, e := guard.Dial(t.Context(), addr, client)
			if e != nil {
				results <- e
				return
			}
			defer c.Close()
			for i := range 20 {
				want := fmt.Sprintf("%d:%d", n, i)
				var got string
				if e = c.Call(t.Context(), "echo", want, &got); e != nil || got != want {
					results <- fmt.Errorf("%s got %s: %v", want, got, e)
					return
				}
			}
			results <- nil
		}()
	}
	for range 30 {
		if e := <-results; e != nil {
			t.Error(e)
		}
	}
}

func TestFailedLoginClearsIdentity(t *testing.T) {
	c := connect(t, start(t, 0))
	if e := c.Call(t.Context(), "auth.login", credentials, nil); e != nil {
		t.Fatal(e)
	}
	if e := c.Call(t.Context(), "auth.login", map[string]string{"username": "alex", "password": "wrong"}, nil); e != guard.Unauthorized {
		t.Fatal(e)
	}
	if e := c.Call(t.Context(), "whoami", nil, nil); e != guard.Unauthorized {
		t.Fatal(e)
	}
}

func TestShutdownInterruptsIdleConnection(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := echo.Server()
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
