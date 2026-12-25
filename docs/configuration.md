# Configuring TCPGuard

The interactive server (`make server`) listens on `127.0.0.1:9992`. To see connection events and try a different message limit, run

```sh
make server SERVER_FLAGS="-verbose -messages-per-minute 30"
```

## Certificates

For separate hosts, follow [Set up certificates for two agents and one collector](certificates.md). Both `make collector` and `make agent` accept `ADDR` and `CERT_DIR`. The default address is `127.0.0.1:9993`. Supplying `CERT_DIR` skips local certificate generation.

Set `Identity.CertFile` and `Identity.KeyFile` to the certificate chain and matching private key in PEM format. Set `Identity.CAFile` to the bundle of certificate authorities you trust for the other end. The client checks the hostname or IP address it dials.

The demo reads these files from `etc/`. Run `make certs` to create them. To replace the local CA and both identities, stop the demo processes and run `FORCE=1 make certs`. Restart both ends together.

## Server settings

Set these fields on `tcpguard.Server` before calling `Serve`. Zero selects the default. Negative values fail at startup.

| Field | Default | Interactive server flag | What it controls |
| --- | ---: | --- | --- |
| `MaxConnections` | 100 | — | Open sockets, including handshakes |
| `MaxPeers` | 5 | `-max-peers` | Distinct connected client certificates |
| `MessagesPerMinute` | 10 | `-messages-per-minute` | Requests per certificate across all connections |
| `HandshakeTimeout` | 30s | — | TLS negotiation |
| `IdleTimeout` | 2m | `-idle-timeout` | Time to read one complete message |
| `RequestTimeout` | 30s | `-request-timeout` | Handler deadline after the message arrives |
| `WriteTimeout` | 10s | `-write-timeout` | Time to send the reply |
| `SessionTTL` | 30m | — | Time from login to session expiry |

Each certificate’s one-minute window begins with its first request. Login attempts count. A signed-in user can still log out at the limit. The CLI handles `help` and `exit` locally.

The Go client allows ten seconds to connect and up to 30 seconds for an in-flight call. A shorter caller deadline wins. Set the server’s request deadline below the client’s deadline if the client needs time to receive a timeout reply.

## Logging and shutdown

Set `Server.Logger` to a `*slog.Logger` to record connection and request events. The default is silent.

Call `Server.Shutdown(ctx)` from outside a handler to stop accepting connections and let active replies finish. After shutdown, create a new server to start listening again. When the shutdown deadline expires, the server closes remaining sockets and cancels handlers. Canceling the original `Serve` context skips the wait for replies. In either case, `Serve` waits for handlers to return, so pass their context to database and network calls.
