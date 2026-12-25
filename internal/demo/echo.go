// Package demo configures the example server with public test credentials.
package demo

import (
	"context"
	"crypto/x509"

	"github.com/karpovicham/tcpguard"
)

func Identity(name string) tcpguard.Identity {
	return tcpguard.Identity{
		CertFile: "etc/" + name + ".pem",
		KeyFile:  "etc/" + name + ".key",
		CAFile:   "etc/ca.pem",
	}
}

func Server() *tcpguard.Server {
	s := &tcpguard.Server{Identity: Identity("server")}
	// Demo only. Replace with your application's credential verifier.
	s.Authenticate = func(_ context.Context, _ *x509.Certificate, user, password string) (string, error) {
		if user == "alex" && password == "password" {
			return user, nil
		}

		return "", tcpguard.Unauthenticated
	}

	s.Handle("ping", func(context.Context, tcpguard.Request) (any, error) {
		return "pong", nil
	})

	s.Handle("echo", func(_ context.Context, r tcpguard.Request) (any, error) {
		return r.Data, nil
	})

	s.Handle("whoami", func(_ context.Context, r tcpguard.Request) (any, error) {
		return r.User, nil
	}, tcpguard.RequireAuth)

	return s
}
