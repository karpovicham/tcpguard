// Command agent reports its own Go heap usage on one persistent connection.
package main

import (
	"context"
	"flag"
	"log"
	"path/filepath"
	"runtime"
	"time"

	"github.com/karpovicham/tcpguard"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9993", "collector dial address")
	dir := flag.String("cert-dir", "etc", "directory containing ca.pem, client.pem and client.key")
	flag.Parse()

	identity := tcpguard.Identity{
		CertFile: filepath.Join(*dir, "client.pem"),
		KeyFile:  filepath.Join(*dir, "client.key"),
		CAFile:   filepath.Join(*dir, "ca.pem"),
	}

	if err := run(context.Background(), *addr, identity); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, addr string, identity tcpguard.Identity) error {
	client, err := tcpguard.Dial(ctx, addr, identity)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		if err := sendSample(ctx, client); err != nil {
			return err
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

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
