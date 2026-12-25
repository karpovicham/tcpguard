// Command collector logs memory samples from clients trusted by the configured CA.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"log"
	"net"
	"path/filepath"

	"github.com/karpovicham/tcpguard"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9993", "collector listen address")
	dir := flag.String("cert-dir", "etc", "directory containing ca.pem, server.pem and server.key")
	flag.Parse()

	identity := tcpguard.Identity{
		CertFile: filepath.Join(*dir, "server.pem"),
		KeyFile:  filepath.Join(*dir, "server.key"),
		CAFile:   filepath.Join(*dir, "ca.pem"),
	}

	s := &tcpguard.Server{Identity: identity}
	s.Handle("metrics.report", report)

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}

	log.Println("Listening on", listener.Addr())
	if err := s.Serve(context.Background(), listener); err != nil {
		log.Fatal(err)
	}
}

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
