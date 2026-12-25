package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strings"

	"github.com/karpovicham/tcpguard"
	"github.com/karpovicham/tcpguard/internal/demo"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:9992", "server address")
	demoMode := flag.Bool("demo", false, "start an isolated local server and check the demo flow")

	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if *demoMode {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}

		*addr = l.Addr().String()

		done := make(chan error, 1)
		go func() { done <- demo.Server().Serve(ctx, l) }()

		defer func() {
			cancel()

			if err := <-done; err != nil {
				log.Print(err)
			}
		}()
	}

	c, err := tcpguard.Dial(ctx, *addr, demo.Identity("client"))
	if err != nil {
		return err
	}

	defer func() { _ = c.Close() }()

	fmt.Println("TCPGuard · TLS 1.3 ·", *addr)

	creds := map[string]string{"username": "alex", "password": "password"}
	if *demoMode {
		return runDemo(ctx, c, creds)
	}

	return interactive(ctx, c, creds)
}

func runDemo(ctx context.Context, c *tcpguard.Client, creds map[string]string) error {
	steps := []struct {
		method string
		data   any
		want   string
		denied bool
	}{
		{"ping", nil, "pong", false},
		{"whoami", nil, "", true},
		{"auth.login", creds, "", false},
		{"whoami", nil, "alex", false},
		{"auth.logout", nil, "", false},
		{"whoami", nil, "", true},
	}

	for _, step := range steps {
		var result any

		err := c.Call(ctx, step.method, step.data, &result)
		if step.denied && errors.Is(err, tcpguard.Unauthenticated) {
			fmt.Println("✓", step.method, "rejected")
			continue
		}

		if err != nil {
			return fmt.Errorf("%s: %w", step.method, err)
		}

		if step.denied || step.want != "" && result != step.want {
			return fmt.Errorf("%s: unexpected reply %v", step.method, result)
		}

		fmt.Println("✓", step.method, result)
	}

	return nil
}

func interactive(ctx context.Context, c *tcpguard.Client, creds map[string]string) error {
	fmt.Println("Type help for available commands.")

	scan := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("> ")

		if !scan.Scan() {
			return scan.Err()
		}

		method, arg, _ := strings.Cut(strings.TrimSpace(scan.Text()), " ")

		var data any

		switch method {
		case "help":
			fmt.Println(`Commands:
  help         Show this command list
  ping         Check the server connection
  echo <text>  Send text and print the reply
  login        Sign in with the demo account
  whoami       Show the signed-in user
  logout       End the current session
  exit         Close the client`)

			continue
		case "exit":
			return nil
		case "":
			continue
		case "login":
			method = "auth.login"
			data = creds
		case "logout":
			method = "auth.logout"
		case "echo":
			data = arg
		}

		var result json.RawMessage
		if err := c.Call(ctx, method, data, &result); err != nil {
			var code tcpguard.Code
			if !errors.As(err, &code) {
				return err
			}

			fmt.Println(err)

			continue
		}

		fmt.Println(string(result))
	}
}
