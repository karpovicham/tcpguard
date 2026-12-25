# TCPGuard

TCPGuard is a Go library and working example of a secure request–reply protocol over TCP. It’s designed for systems where you control both ends of a persistent connection, such as monitoring agents reporting to a central collector.

Register a command with `Server.Handle` and call it with `Client.Call`. You write the code that processes the report. TCPGuard handles the connection and delivers the reply using only the Go standard library.

## What TCPGuard handles for you

- **Peer identity.** [Mutual TLS 1.3](docs/certificates.md#what-is-mutual-tls-13) encrypts the connection and lets each side verify the other’s certificate.
- **Message boundaries.** TCPGuard reads [complete JSON messages](docs/protocol.md) even when a TCP read contains half a message or several at once. Request IDs match replies to calls.
- **Concurrent clients.** Each connection processes requests in order while other clients can make progress independently.
- **Resource limits.** Cap open connections, distinct peers and messages per certificate. Set separate deadlines for handshakes, reads, handlers and writes.
- **Optional user login.** Choose which commands require a session. Your application checks credentials and decides what each user may do.
- **Graceful shutdown.** Stop accepting new connections and let active requests finish before closing their sockets.

## Example: monitoring agents

A [monitoring agent](docs/use-cases/monitoring-agent.md) reports its Go heap usage to a collector every 30 seconds. The collector identifies the agent by its certificate, logs the sample and replies with `"ok"`. The agent keeps the connection open for the next report.

```mermaid
flowchart LR
    A["Server 1<br/>Monitoring agent"]
    B["Server 2<br/>Monitoring agent"]

    subgraph Collector["Central collector"]
        T["TCPGuard<br/>TCP port 9993"]
        H["metrics.report<br/>Log memory usage"]
        T <--> H
    end

    A <-->|mTLS| T
    B <-->|mTLS| T
```

In this two-agent setup, each agent has its own certificate. The local demo uses one shared test identity.

## Run the monitoring example

From the repository root, with Go 1.26 or newer, Make and OpenSSL installed, start the collector.

```sh
make collector
```

Once the collector is listening, open a second terminal in the repository root and run

```sh
make agent
```

Both commands use the same local test CA and create certificates if needed. You’ll see the agent’s Go heap usage in bytes and an `ok` reply. Stop both processes with Ctrl+C.

### Running on separate machines

Run `make monitoring-certs COLLECTOR=10.0.0.100` on one trusted machine, replacing the IP with your collector’s private address. This creates a separate certificate folder for the collector and each of two agents.

Follow the [three-step setup](docs/certificates.md) to copy the folders and run `make collector` and `make agent` with `ADDR` and `CERT_DIR`.

## Run the automatic demo or interactive client

To check user login and logout automatically, run

```sh
make demo
```

This creates local certificates in `etc/`, starts a temporary server, checks login and logout with a real client, then stops the server. You don’t need a database or Docker.

To try the commands yourself, run `make server` in one terminal and `make client` in another. Both use `127.0.0.1:9992`.

```text
> whoami
UNAUTHENTICATED
> login
{"expires_at":"…","user":"alex"}
> whoami
"alex"
> logout
true
> whoami
UNAUTHENTICATED
```

Both sides have already checked each other’s certificates when you see the prompt. The `login` command starts a user session on that connection. The demo supplies public test credentials automatically. Use them only for local testing.

Type `help` for more commands, `exit` to leave the client and Ctrl+C to stop the server.

## Protect a command with a login

The [demo server](internal/demo/echo.go) registers `whoami` like this.

```go
s.Handle("whoami", func(_ context.Context, req tcpguard.Request) (any, error) {
    return req.User, nil
}, tcpguard.RequireAuth)
```

`RequireAuth` checks for a signed-in user before the handler runs. A Go client can call that method on the same connection it used to log in.

```go
var user string
if err := client.Call(ctx, "whoami", nil, &user); err != nil {
    return err
}
```

Import `github.com/karpovicham/tcpguard` in your Go service. Supply the certificate paths, register your handlers and call `Serve` with a TCP listener. Set `Server.Authenticate` if you need user login. See the [complete Go example](example_test.go) and [server entry point](cmd/server/main.go).

Each connection handles one request at a time. If you need server-initiated notifications or multiple simultaneous calls on one socket, the current protocol won’t cover that use case.

## Development

Run `make lint test demo` before submitting a change. The first lint run downloads the [pinned Go tools](tools/go.mod). Race tests require a C compiler and a supported platform. For a behavior change, include a test and update the [protocol guide](docs/protocol.md) if the wire format changes.

Use `make build` for the demo binaries, `make fuzz` to test the frame reader and `make bench` to measure performance. Run `make help` for the full list.

## Documentation

- [How a request works](docs/architecture.md) — follow a report from agent to handler and back.
- [Configuration](docs/configuration.md) — certificates, limits, timeouts and logging.
- [Wire protocol](docs/protocol.md) — write a client in another language.
- [Security](SECURITY.md) — what your application needs to enforce.
- [Benchmarks](docs/benchmarks.md) — local measurements and how to repeat them.

[MIT license](LICENSE)
