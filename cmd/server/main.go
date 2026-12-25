package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/karpovicham/tcpguard"
	"github.com/karpovicham/tcpguard/internal/demo"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9992", "listen address")
	s := demo.Server()
	flag.IntVar(&s.MaxPeers, "max-peers", tcpguard.DefaultMaxPeers, "maximum simultaneous distinct client certificates")
	flag.IntVar(&s.MessagesPerMinute, "messages-per-minute", tcpguard.DefaultMessagesPerMinute, "requests per peer per minute")
	flag.DurationVar(&s.IdleTimeout, "idle-timeout", tcpguard.DefaultIdleTimeout, "maximum time to read one frame")
	flag.DurationVar(&s.RequestTimeout, "request-timeout", tcpguard.DefaultRequestTimeout, "handler deadline")
	flag.DurationVar(&s.WriteTimeout, "write-timeout", tcpguard.DefaultWriteTimeout, "response write deadline")

	verbose := flag.Bool("verbose", false, "log connection and request events")

	flag.Parse()

	if *verbose {
		s.Logger = slog.Default()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}

	log.Print("TCPGuard demo listening on ", l.Addr())

	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background(), l) }()

	select {
	case err = <-done:
	case <-ctx.Done():
		stop()

		deadline, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err = s.Shutdown(deadline); err == nil {
			_ = l.Close()
			err = <-done
		}
	}

	if err != nil && !errors.Is(err, net.ErrClosed) {
		log.Fatal(err)
	}
}
