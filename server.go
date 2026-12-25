package tcpguard

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"github.com/karpovicham/tcpguard/internal/limiter"
	"github.com/karpovicham/tcpguard/internal/protocol"
	"github.com/karpovicham/tcpguard/internal/transport"
)

const (
	methodLogin  = "auth.login"
	methodLogout = "auth.logout"
)

// Request includes the verified peer and the current connection's user, if logged in.
type Request struct {
	Peer *x509.Certificate
	User string
	Data json.RawMessage
}

// Handler processes one request and returns its response.
type Handler func(context.Context, Request) (any, error)

// Middleware wraps a handler before registration.
type Middleware func(Handler) Handler

// RequireAuth rejects anonymous and expired sessions.
func RequireAuth(next Handler) Handler {
	return func(ctx context.Context, r Request) (any, error) {
		if r.User == "" {
			return nil, Unauthenticated
		}

		return next(ctx, r)
	}
}

// Authenticator validates application credentials and returns a nonempty principal.
// Implementations must be concurrency-safe and honor context cancellation.
type Authenticator func(context.Context, *x509.Certificate, string, string) (string, error)

// Server must be configured before Serve. Zero limits select defaults.
type Server struct {
	MaxPeers          int // Distinct concurrent client certificates.
	MessagesPerMinute int // All decoded requests per certificate.
	Identity          Identity
	Authenticate      Authenticator
	MaxConnections    int
	HandshakeTimeout  time.Duration
	IdleTimeout       time.Duration
	RequestTimeout    time.Duration
	WriteTimeout      time.Duration
	SessionTTL        time.Duration
	// Deprecated: use the individual timeout fields. Timeout fills unset phases.
	Timeout time.Duration
	Logger  *slog.Logger // Optional. Payloads and callback errors are never logged.

	mu     sync.Mutex
	active *service
	closed bool
	routes map[string]Handler
}

// Handle registers a method. Middleware runs in declaration order.
// It panics on empty, reserved or duplicate names, nil handlers, nil middleware,
// middleware that returns a nil handler, or registration during Serve or after Shutdown.
func (s *Server) Handle(name string, h Handler, middleware ...Middleware) {
	switch {
	case name == "":
		panic("tcpguard: empty method name")
	case name == methodLogin || name == methodLogout:
		panic("tcpguard: reserved method: " + name)
	case h == nil:
		panic("tcpguard: nil handler for method: " + name)
	}

	for _, wrap := range middleware {
		if wrap == nil {
			panic("tcpguard: nil middleware for method: " + name)
		}
	}

	for i := len(middleware) - 1; i >= 0; i-- {
		h = middleware[i](h)
		if h == nil {
			panic("tcpguard: middleware returned nil handler for method: " + name)
		}
	}

	// Middleware is application code. Only lock while updating the route table.
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.active != nil || s.closed {
		panic("tcpguard: routes must be registered before Serve")
	}
	if s.routes[name] != nil {
		panic("tcpguard: duplicate method: " + name)
	}

	if s.routes == nil {
		s.routes = make(map[string]Handler)
	}
	s.routes[name] = h
}

// service holds state for one invocation of Serve.
type service struct {
	*Server
	cfg           settings
	limits        *limiter.Limits
	listener      net.Listener
	drain         context.Context
	stopAccepting context.CancelFunc
	force         context.CancelFunc
	done          chan struct{}
}

// Shutdown closes idle connections and waits for active replies. If ctx expires,
// it cancels handlers and closes sockets. Call from outside a handler.
// Future calls to Serve return ErrServerClosed.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	svc := s.active
	s.mu.Unlock()

	if svc == nil {
		return nil
	}

	svc.stopAccepting()

	select {
	case <-svc.done:
		return nil
	case <-ctx.Done():
		svc.force()
		return ctx.Err()
	}
}

func (s *Server) log(level slog.Level, event string, args ...any) {
	if s.Logger != nil {
		s.Logger.Log(context.Background(), level, event, args...)
	}
}

// Serve owns l. Cancel ctx for immediate shutdown or use Shutdown to drain.
// Configure the server before calling Serve and do not copy it after first use.
func (s *Server) Serve(parent context.Context, l net.Listener) error {
	defer func() { _ = l.Close() }()

	ctx, force := context.WithCancel(parent)
	defer force()

	drain, stop := context.WithCancel(ctx)
	defer stop()

	svc := &service{
		Server:        s,
		listener:      l,
		drain:         drain,
		stopAccepting: stop,
		force:         force,
		done:          make(chan struct{}),
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrServerClosed
	}
	if s.active != nil {
		s.mu.Unlock()
		return errors.New("tcpguard: already serving")
	}

	s.active = svc

	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.active = nil

		close(svc.done)
		s.mu.Unlock()
	}()

	cfg, err := s.settings()
	if err != nil {
		return err
	}

	tlsConfig, err := transport.ServerConfig(s.Identity.CertFile, s.Identity.KeyFile, s.Identity.CAFile)
	if err != nil {
		return err
	}

	svc.cfg = cfg
	svc.limits = limiter.New(cfg.peers, cfg.messages)

	context.AfterFunc(drain, func() { _ = l.Close() })

	s.log(slog.LevelInfo, "server started", "addr", l.Addr().String())
	defer s.log(slog.LevelInfo, "server stopped")

	return svc.accept(ctx, tlsConfig)
}

func (s *service) accept(ctx context.Context, cfg *tls.Config) error {
	slots := make(chan struct{}, s.cfg.connections)

	var wg sync.WaitGroup
	defer wg.Wait()

	const initialDelay = 5 * time.Millisecond
	delay := initialDelay

	for {
		raw, err := s.listener.Accept()
		if err != nil {
			if s.drain.Err() != nil {
				return nil
			}

			var transient interface{ Temporary() bool }
			if !errors.As(err, &transient) || !transient.Temporary() {
				s.force()
				return err
			}

			select {
			case <-s.drain.Done():
				return nil
			case <-time.After(delay):
				delay = min(2*delay, time.Second)
				continue
			}
		}

		delay = initialDelay

		select {
		case slots <- struct{}{}:
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-slots }()
				defer func() { _ = raw.Close() }()

				stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
				defer stop()

				reason := s.run(ctx, tls.Server(raw, cfg))
				s.log(slog.LevelInfo, "connection closed", "reason", reason)
			}()
		default:
			_ = raw.Close()

			s.log(slog.LevelWarn, "connection capacity reached")
		}
	}
}

func (s *service) run(ctx context.Context, c *tls.Conn) string {
	// Drain may interrupt a handshake or read, but never an admitted request.
	interrupt := func() { _ = c.NetConn().Close() }

	stop := context.AfterFunc(s.drain, interrupt)
	if c.SetDeadline(time.Now().Add(s.cfg.handshake)) != nil || c.HandshakeContext(ctx) != nil {
		stop()
		return "handshake failed"
	}

	if !stop() {
		return "shutdown"
	}

	if c.SetDeadline(time.Time{}) != nil {
		return "deadline failed"
	}

	peer := c.ConnectionState().PeerCertificates[0]

	key := sha256.Sum256(peer.Raw)
	if !s.limits.Acquire(key) {
		return "peer capacity reached"
	}
	defer s.limits.Release(key)

	s.log(slog.LevelInfo, "peer admitted")

	reader := bufio.NewReader(c)

	var current session

	for s.drain.Err() == nil {
		if c.SetReadDeadline(time.Now().Add(s.cfg.idle)) != nil {
			return "deadline failed"
		}

		stop := context.AfterFunc(s.drain, interrupt)
		f, err := protocol.Receive(reader)

		if !stop() || s.drain.Err() != nil {
			return "shutdown"
		}

		if errors.Is(err, io.EOF) {
			return "peer disconnected"
		}

		if errors.Is(err, os.ErrDeadlineExceeded) {
			return "read timeout"
		}

		if err != nil {
			return "read or protocol error"
		}

		started := time.Now()

		resp := s.respond(ctx, peer, key, &current, f)
		if c.SetWriteDeadline(time.Now().Add(s.cfg.write)) != nil {
			return "deadline failed"
		}

		err = protocol.Send(c, resp)
		if errors.Is(err, protocol.ErrTooLarge) {
			resp = protocol.Frame{ID: f.ID, Version: protocol.Version, Error: string(TooLarge)}
			err = protocol.Send(c, resp)
		}

		if err != nil {
			return "write failed"
		}

		// Do not log caller-controlled method names, errors or payloads.
		s.log(slog.LevelInfo, "request completed", "id", f.ID, "success", resp.Error == "", "duration", time.Since(started))
	}

	return "shutdown"
}

func (s *service) respond(parent context.Context, peer *x509.Certificate, key [32]byte, current *session, f protocol.Frame) (resp protocol.Frame) {
	resp = protocol.Frame{ID: f.ID, Version: protocol.Version}

	activeLogout := f.Method == methodLogout && current.user != "" && time.Now().Before(current.expires)
	if !s.limits.Allow(key) && !activeLogout {
		s.log(slog.LevelWarn, "rate limit exceeded", "id", f.ID)

		resp.Error = string(Limited)

		return resp
	}

	ctx, cancel := context.WithTimeout(parent, s.cfg.request)
	defer cancel()
	defer func() {
		if recover() != nil {
			*current = session{}
			resp.Data = nil
			resp.Error = string(Internal)

			s.log(slog.LevelError, "callback panic", "id", f.ID)
		}
	}()

	out, err := s.dispatch(ctx, peer, current, f)
	if err == nil {
		resp.Data, err = json.Marshal(out)
	}

	if ctx.Err() != nil {
		if f.Method == methodLogin {
			*current = session{}
		}

		resp.Data = nil
		resp.Error = string(TimedOut)

		s.log(slog.LevelWarn, "request timeout", "id", f.ID)
	} else if err != nil {
		resp.Error = string(Internal)
		// Only explicit codes are public. Wrapped causes stay private.
		if code, ok := err.(Code); ok && code != "" { //nolint:errorlint
			resp.Error = string(code)
		} else {
			s.log(slog.LevelError, "handler failed", "id", f.ID)
		}
	}

	return resp
}

type session struct {
	user    string
	expires time.Time
}

func (s *service) dispatch(ctx context.Context, peer *x509.Certificate, current *session, f protocol.Frame) (any, error) {
	if f.Version != protocol.Version || f.ID == 0 || f.Method == "" || f.Error != "" {
		return nil, Invalid
	}

	if !time.Now().Before(current.expires) {
		*current = session{}
	}

	switch f.Method {
	case methodLogin:
		if s.Authenticate == nil {
			return nil, Unknown
		}

		*current = session{}

		var credentials struct {
			Username string
			Password string
		}

		if err := json.Unmarshal(f.Data, &credentials); err != nil {
			return nil, Invalid
		}

		if credentials.Username == "" || credentials.Password == "" {
			return nil, Invalid
		}

		user, err := s.Authenticate(ctx, peer, credentials.Username, credentials.Password)
		if err != nil || user == "" {
			return nil, Unauthenticated
		}

		*current = session{user, time.Now().Add(s.cfg.ttl)}

		return map[string]any{"user": user, "expires_at": current.expires.UTC()}, nil

	case methodLogout:
		if current.user == "" {
			return nil, Unauthenticated
		}

		*current = session{}

		return true, nil
	}

	h := s.routes[f.Method]
	if h == nil {
		return nil, Unknown
	}

	return h(ctx, Request{
		Peer: peer,
		User: current.user,
		Data: f.Data,
	})
}
