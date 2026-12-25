package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"gitlab.com/karpovicham/tcpguard"
	"gitlab.com/karpovicham/tcpguard/examples/echo"
	"log"
	"net"
	"os"
	"strings"
)

func main() {
	if e := run(); e != nil {
		log.Fatal(e)
	}
}
func run() error {
	addr := flag.String("addr", "127.0.0.1:9992", "server address")
	demo := flag.Bool("demo", false, "start an isolated local server and check the demo flow")
	flag.Parse()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if *demo {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			return e
		}
		*addr = l.Addr().String()
		done := make(chan error, 1)
		go func() { done <- echo.Server().Serve(ctx, l) }()
		defer func() {
			cancel()
			if e := <-done; e != nil {
				log.Print(e)
			}
		}()
	}
	c, e := tcpguard.Dial(ctx, *addr, echo.Identity("client"))
	if e != nil {
		return e
	}
	defer c.Close()
	fmt.Println("TCPGuard · TLS 1.3 ·", *addr)
	creds := map[string]string{"username": "alex", "password": "password"}
	if *demo {
		for _, step := range []struct {
			method string
			data   any
			want   string
			denied bool
		}{
			{"ping", nil, "pong", false}, {"whoami", nil, "", true}, {"auth.login", creds, "", false}, {"whoami", nil, "alex", false}, {"auth.logout", nil, "", false}, {"whoami", nil, "", true},
		} {
			var result any
			e = c.Call(ctx, step.method, step.data, &result)
			if step.denied && errors.Is(e, tcpguard.Unauthorized) {
				fmt.Println("✓", step.method, "rejected")
				continue
			}
			if e != nil || step.denied || step.want != "" && result != step.want {
				return fmt.Errorf("%s: unexpected reply %v (%v)", step.method, result, e)
			}
			fmt.Println("✓", step.method, result)
		}
		return nil
	}
	fmt.Println("Commands: ping, echo <text>, login (demo account), whoami, logout, exit")
	scan := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scan.Scan() {
			return scan.Err()
		}
		method, arg, _ := strings.Cut(strings.TrimSpace(scan.Text()), " ")
		var data any
		switch method {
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
		if e = c.Call(ctx, method, data, &result); e != nil {
			var code tcpguard.Code
			if !errors.As(e, &code) {
				return e
			}
			fmt.Println(e)
			continue
		}
		fmt.Println(string(result))
	}
}
