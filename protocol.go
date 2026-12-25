// Package tcpguard provides request/response routing over mutually authenticated TLS.
package tcpguard

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"os"
)

// Identity contains paths to a PEM leaf chain, private key and trusted peer CA bundle.
type Identity struct{ CertFile, KeyFile, CAFile string }

func (i Identity) config(server bool) (*tls.Config, error) {
	pair, e := tls.LoadX509KeyPair(i.CertFile, i.KeyFile)
	if e != nil {
		return nil, e
	}
	pem, e := os.ReadFile(i.CAFile)
	if e != nil {
		return nil, e
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("invalid CA bundle")
	}
	c := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}
	if server {
		c.ClientCAs = roots
		c.ClientAuth = tls.RequireAndVerifyClientCert
	} else {
		c.RootCAs = roots
	}
	return c, nil
}

// Code is a wire error. Only return public, stable codes from handlers.
type Code string

func (c Code) Error() string { return string(c) }

const (
	Invalid      Code = "INVALID_REQUEST"
	Unknown      Code = "UNKNOWN_METHOD"
	Unauthorized Code = "UNAUTHENTICATED"
	Limited      Code = "RATE_LIMITED"
	Internal     Code = "INTERNAL"
	TooLarge     Code = "FRAME_TOO_LARGE"
	MaxFrame          = 1 << 20
)

type frame struct {
	Version int             `json:"version"`
	ID      uint64          `json:"id"`
	Method  string          `json:"method,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Error   Code            `json:"error,omitempty"`
}

func send(c net.Conn, f frame) error {
	b, e := json.Marshal(f)
	if e != nil {
		return e
	}
	if len(b) >= MaxFrame {
		return TooLarge
	}
	_, e = c.Write(append(b, '\n'))
	return e
}

// Read incrementally so idle clients don't each reserve a full frame.
func receive(r *bufio.Reader) (frame, error) {
	var b []byte
	for {
		part, e := r.ReadSlice('\n')
		if len(b)+len(part) > MaxFrame {
			return frame{}, TooLarge
		}
		b = append(b, part...)
		if errors.Is(e, bufio.ErrBufferFull) {
			continue
		}
		if e != nil {
			return frame{}, e
		}
		var f frame
		if json.Unmarshal(b, &f) != nil {
			return frame{}, Invalid
		}
		return f, nil
	}
}
