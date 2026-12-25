package tcpguard

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/karpovicham/tcpguard/internal/protocol"
)

type deadlineSignalConn struct {
	net.Conn
	deadlineSet chan struct{}
	once        sync.Once
}

func (c *deadlineSignalConn) SetDeadline(deadline time.Time) error {
	err := c.Conn.SetDeadline(deadline)
	if !deadline.IsZero() {
		c.once.Do(func() { close(c.deadlineSet) })
	}
	return err
}

type blockedDecode struct {
	started chan struct{}
	release chan struct{}
}

func (d *blockedDecode) UnmarshalJSON([]byte) error {
	close(d.started)
	<-d.release
	return nil
}

func TestCallContextExpiryAfterReplyKeepsConnectionUsable(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	conn := &deadlineSignalConn{Conn: clientConn, deadlineSet: make(chan struct{})}
	client := &Client{conn: conn, reader: bufio.NewReader(conn), busy: make(chan struct{}, 1)}
	defer func() { _ = client.Close() }()
	defer func() { _ = serverConn.Close() }()

	serverDone := make(chan error, 1)
	go func() {
		reader := bufio.NewReader(serverConn)
		for range 2 {
			request, err := protocol.Receive(reader)
			if err != nil {
				serverDone <- err
				return
			}
			if err := protocol.Send(serverConn, protocol.Frame{
				Version: protocol.Version,
				ID:      request.ID,
				Data:    json.RawMessage(`"ok"`),
			}); err != nil {
				serverDone <- err
				return
			}
		}
		serverDone <- nil
	}()

	ctx, cancel := context.WithCancel(t.Context())
	decoded := &blockedDecode{started: make(chan struct{}), release: make(chan struct{})}
	callDone := make(chan error, 1)
	go func() { callDone <- client.Call(ctx, "first", nil, decoded) }()

	select {
	case <-decoded.started:
	case <-time.After(time.Second):
		t.Fatal("reply was not decoded")
	}
	cancel()
	select {
	case <-conn.deadlineSet:
	case <-time.After(time.Second):
		t.Fatal("context cancellation did not interrupt the connection")
	}
	close(decoded.release)
	if err := <-callDone; err != nil {
		t.Fatalf("reply received before context expiry: %v", err)
	}

	if err := client.Call(t.Context(), "second", nil, nil); err != nil {
		t.Fatalf("connection was not reusable after reply: %v", err)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}
