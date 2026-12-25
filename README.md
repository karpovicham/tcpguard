# TCPGuard

A Go library for persistent TCP services. Register a JSON method, decide whether it needs a logged-in user, and serve it over mutually authenticated TLS 1.3.

[Run the demo](#run-the-demo) · [Build a service](#build-a-service) · [Wire protocol](docs/protocol.md) · [Security model](SECURITY.md)

TCPGuard is designed for applications that control both ends of a connection and can issue client certificates. The library runs inside your Go process. It uses only the standard library and needs no database, proxy or container runtime.

**Status** · Pre-release reference implementation. The API may change. The example uses public credentials and has not been audited for production use.

## Run the demo

Install Go 1.25 or newer, Make and OpenSSL. Run from the repository root.

```sh
make demo
```

This generates development identities under `etc/`, starts a temporary server on a random loopback port and runs a real client. An unexpected response fails the command. The server stops automatically.

```text
✓ ping pong
✓ whoami rejected
✓ auth.login map[expires_at:… user:alex]
✓ whoami alex
✓ auth.logout true
✓ whoami rejected
```

For an interactive session, run `make server` and then `make client` in another terminal. Both use `127.0.0.1:9992`. Type these commands within the 30-second per-request deadline.

```text
> ping
"pong"
> echo hello
"hello"
> login
{"expires_at":"…","user":"alex"}
> whoami
"alex"
> logout
true
> exit
```

The client supplies the public demo credentials automatically. Stop the server with Ctrl+C. To replace the local CA and both identities, stop both processes and run `FORCE=1 make certs`.

## Build a service

```mermaid
flowchart LR
    Client["Go or other TCP client"] <-->|"mTLS · JSON lines"| Server
    subgraph Process["Your Go process"]
      Server["TCPGuard"] --> Router["Method router"]
      Router --> Public["Public handler"]
      Router --> Auth["RequireAuth"] --> Protected["Protected handler"]
      Server --> Verifier["Your credential verifier"]
    end
```

Import `gitlab.com/karpovicham/tcpguard`. The [echo example](examples/echo/echo.go) configures the verifier and handlers. The [server command](cmd/server/main.go) owns startup and signal handling.

```go
s := &tcpguard.Server{Identity: identity, Authenticate: verifyUser}
s.Handle("whoami", func(ctx context.Context, req tcpguard.Request) (any, error) {
    return req.User, nil
}, tcpguard.RequireAuth)
return s.Serve(ctx, listener)
```

Here `identity` contains the server certificate, private key and client CA paths. Supply a plain TCP listener and a concurrency-safe `verifyUser` callback. Use `req.Peer` to enforce any relationship between a device and a user. Register routes before serving. Cancel the parent context to stop accepting clients and close active sockets. Handlers must observe cancellation.

A [Go client](cmd/client/main.go) can reuse one connection for multiple calls.

```go
c, err := tcpguard.Dial(ctx, "127.0.0.1:9992", clientIdentity)
if err != nil { return err }
defer c.Close()
if err := c.Call(ctx, "auth.login", credentials, nil); err != nil { return err }
var user string
return c.Call(ctx, "whoami", nil, &user)
```

Each connection processes one request at a time. Use separate connections for parallel work. There is no server push, message persistence or automatic retry. A timeout does not establish whether an application operation completed.

## Verify locally

| Command | What it checks |
| --- | --- |
| `make check` | Formatting and Go vet |
| `make test` | Race detector, integration tests and coverage |
| `make e2e` | Verbose suite including 600 echo calls across 30 TLS clients |
| `make build` | Builds demo binaries in `bin/` |

The race detector requires a supported platform and a C compiler. Tests generate two isolated CAs in a temporary directory. They leave the demo credentials untouched. The concurrency check validates replies, not throughput.
