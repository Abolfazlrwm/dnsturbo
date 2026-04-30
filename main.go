package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	cfg := loadConfig()
	serverMode := flag.NewFlagSet("server", flag.ExitOnError)
	clientMode := flag.NewFlagSet("client", flag.ExitOnError)
	serverListen := serverMode.String("listen", cfg.Listen, "listen host:port")
	clientServer := clientMode.String("server", cfg.Server, "server host:port")
	clientSocks := clientMode.String("socks", cfg.Socks, "socks host:port")
	pskS := serverMode.String("psk", cfg.PSK, "pre-shared key")
	pskC := clientMode.String("psk", cfg.PSK, "pre-shared key")
	if len(os.Args) < 2 {
		fmt.Println("usage:\n  dnsturbo server --listen 0.0.0.0:8555\n  dnsturbo client --server 1.2.3.4:8555 --socks 127.0.0.1:1133")
		os.Exit(2)
	}
	isServer := false
	switch os.Args[1] {
	case "server":
		_ = serverMode.Parse(os.Args[2:])
		cfg.Listen = *serverListen
		cfg.PSK = *pskS
		isServer = true
	case "client":
		_ = clientMode.Parse(os.Args[2:])
		cfg.Server = *clientServer
		cfg.Socks = *clientSocks
		cfg.PSK = *pskC
	default:
		fmt.Println("mode must be server or client")
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	t, err := NewTunnel(cfg, isServer)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
	go func() { <-ctx.Done(); t.cancel(); t.retx.Stop() }()

	if isServer {
		err = t.startServer()
	} else {
		err = t.startClient()
	}
	if err != nil && !errors.Is(err, net.ErrClosed) {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
