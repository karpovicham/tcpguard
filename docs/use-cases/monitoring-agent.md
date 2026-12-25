# A monitoring agent

A Go agent reports its own heap usage to a collector every 30 seconds. It opens one TCP connection and sends the first sample immediately. The collector logs the value and replies `"ok"`.

[See how a report travels from agent to handler](../architecture.md).

## Run it

From the repository root, start the [collector](../../examples/monitoring/collector/main.go) on `127.0.0.1:9993`.

```sh
make collector
```

The collector creates local certificates if needed. Once it’s listening, start the [agent](../../examples/monitoring/agent/main.go) in another terminal from the same directory.

```sh
make agent
```

You should see a line like `heap_bytes=482304 reply=ok`. This measures memory allocated to Go objects in the agent process, not total machine memory. Stop both programs with Ctrl+C.

To run this across machines, follow the [certificate setup for two agents and one collector](../certificates.md).

## Which agents can report?

The collector accepts clients with a valid certificate from its test CA. It logs a short certificate fingerprint to distinguish peers. The fingerprint is a log label. For a real fleet, check the certificate against your device inventory before accepting reports.

## What you write

Register `s.Handle("metrics.report", report)` before calling `Serve`. TCPGuard supplies the verified certificate in `req.Peer`.

```go
func report(_ context.Context, req tcpguard.Request) (any, error) {
	var sample struct {
		HeapBytes *uint64 `json:"heap_bytes"`
	}
	if err := json.Unmarshal(req.Data, &sample); err != nil || sample.HeapBytes == nil {
		return nil, tcpguard.Invalid
	}

	peer := sha256.Sum256(req.Peer.Raw)
	log.Printf("peer=%x heap_bytes=%d", peer[:8], *sample.HeapBytes)
	return "ok", nil
}
```

On the agent, call this function on each tick using the same connected client.

```go
func sendSample(ctx context.Context, client *tcpguard.Client) error {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	sample := map[string]uint64{"heap_bytes": stats.HeapAlloc}

	var reply string
	if err := client.Call(ctx, "metrics.report", sample, &reply); err != nil {
		return err
	}

	log.Printf("heap_bytes=%d reply=%s", stats.HeapAlloc, reply)
	return nil
}
```

The example exits on a connection error. A deployed agent would usually reconnect with backoff. The collector only logs samples, so use your own storage if you need history.

[Connection settings](../configuration.md) · [Security model](../../SECURITY.md) · [Messenger example](messenger.md)
