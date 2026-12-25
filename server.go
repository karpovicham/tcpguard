package tcpguard

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"
)

// Request includes the verified peer and the current connection's user, if logged in.
type Request struct {
	Peer *x509.Certificate
	User string
	Data json.RawMessage
}
type Handler func(context.Context, Request) (any, error)
type Middleware func(Handler) Handler

// RequireAuth rejects anonymous and expired sessions.
func RequireAuth(next Handler) Handler {
	return func(ctx context.Context, r Request) (any, error) {
		if r.User == "" {
			return nil, Unauthorized
		}
		return next(ctx, r)
	}
}

// Authenticator validates application credentials and returns a nonempty principal.
// Implementations must be concurrency-safe and honor context cancellation.
type Authenticator func(context.Context, *x509.Certificate, string, string) (string, error)

// Server must be configured before Serve. Zero limits select defaults.
type Server struct {
	Identity            Identity
	Authenticate        Authenticator
	MaxConnections      int
	Timeout, SessionTTL time.Duration
	routes              map[string]Handler
}

// Handle registers a method. Middleware runs in declaration order.
func (s *Server) Handle(name string, h Handler, m ...Middleware) {
	if name == "" || name == "auth.login" || name == "auth.logout" || s.routes[name] != nil || h == nil {
		panic("invalid or duplicate method: " + name)
	}
	if s.routes == nil {
		s.routes = make(map[string]Handler)
	}
	for i := len(m) - 1; i >= 0; i-- {
		h = m[i](h)
	}
	s.routes[name] = h
}

// Serve owns l. Cancellation closes connections and waits for handlers to return.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	defer l.Close()
	cfg, e := s.Identity.config(true)
	if e != nil {
		return e
	}
	n := s.MaxConnections
	if n <= 0 {
		n = 100
	}
	slots := make(chan struct{}, n)
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	context.AfterFunc(ctx, func() { l.Close() })
	guard := newLimiter()
	for {
		raw, e := l.Accept()
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		select {
		case slots <- struct{}{}:
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-slots }()
				defer raw.Close()
				stop := context.AfterFunc(ctx, func() { raw.Close() })
				defer stop()
				s.run(ctx, tls.Server(raw, cfg), guard)
			}()
		default:
			raw.Close()
		}
	}
}

func (s *Server) run(ctx context.Context, c *tls.Conn, g *limiter) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if c.SetDeadline(time.Now().Add(timeout)) != nil || c.HandshakeContext(ctx) != nil {
		return
	}
	peer := c.ConnectionState().PeerCertificates[0]
	reader := bufio.NewReader(c)
	var session session
	for {
		deadline := time.Now().Add(timeout)
		if c.SetDeadline(deadline) != nil {
			return
		}
		f, e := receive(reader)
		if e != nil {
			return
		}
		call, cancel := context.WithDeadline(ctx, deadline)
		out, e := s.dispatch(call, peer, &session, g, f)
		cancel()
		resp := frame{ID: f.ID, Version: 1}
		if e == nil {
			resp.Data, e = json.Marshal(out)
		}
		if e != nil {
			resp.Error = Internal
			if code, ok := e.(Code); ok && code != "" {
				resp.Error = code
			}
		}
		if e = send(c, resp); errors.Is(e, TooLarge) {
			e = send(c, frame{ID: f.ID, Version: 1, Error: TooLarge})
		}
		if e != nil {
			return
		}
	}
}

type session struct {
	user    string
	expires time.Time
}

func (s *Server) dispatch(ctx context.Context, peer *x509.Certificate, a *session, g *limiter, f frame) (any, error) {
	if f.Version != 1 || f.ID == 0 || f.Method == "" || f.Error != "" {
		return nil, Invalid
	}
	if !time.Now().Before(a.expires) {
		*a = session{}
	}
	switch f.Method {
	case "auth.login":
		if s.Authenticate == nil {
			return nil, Unknown
		}
		*a = session{}
		var p struct{ Username, Password string }
		if json.Unmarshal(f.Data, &p) != nil || p.Username == "" || p.Password == "" {
			return nil, Invalid
		}
		if !g.allow(peer) {
			return nil, Limited
		}
		user, e := s.Authenticate(ctx, peer, p.Username, p.Password)
		if e != nil || user == "" {
			return nil, Unauthorized
		}
		ttl := s.SessionTTL
		if ttl <= 0 {
			ttl = 30 * time.Minute
		}
		*a = session{user, time.Now().Add(ttl)}
		return map[string]any{"user": user, "expires_at": a.expires.UTC()}, nil
	case "auth.logout":
		if a.user == "" {
			return nil, Unauthorized
		}
		*a = session{}
		return true, nil
	}
	h := s.routes[f.Method]
	if h == nil {
		return nil, Unknown
	}
	return h(ctx, Request{peer, a.user, f.Data})
}
