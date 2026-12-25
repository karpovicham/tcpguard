# How TCPGuard works

TCPGuard runs inside your Go application. The client sends a command and waits for a reply on the same connection.

## One report, start to finish

```mermaid
sequenceDiagram
    participant A as Agent
    participant T as TCPGuard
    participant H as Your handler
    A->>T: Connect
    Note over A,T: Both sides verify certificates
    loop Every 30 seconds
        A->>T: metrics.report
        T->>T: Check the message limit
        T->>H: Pass the certificate and sample
        H-->>T: Log the sample and return ok
        T-->>A: ok
    end
```

The [agent](../examples/monitoring/agent/main.go) sends its first sample immediately. The [collector](../examples/monitoring/collector/main.go) registers the handler with `s.Handle("metrics.report", report)`. The handler is a Go function in the collector, so there’s only one network connection in this example.

## What does the server keep track of?

- **Connection** — one open TCP socket. Requests on that socket run in order. Separate sockets can run handlers concurrently.
- **Peer** — one verified client certificate. Connections using the same certificate share a message limit.
- **Session** — an optional user login on one connection. The monitoring agent only needs its certificate.

Try opening two [interactive clients](../README.md#try-the-interactive-demo) and signing in on just one. They share the demo certificate, but only the signed-in client can call `whoami`. Reconnecting ends the session without resetting the peer’s message count.

[Wire protocol](protocol.md) · [Limits and timeouts](configuration.md#server-settings)
