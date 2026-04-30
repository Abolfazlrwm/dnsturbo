package main

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"time"
)

// Phase 6 (Z): socksNegotiate performs SOCKS5 method negotiation + request parsing
// but does NOT send the success reply yet. Returns "host:port" target and command byte.
// Supported commands: 1 = CONNECT, 3 = UDP ASSOCIATE.
func socksNegotiate(c net.Conn) (string, byte, error) {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	defer c.SetDeadline(time.Time{})

	h := make([]byte, 2)
	if _, err := io.ReadFull(c, h); err != nil {
		return "", 0, err
	}
	if h[0] != 5 {
		return "", 0, errors.New("not socks5")
	}
	methods := make([]byte, int(h[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return "", 0, err
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return "", 0, err
	}

	req := make([]byte, 4)
	if _, err := io.ReadFull(c, req); err != nil {
		return "", 0, err
	}
	if req[0] != 5 {
		return "", 0, errors.New("bad socks version")
	}
	cmd := req[1]
	if cmd != 1 && cmd != 3 {
		return "", 0, errors.New("unsupported cmd")
	}

	var host string
	switch req[3] {
	case 1: // IPv4
		b := make([]byte, 4)
		if _, err := io.ReadFull(c, b); err != nil {
			return "", 0, err
		}
		host = net.IP(b).String()
	case 3: // domain name
		l := make([]byte, 1)
		if _, err := io.ReadFull(c, l); err != nil {
			return "", 0, err
		}
		b := make([]byte, int(l[0]))
		if _, err := io.ReadFull(c, b); err != nil {
			return "", 0, err
		}
		host = string(b)
	case 4: // IPv6
		b := make([]byte, 16)
		if _, err := io.ReadFull(c, b); err != nil {
			return "", 0, err
		}
		host = net.IP(b).String()
	default:
		return "", 0, errors.New("bad atyp")
	}

	pb := make([]byte, 2)
	if _, err := io.ReadFull(c, pb); err != nil {
		return "", 0, err
	}
	port := int(binary.BigEndian.Uint16(pb))
	return net.JoinHostPort(host, strconv.Itoa(port)), cmd, nil
}

// Phase 6 (Z): socksSendSuccess sends a SOCKS5 success reply.
func socksSendSuccess(c net.Conn) error {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	defer c.SetDeadline(time.Time{})
	_, err := c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	return err
}

// Phase 6 (Z): socksSendFailure sends a SOCKS5 error reply with the given code.
func socksSendFailure(c net.Conn, code byte) error {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	defer c.SetDeadline(time.Time{})
	_, err := c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0})
	return err
}
