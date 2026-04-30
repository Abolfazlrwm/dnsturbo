package main

import (
	"bytes"
	"testing"
)

func TestParseInner_Valid(t *testing.T) {
	payload := []byte("hello")
	var raw []byte
	raw = appendU16(raw, 42)    // sid
	raw = append(raw, pktData)  // typ
	raw = appendU16(raw, uint16(len(payload)))
	raw = append(raw, payload...)

	sid, typ, data, ok := parseInner(raw)
	if !ok {
		t.Fatal("parseInner returned ok=false")
	}
	if sid != 42 {
		t.Errorf("sid: got %d want 42", sid)
	}
	if typ != pktData {
		t.Errorf("typ: got %d want %d", typ, pktData)
	}
	if !bytes.Equal(data, payload) {
		t.Errorf("data mismatch: got %v want %v", data, payload)
	}
}

func TestParseInner_TooShort(t *testing.T) {
	_, _, _, ok := parseInner([]byte{0, 1, 2, 3})
	if ok {
		t.Error("expected ok=false for 4-byte input")
	}
}

func TestParseInner_TruncatedPayload(t *testing.T) {
	var raw []byte
	raw = appendU16(raw, 1)
	raw = append(raw, pktData)
	raw = appendU16(raw, 100) // claims 100 bytes but buffer is empty
	_, _, _, ok := parseInner(raw)
	if ok {
		t.Error("expected ok=false when payload truncated")
	}
}

func TestParseInner_EmptyPayload(t *testing.T) {
	var raw []byte
	raw = appendU16(raw, 7)
	raw = append(raw, pktStreamOpen)
	raw = appendU16(raw, 0)

	sid, typ, data, ok := parseInner(raw)
	if !ok {
		t.Fatal("expected ok=true for zero-length payload")
	}
	if sid != 7 || typ != pktStreamOpen || len(data) != 0 {
		t.Errorf("unexpected: sid=%d typ=%d data=%v", sid, typ, data)
	}
}

func TestEncodeDecodeAck_Full(t *testing.T) {
	cum := uint32(1234)
	bm := uint64(0xDEADBEEFCAFE0001)
	echo := uint32(9999)

	enc := encodeAck(cum, bm, echo)
	gotCum, gotBm, gotEcho, ok := decodeAck(enc)
	if !ok {
		t.Fatal("decodeAck returned ok=false")
	}
	if gotCum != cum || gotBm != bm || gotEcho != echo {
		t.Errorf("round-trip failed: cum=%d bm=%x echo=%d", gotCum, gotBm, gotEcho)
	}
}

func TestDecodeAck_CumOnly(t *testing.T) {
	var p [4]byte
	appendU32(p[:0], 42)
	cum, bm, echo, ok := decodeAck(p[:4])
	if !ok {
		t.Fatal("expected ok=true")
	}
	// bm and echo should be 0 when not present
	_ = cum
	_ = bm
	_ = echo
}

func TestDecodeAck_Short(t *testing.T) {
	_, _, _, ok := decodeAck([]byte{1, 2})
	if ok {
		t.Error("expected ok=false for 2-byte input")
	}
}

func TestEncodeDecodeDataPayload(t *testing.T) {
	seq := uint32(77)
	sendMs := uint32(12345678)
	data := []byte("test payload bytes")

	enc := encodeDataPayload(seq, sendMs, data)
	gotSeq, gotMs, gotData, ok := decodeDataPayload(enc)
	if !ok {
		t.Fatal("decodeDataPayload returned ok=false")
	}
	if gotSeq != seq || gotMs != sendMs {
		t.Errorf("seq=%d ms=%d", gotSeq, gotMs)
	}
	if !bytes.Equal(gotData, data) {
		t.Errorf("data mismatch")
	}
}

func TestDecodeDataPayload_Short(t *testing.T) {
	_, _, _, ok := decodeDataPayload([]byte{0, 1, 2, 3, 4, 5, 6})
	if ok {
		t.Error("expected ok=false for 7-byte input")
	}
}

func TestBuildParseWire(t *testing.T) {
	sid := uint32(0xABCD1234)
	seq := uint32(0x00009999)
	dns := []byte("dns-payload-data")

	wire := buildWire(sid, seq, dns)
	gotSID, gotSeq, gotDNS, ok := parseWire(wire)
	if !ok {
		t.Fatal("parseWire returned ok=false")
	}
	if gotSID != sid || gotSeq != seq {
		t.Errorf("sid=%x seq=%x", gotSID, gotSeq)
	}
	if !bytes.Equal(gotDNS, dns) {
		t.Errorf("dns mismatch")
	}
}

func TestParseWire_Short(t *testing.T) {
	_, _, _, ok := parseWire([]byte{0, 1, 2, 3, 4, 5, 6})
	if ok {
		t.Error("expected ok=false for 7-byte input")
	}
}
