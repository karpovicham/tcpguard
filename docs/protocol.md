# TCPGuard wire protocol v1

Connect over TLS 1.3 with a client certificate signed by a trusted CA. Verify the server chain and hostname. Send one compact UTF-8 JSON object per line, terminated by LF. The 1 MiB maximum includes LF. Wait for a reply before sending the next request.

## Example exchange

The following lines alternate between client and server. The timestamp is illustrative.

```jsonl
{"version":1,"id":1,"method":"whoami"}
{"version":1,"id":1,"error":"UNAUTHENTICATED"}
{"version":1,"id":2,"method":"auth.login","data":{"username":"alex","password":"password"}}
{"version":1,"id":2,"data":{"expires_at":"2026-01-01T10:30:00Z","user":"alex"}}
{"version":1,"id":3,"method":"whoami"}
{"version":1,"id":3,"data":"alex"}
{"version":1,"id":4,"method":"auth.logout"}
{"version":1,"id":4,"data":true}
```

Use a nonzero unsigned 64-bit request ID. IDs correlate replies and do not provide deduplication. Use a fresh ID for each call. The method is a nonempty string. Data is optional JSON. A response echoes the ID and carries either data or an error code.

Only `auth.login` and `auth.logout` are reserved. Login is disabled unless an authenticator is configured. The example adds `ping`, `echo` and protected `whoami`. A successful login authorizes only this connection. The expiry is absolute UTC time.

## Failure behavior

| Code | Meaning |
| --- | --- |
| INVALID_REQUEST | Invalid envelope fields, version or missing login credentials |
| UNKNOWN_METHOD | No matching handler or login disabled |
| UNAUTHENTICATED | Login failed or a valid user session is required |
| RATE_LIMITED | Login budget exhausted |
| FRAME_TOO_LARGE | Encoded reply exceeded the limit, or the Go client rejected a local request |
| INTERNAL | Handler or encoding failure |

Handlers may return additional public `tcpguard.Code` values. Ordinary errors stay private. Malformed JSON, incompatible envelope field types, oversized inbound frames, incomplete reads and deadlines can close the socket without a reply. Reconnect and authenticate again. The Go client serializes calls and closes on in-flight cancellation.
