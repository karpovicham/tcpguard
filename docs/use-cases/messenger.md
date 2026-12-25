# A messenger built with TCPGuard

Alice sends Bob a message. The server saves it. Bob asks for his inbox the next time he opens the app.

```mermaid
sequenceDiagram
    participant A as Alice
    participant S as Messenger API with TCPGuard
    participant D as Message store
    participant B as Bob
    A->>S: message.send("bob", "Hello!")
    S->>D: Save message from Alice to Bob
    D-->>S: Saved
    S-->>A: Message ID
    B->>S: message.list()
    S->>D: Read Bob's inbox
    D-->>S: Messages
    S-->>B: Hello from Alice
```

Both clients are already signed in. TCPGuard runs inside the Messenger API. **A message ID confirms storage.** Bob still has to request his inbox because this protocol has no server push.

## Why use TCPGuard if Go already has TLS?

You can build this directly with Go’s `crypto/tls`. TLS gives you an encrypted byte stream and can verify both peers’ certificates. You still need to decide where each message ends, how to match replies to requests and which signed-in user sent each request.

TCPGuard supplies those rules, plus routing and per-certificate limits. Use it if you control the clients, can issue device certificates and want this request/reply model. If your messenger already has an HTTPS API or needs live delivery over WebSockets, you can keep that transport.

## Register two methods

Start with a [configured server](../configuration.md). Have its `Authenticate` function return a stable user ID. Register the handlers before calling `Serve`.

```go
type Inbox interface {
    Send(ctx context.Context, from, to, text string) (string, error)
    List(ctx context.Context, userID string) ([]string, error)
}

func register(s *tcpguard.Server, inbox Inbox) {
    s.Handle("message.send", func(ctx context.Context, req tcpguard.Request) (any, error) {
        var msg struct{ To, Text string }
        if err := json.Unmarshal(req.Data, &msg); err != nil || msg.To == "" || msg.Text == "" {
            return nil, tcpguard.Invalid
        }
        return inbox.Send(ctx, req.User, msg.To, msg.Text)
    }, tcpguard.RequireAuth)

    s.Handle("message.list", func(ctx context.Context, req tcpguard.Request) (any, error) {
        return inbox.List(ctx, req.User)
    }, tcpguard.RequireAuth)
}
```

The sender comes from the session (`req.User`). Alice supplies only the recipient and text. Your application implements `Inbox`, checks who may contact whom and stores messages. This example returns plain text for a small inbox.

## Send and read

Alice and Bob each use a separate [Go client](../../client.go). Each calls `auth.login` on its own connection before these calls.

```go
// Alice's client
msg := map[string]string{"to": "bob", "text": "Hello!"}
var id string
if err := alice.Call(ctx, "message.send", msg, &id); err != nil {
    return err
}
```

```go
// Bob's client
var messages []string
if err := bob.Call(ctx, "message.list", nil, &messages); err != nil {
    return err
}
```

The server can read the message text. End-to-end encryption between Alice and Bob would require a separate design.
