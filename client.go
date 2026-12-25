package tcpguard

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"time"
)

// Client serializes calls on one persistent TLS connection. Use Dial to create it.
type Client struct {
	conn   net.Conn
	reader *bufio.Reader
	busy   chan struct{}
	id     uint64
}

// Dial verifies the server against the host in address.
func Dial(ctx context.Context, address string, identity Identity) (*Client, error) {
	cfg, e := identity.config(false)
	if e != nil {
		return nil, e
	}
	d := tls.Dialer{Config: cfg, NetDialer: &net.Dialer{Timeout: 10 * time.Second}}
	c, e := d.DialContext(ctx, "tcp", address)
	if e != nil {
		return nil, e
	}
	return &Client{conn: c, reader: bufio.NewReader(c), busy: make(chan struct{}, 1)}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// Call decodes a successful reply into out (nil discards it). A canceled in-flight
// request or transport failure closes the connection to avoid reusing a stale reply.
func (c *Client) Call(ctx context.Context, method string, in, out any) error {
	select {
	case c.busy <- struct{}{}:
		defer func() { <-c.busy }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	b, e := json.Marshal(in)
	if e != nil {
		return e
	}
	c.id++
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	e = send(c.conn, frame{Version: 1, ID: c.id, Method: method, Data: b})
	if e == TooLarge {
		return e
	}
	var f frame
	if e == nil {
		f, e = receive(c.reader)
	}
	if e != nil {
		c.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return e
	}
	if f.ID != c.id || f.Version != 1 {
		c.Close()
		return Invalid
	}
	if f.Error != "" {
		return f.Error
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(f.Data, out)
}
