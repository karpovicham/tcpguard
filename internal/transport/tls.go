// Package transport configures mutual TLS for TCPGuard connections.
package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"time"
)

func Dial(ctx context.Context, address, cert, key, ca string, timeout time.Duration) (net.Conn, error) {
	cfg, err := config(cert, key, ca, false)
	if err != nil {
		return nil, err
	}

	d := tls.Dialer{
		Config:    cfg,
		NetDialer: &net.Dialer{Timeout: timeout},
	}

	return d.DialContext(ctx, "tcp", address)
}

func ServerConfig(cert, key, ca string) (*tls.Config, error) {
	return config(cert, key, ca, true)
}

func config(cert, key, ca string, server bool) (*tls.Config, error) {
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return nil, err
	}

	pem, err := os.ReadFile(ca)
	if err != nil {
		return nil, err
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("invalid CA bundle")
	}

	cfg := &tls.Config{
		Certificates: []tls.Certificate{pair},
		MinVersion:   tls.VersionTLS13,
	}
	if server {
		cfg.ClientCAs = roots
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	} else {
		cfg.RootCAs = roots
	}

	return cfg, nil
}
