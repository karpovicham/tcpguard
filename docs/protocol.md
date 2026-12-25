# TCPGuard wire protocol v1

You can write a client in any language that supports TCP, TLS 1.3 and JSON. Connect with a trusted client certificate and verify the server’s name and certificate chain. See [certificate setup](configuration.md#certificates).

Send one UTF-8 JSON object followed by a newline (LF). Wait for the reply before sending another request. Each message can be at most 1 MiB including the newline.

## Ask who is signed in

The demo CLI turns `login` into an `auth.login` request. Here’s what the client sends using the public demo account.

```json
{"version":1,"id":1,"method":"auth.login","data":{"username":"alex","password":"password"}}
```

The server returns the user and an expiry time in UTC. The timestamp here is an example.

```json
{"version":1,"id":1,"data":{"expires_at":"2026-01-01T10:30:00Z","user":"alex"}}
```

Send `whoami` on the same connection. No session token is needed.

```json
{"version":1,"id":2,"method":"whoami"}
```

The reply carries the same ID.

```json
{"version":1,"id":2,"data":"alex"}
```

On a fresh connection, the same request gets this reply.

```json
{"version":1,"id":2,"error":"UNAUTHENTICATED"}
```

## Writing a client

- Set `version` to 1. Give each request a fresh nonzero unsigned 64-bit `id`. IDs match replies to requests. The server does not deduplicate calls.
- Set `method` to a nonempty string. Include `data` when the method needs input.
- TCPGuard reserves `auth.login` and `auth.logout`. Login requires a configured verifier. Logout takes no arguments and returns `true` for an active session.
- The [collector](../examples/monitoring/collector/main.go) defines `metrics.report`. The [interactive demo](../internal/demo/echo.go) defines `ping`, `echo` and `whoami`. Other applications choose their own methods.

## Errors

| Code | Meaning |
| --- | --- |
| `INVALID_REQUEST` | Check the version, ID, method or login fields. |
| `UNKNOWN_METHOD` | The method is unavailable or login is disabled. |
| `UNAUTHENTICATED` | Credentials failed or the method needs an active session. |
| `RATE_LIMITED` | The certificate reached its message limit. An active user can still log out. |
| `REQUEST_TIMEOUT` | The handler exceeded its deadline. The operation may have taken effect. |
| `FRAME_TOO_LARGE` | The reply was too large, or the Go client rejected an oversized outgoing request. |
| `INTERNAL` | The server could not complete the request or encode its reply. |

Applications can define additional public error codes. Malformed JSON, invalid field types, oversized incoming frames and network deadlines can close the socket without a reply. Reconnect and sign in again if the method requires a user. Check whether an operation completed before retrying it.
