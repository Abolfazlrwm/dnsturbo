package main

import (
	"encoding/binary"
	"net"
	"testing"
)

func TestAppendU16(t *testing.T) {
	cases := []struct {
		v    uint16
		want []byte
	}{
		{0, []byte{0, 0}},
		{1, []byte{0, 1}},
		{0xFF, []byte{0, 0xFF}},
		{0x0102, []byte{0x01, 0x02}},
		{0xFFFF, []byte{0xFF, 0xFF}},
	}
	for _, c := range cases {
		got := appendU16(nil, c.v)
		if got[0] != c.want[0] || got[1] != c.want[1] {
			t.Errorf("appendU16(%d): got %v want %v", c.v, got, c.want)
		}
		if binary.BigEndian.Uint16(got) != c.v {
			t.Errorf("round-trip failed for %d", c.v)
		}
	}
}

func TestAppendU32(t *testing.T) {
	cases := []uint32{0, 1, 0xFF, 0xAABBCCDD, 0xFFFFFFFF}
	for _, v := range cases {
		got := appendU32(nil, v)
		if len(got) != 4 {
			t.Errorf("appendU32(%d) length: got %d want 4", v, len(got))
		}
		if binary.BigEndian.Uint32(got) != v {
			t.Errorf("appendU32(%d) round-trip failed", v)
		}
	}
}

func TestAppendU16_Appends(t *testing.T) {
	base := []byte{0xAA}
	result := appendU16(base, 0x0102)
	if len(result) != 3 || result[0] != 0xAA || result[1] != 0x01 || result[2] != 0x02 {
		t.Errorf("append into existing slice: got %v", result)
	}
}

func TestMaxInt(t *testing.T) {
	cases := [][3]int{{1, 2, 2}, {5, 3, 5}, {0, 0, 0}, {-1, -2, -1}}
	for _, c := range cases {
		got := maxInt(c[0], c[1])
		if got != c[2] {
			t.Errorf("maxInt(%d,%d): got %d want %d", c[0], c[1], got, c[2])
		}
	}
}

func TestMinInt(t *testing.T) {
	cases := [][3]int{{1, 2, 1}, {5, 3, 3}, {0, 0, 0}, {-1, -2, -2}}
	for _, c := range cases {
		got := minInt(c[0], c[1])
		if got != c[2] {
			t.Errorf("minInt(%d,%d): got %d want %d", c[0], c[1], got, c[2])
		}
	}
}

func TestRandomU32NonZero(t *testing.T) {
	for i := 0; i < 1000; i++ {
		v := randomU32NonZero()
		if v == 0 {
			t.Fatal("randomU32NonZero returned 0")
		}
	}
}

func TestCloneUDPAddr_Nil(t *testing.T) {
	if cloneUDPAddr(nil) != nil {
		t.Error("cloneUDPAddr(nil) should return nil")
	}
}

func TestCloneUDPAddr_Independence(t *testing.T) {
	orig := &net.UDPAddr{IP: net.ParseIP("10.0.0.1"), Port: 9999}
	clone := cloneUDPAddr(orig)
	if clone == orig {
		t.Error("clone must be a different pointer")
	}
	if clone.Port != orig.Port {
		t.Errorf("clone port mismatch: got %d want %d", clone.Port, orig.Port)
	}
	// Mutate clone; orig must be unaffected
	clone.Port = 1111
	if orig.Port == 1111 {
		t.Error("original addr was mutated via clone")
	}
	// Mutate IP slice in clone
	clone.IP[0] = 0xFF
	if orig.IP[0] == 0xFF {
		t.Error("original IP was mutated via clone")
	}
}
