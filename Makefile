.PHONY: help certs demo server client check test e2e build
help:
	@echo "make demo | server | client | check | test | e2e | build | certs"
certs:
	@sh scripts/gen_certs.sh
demo: certs
	go run ./cmd/client -demo
server: certs
	go run ./cmd/server
client: certs
	go run ./cmd/client
check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...
test: check
	go test -race -count=1 -coverprofile=coverage.out ./...
e2e:
	go test -race -count=1 -v .
build:
	go build -o bin/ ./cmd/...
