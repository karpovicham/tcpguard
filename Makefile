.PHONY: help certs monitoring-certs collector agent demo server client check lint test e2e build bench fuzz
help:
	@echo "make collector | agent | demo | server | client | check | lint | test | e2e | build | bench | fuzz | certs | monitoring-certs"
	@echo 'make collector or make agent: ADDR=127.0.0.1:9993 CERT_DIR=etc'
certs:
	@sh scripts/gen_certs.sh
monitoring-certs:
	@sh scripts/monitoring_certs.sh

ADDR ?= 127.0.0.1:9993
ifeq ($(origin CERT_DIR),undefined)
CERT_DIR := etc
collector agent: certs
endif
export ADDR CERT_DIR

collector agent:
	go run ./examples/monitoring/$@ -addr "$$ADDR" -cert-dir "$$CERT_DIR"

demo: certs
	go run ./cmd/client -demo
server: certs
	go run ./cmd/server $(SERVER_FLAGS)
client: certs
	go run ./cmd/client
check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...
lint:
	go tool -modfile=tools/go.mod golangci-lint config verify
	go tool -modfile=tools/go.mod golangci-lint run ./...
test: check
	go test -race -count=1 -coverpkg=.,./internal/... -coverprofile=coverage.out ./...
e2e:
	go test -race -count=1 -v .
build:
	go build -o bin/ ./cmd/...
bench:
	go test -run='^$$' -bench=. -benchmem ./...
FUZZTIME ?= 10s
fuzz:
	go test -run='^$$' -fuzz=FuzzReceive -fuzztime=$(FUZZTIME) -parallel=2 ./internal/protocol
