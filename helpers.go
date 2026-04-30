package main

import (
	"crypto/rand"
	"encoding/binary"
	"net"
	"syscall"
	"time"
)

func appendU16(p []byte, v uint16) []byte { return append(p, byte(v>>8), byte(v)) }
func appendU32(p []byte, v uint32) []byte {
	return append(p, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxDur(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

func randomU32NonZero() uint32 {
	var b [4]byte
	for {
		if _, err := rand.Read(b[:]); err != nil {
			return uint32(time.Now().UnixNano())
		}
		v := binary.BigEndian.Uint32(b[:])
		if v != 0 {
			return v
		}
	}
}

func cloneUDPAddr(a *net.UDPAddr) *net.UDPAddr {
	if a == nil {
		return nil
	}
	b := *a
	if a.IP != nil {
		b.IP = append(net.IP(nil), a.IP...)
	}
	return &b
}

func setUDPBuffers(c *net.UDPConn) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	err = raw.Control(func(fd uintptr) {
		size := 16 * 1024 * 1024
		if e := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, size); e != nil {
			serr = e
		}
		if e := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_SNDBUF, size); e != nil {
			serr = e
		}
	})
	if err != nil {
		return err
	}
	return serr
}
