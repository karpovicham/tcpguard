package main

import (
	"context"
	"flag"
	"gitlab.com/karpovicham/tcpguard/examples/echo"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9992", "listen address")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	l, e := net.Listen("tcp", *addr)
	if e != nil {
		log.Fatal(e)
	}
	log.Print("TCPGuard demo listening on ", l.Addr())
	if e = echo.Server().Serve(ctx, l); e != nil {
		log.Fatal(e)
	}
}
