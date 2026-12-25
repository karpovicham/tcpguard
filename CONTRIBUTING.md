# Contributing

Run `make test` and `make demo` before submitting a merge request. Include a regression test for behavior changes. For protocol changes, update the wire examples and explain compatibility with existing clients.

Keep application logic in examples. The library uses the Go standard library and accepts caller-provided credential verification. Never submit local identities or credentials. See [SECURITY.md](SECURITY.md) for private reporting.
