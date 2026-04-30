package main

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
)

// pipeConn wraps net.Pipe but routes all client writes through a goroutine
// so they never block the test goroutine. All client writes are best-effort.
// For tests where the server returns early (error path), unread bytes are
// discarded when the connection is closed.

// runSocksClient executes fn(client) in a goroutine so writes don't deadlock
// against a server that returns early without reading all bytes.
func runSocksClient(client net.Conn, fn func(net.Conn)) chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(client)
	}()
	return done
}

func TestSocksNegotiate_Connect(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	var gotTarget string
	var gotCmd byte
	var gotErr error
	go func() {
		defer close(serverDone)
		gotTarget, gotCmd, gotErr = socksNegotiate(server)
	}()

	clientDone := runSocksClient(client, func(c net.Conn) {
		// Greeting
		c.Write([]byte{5, 1, 0})
		resp := make([]byte, 2)
		io.ReadFull(c, resp)
		// CONNECT to example.com:443
		req := []byte{5, 1, 0, 3, byte(len("example.com"))}
		req = append(req, []byte("example.com")...)
		var pb [2]byte
		binary.BigEndian.PutUint16(pb[:], 443)
		req = append(req, pb[:]...)
		c.Write(req)
	})

	<-serverDone
	<-clientDone

	if gotErr != nil {
		t.Fatalf("socksNegotiate error: %v", gotErr)
	}
	if gotCmd != 1 {
		t.Errorf("cmd: got %d want 1 (CONNECT)", gotCmd)
	}
	if gotTarget != "example.com:443" {
		t.Errorf("target: got %q want example.com:443", gotTarget)
	}
}

func TestSocksNegotiate_UDPAssoc(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	var gotCmd byte
	var gotErr error
	go func() {
		defer close(serverDone)
		_, gotCmd, gotErr = socksNegotiate(server)
	}()

	clientDone := runSocksClient(client, func(c net.Conn) {
		c.Write([]byte{5, 1, 0})
		resp := make([]byte, 2)
		io.ReadFull(c, resp)
		// CMD=3 (UDP ASSOCIATE), ATYP=1, 0.0.0.0:0
		c.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0})
	})

	<-serverDone
	<-clientDone

	if gotErr != nil {
		t.Fatalf("error: %v", gotErr)
	}
	if gotCmd != 3 {
		t.Errorf("cmd: got %d want 3 (UDP ASSOCIATE)", gotCmd)
	}
}

func TestSocksNegotiate_IPv4(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	var gotTarget string
	var gotErr error
	go func() {
		defer close(serverDone)
		gotTarget, _, gotErr = socksNegotiate(server)
	}()

	clientDone := runSocksClient(client, func(c net.Conn) {
		c.Write([]byte{5, 1, 0})
		resp := make([]byte, 2)
		io.ReadFull(c, resp)
		// ATYP=1 (IPv4), 192.168.1.1:8080
		c.Write([]byte{5, 1, 0, 1, 192, 168, 1, 1, 0x1F, 0x90})
	})

	<-serverDone
	<-clientDone

	if gotErr != nil {
		t.Fatalf("error: %v", gotErr)
	}
	if gotTarget != "192.168.1.1:8080" {
		t.Errorf("target: got %q want 192.168.1.1:8080", gotTarget)
	}
}

func TestSocksNegotiate_IPv6(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	var gotErr error
	go func() {
		defer close(serverDone)
		_, _, gotErr = socksNegotiate(server)
	}()

	clientDone := runSocksClient(client, func(c net.Conn) {
		c.Write([]byte{5, 1, 0})
		resp := make([]byte, 2)
		io.ReadFull(c, resp)
		ipv6 := make([]byte, 16)
		ipv6[15] = 1 // ::1
		req := []byte{5, 1, 0, 4}
		req = append(req, ipv6...)
		req = append(req, 0, 80)
		c.Write(req)
	})

	<-serverDone
	<-clientDone

	if gotErr != nil {
		t.Fatalf("error: %v", gotErr)
	}
}

func TestSocksNegotiate_BadVersion(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	var gotErr error
	go func() {
		defer close(serverDone)
		_, _, gotErr = socksNegotiate(server)
	}()

	// Write SOCKS4 greeting asynchronously; server returns after reading 2 bytes.
	// Any unread bytes are discarded when client is closed.
	clientDone := runSocksClient(client, func(c net.Conn) {
		c.Write([]byte{4, 1, 0})
	})

	<-serverDone
	client.Close() // unblock the client goroutine if still writing
	<-clientDone

	if gotErr == nil {
		t.Error("expected error for SOCKS4 client")
	}
}

func TestSocksNegotiate_UnsupportedCmd(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	var gotErr error
	go func() {
		defer close(serverDone)
		_, _, gotErr = socksNegotiate(server)
	}()

	clientDone := runSocksClient(client, func(c net.Conn) {
		c.Write([]byte{5, 1, 0})
		resp := make([]byte, 2)
		io.ReadFull(c, resp)
		// CMD=2 (BIND) — unsupported; write async so unread bytes don't block
		c.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
	})

	<-serverDone
	client.Close()
	<-clientDone

	if gotErr == nil {
		t.Error("expected error for unsupported BIND command")
	}
}

func TestSocksSendSuccess(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	var sendErr error
	go func() {
		defer close(serverDone)
		sendErr = socksSendSuccess(server)
	}()

	buf := make([]byte, 10)
	n, err := io.ReadFull(client, buf)
	<-serverDone
	if err != nil || n != 10 {
		t.Fatalf("read: n=%d err=%v", n, err)
	}
	if buf[0] != 5 || buf[1] != 0 {
		t.Errorf("success reply header: got %v want [5,0,...]", buf[:2])
	}
	if sendErr != nil {
		t.Errorf("socksSendSuccess error: %v", sendErr)
	}
}

func TestSocksSendFailure(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		socksSendFailure(server, 0x05)
	}()

	buf := make([]byte, 10)
	io.ReadFull(client, buf)
	<-serverDone
	if buf[0] != 5 || buf[1] != 0x05 {
		t.Errorf("failure reply: got %v", buf[:2])
	}
}
