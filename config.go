// Package tcpguard provides request/response routing over mutually authenticated TLS.
package tcpguard

import (
	"cmp"
	"errors"
	"time"

	"github.com/karpovicham/tcpguard/internal/protocol"
)

// Identity contains paths to a PEM leaf chain, private key and trusted peer CA bundle.
type Identity struct {
	CertFile string
	KeyFile  string
	CAFile   string
}

const (
	DefaultMaxPeers          = 5
	DefaultMessagesPerMinute = 10
	DefaultMaxConnections    = 100
	DefaultHandshakeTimeout  = 30 * time.Second
	DefaultIdleTimeout       = 2 * time.Minute
	DefaultRequestTimeout    = 30 * time.Second
	DefaultWriteTimeout      = 10 * time.Second
	DefaultSessionTTL        = 30 * time.Minute
	DefaultDialTimeout       = 10 * time.Second
	DefaultCallTimeout       = 30 * time.Second
	MaxFrame                 = protocol.MaxFrame
)

type settings struct {
	peers, messages, connections         int
	handshake, idle, request, write, ttl time.Duration
}

func (s *Server) settings() (settings, error) {
	if s.MaxPeers < 0 || s.MessagesPerMinute < 0 || s.MaxConnections < 0 {
		return settings{}, errors.New("tcpguard: limits cannot be negative")
	}

	if s.Timeout < 0 || s.HandshakeTimeout < 0 || s.RequestTimeout < 0 || s.IdleTimeout < 0 || s.WriteTimeout < 0 || s.SessionTTL < 0 {
		return settings{}, errors.New("tcpguard: timeouts and session TTL cannot be negative")
	}

	return settings{
		peers:       cmp.Or(s.MaxPeers, DefaultMaxPeers),
		messages:    cmp.Or(s.MessagesPerMinute, DefaultMessagesPerMinute),
		connections: cmp.Or(s.MaxConnections, DefaultMaxConnections),
		handshake:   cmp.Or(s.HandshakeTimeout, s.Timeout, DefaultHandshakeTimeout),
		idle:        cmp.Or(s.IdleTimeout, s.Timeout, DefaultIdleTimeout),
		request:     cmp.Or(s.RequestTimeout, s.Timeout, DefaultRequestTimeout),
		write:       cmp.Or(s.WriteTimeout, s.Timeout, DefaultWriteTimeout),
		ttl:         cmp.Or(s.SessionTTL, DefaultSessionTTL),
	}, nil
}
