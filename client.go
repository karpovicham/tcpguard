package tcpguard

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"

	"github.com/karpovicham/tcpguard/internal/protocol"
	"github.com/karpovicham/tcpguard/internal/transport"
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
	c, err := transport.Dial(ctx, address, identity.CertFile, identity.KeyFile, identity.CAFile, DefaultDialTimeout)
	if err != nil {
		return nil, err
	}

	return &Client{
		conn:   c,
		reader: bufio.NewReader(c),
		busy:   make(chan struct{}, 1),
	}, nil
}

// Close ends the connection and its session.
func (c *Client) Close() error {
	return c.conn.Close()
}

// Call decodes a successful reply into out (nil discards it). A canceled in-flight
// request or transport failure closes the connection to avoid reusing a stale reply.
// A reply already received may still succeed if its context expires during decoding.
func (c *Client) Call(ctx context.Context, method string, in, out any) error {
	select {
	case c.busy <- struct{}{}:
		defer func() { <-c.busy }()
	case <-ctx.Done():
		return ctx.Err()
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	b, err := json.Marshal(in)
	if err != nil {
		return err
	}

	c.id++

	ctx, cancel := context.WithTimeout(ctx, DefaultCallTimeout)
	defer cancel()

	callbackDone := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(callbackDone)
		_ = c.conn.SetDeadline(time.Now())
	})
	defer func() {
		if !stop() {
			<-callbackDone
			_ = c.conn.SetDeadline(time.Time{})
		}
	}()

	err = protocol.Send(c.conn, protocol.Frame{
		Version: protocol.Version,
		ID:      c.id,
		Method:  method,
		Data:    b,
	})
	if errors.Is(err, protocol.ErrTooLarge) {
		return TooLarge
	}

	var f protocol.Frame
	if err == nil {
		f, err = protocol.Receive(c.reader)
	}

	if err != nil {
		_ = c.Close()

		if ctx.Err() != nil {
			return ctx.Err()
		}

		switch {
		case errors.Is(err, protocol.ErrTooLarge):
			return TooLarge
		case errors.Is(err, protocol.ErrInvalid):
			return Invalid
		}

		return err
	}

	if f.ID != c.id || f.Version != protocol.Version {
		_ = c.Close()
		return Invalid
	}

	if f.Error != "" {
		return Code(f.Error)
	}

	if out == nil {
		return nil
	}

	return json.Unmarshal(f.Data, out)
}
