# TCPGuard benchmarks

Sending `hello` and receiving it back took **27.02 µs** on an open TLS connection. That’s the median of five runs with the client and server on the same Mac.

## Frame decoding

These measurements cover reading and decoding one JSON message. They exclude TLS, network delay and application code.

| Frame size | Decode time | Bytes allocated | Allocations |
| --- | ---: | ---: | ---: |
| 1 KiB | 3.47 µs | 1.30 KiB | 7 |
| 16 KiB | 46.51 µs | 16.31 KiB | 7 |
| 64 KiB | 191.31 µs | 64.35 KiB | 7 |
| 1 MiB | 2.95 ms | 1.01 MiB | 7 |

The [decoder](../internal/protocol/frame.go) reads short lines directly and reuses a temporary buffer for longer ones. Each payload gets its own copy so the next read cannot overwrite it.

The bytes column adds up all memory allocated while decoding one message. Peak memory use depends on how many clients are active and whether reusable buffers are available.

## Run locally

Use `make bench` for a quick run. For five runs per case, use

```sh
go test -p 1 -run='^$' -bench=. -benchmem -count=5 ./...
```

The table shows medians from five runs on an Apple M2 Pro with 12 logical processors, macOS arm64 and Go 1.26.12. Frame sizes include the JSON envelope, ASCII payload and newline.

[Raw samples for all 21 cases](benchmark-samples.csv) · [Frame benchmark code](../internal/protocol/benchmark_test.go)
