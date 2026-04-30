package main

import "encoding/binary"

const (
	pktData         byte = 1
	pktStreamOpen   byte = 2
	pktStreamReady  byte = 3
	pktStreamClose  byte = 4
	pktKeepalive    byte = 5
	pktAck          byte = 6
	pktSessionClose byte = 10
	pktHello        byte = 11
	pktHelloAck     byte = 12
	pktUDPData      byte = 13

	dirC2S byte = 0xC1
	dirS2C byte = 0x5E

	maxStreamID   = 0xffff
	ackBitmapBits = 64

	wireVersion byte = 1
)

func parseInner(p []byte) (uint16, byte, []byte, bool) {
	if len(p) < 5 {
		return 0, 0, nil, false
	}
	sid := binary.BigEndian.Uint16(p[0:])
	typ := p[2]
	n := int(binary.BigEndian.Uint16(p[3:]))
	if 5+n > len(p) {
		return 0, 0, nil, false
	}
	return sid, typ, p[5 : 5+n], true
}

// Phase 3: extended ACK includes echoedSendMs (4 bytes)
// payload: [cum:4][bitmap:8][echoedSendMs:4] = 16 bytes
func encodeAck(cum uint32, bitmap uint64, echoedSendMs uint32) []byte {
	out := make([]byte, 16)
	binary.BigEndian.PutUint32(out[0:], cum)
	binary.BigEndian.PutUint64(out[4:], bitmap)
	binary.BigEndian.PutUint32(out[12:], echoedSendMs)
	return out
}

func decodeAck(p []byte) (cum uint32, bm uint64, echoedSendMs uint32, ok bool) {
	if len(p) < 4 {
		return 0, 0, 0, false
	}
	cum = binary.BigEndian.Uint32(p)
	if len(p) >= 12 {
		bm = binary.BigEndian.Uint64(p[4:])
	}
	if len(p) >= 16 {
		echoedSendMs = binary.BigEndian.Uint32(p[12:])
	}
	ok = true
	return
}

// Phase 3: DATA payload format: [seq:4][sendMs:4][data...]
func encodeDataPayload(seq uint32, sendMs uint32, data []byte) []byte {
	out := make([]byte, 8+len(data))
	binary.BigEndian.PutUint32(out[0:], seq)
	binary.BigEndian.PutUint32(out[4:], sendMs)
	copy(out[8:], data)
	return out
}

func decodeDataPayload(p []byte) (seq uint32, sendMs uint32, data []byte, ok bool) {
	if len(p) < 8 {
		return 0, 0, nil, false
	}
	seq = binary.BigEndian.Uint32(p[0:])
	sendMs = binary.BigEndian.Uint32(p[4:])
	data = p[8:]
	ok = true
	return
}

func buildWire(sessionID, seq uint32, dns []byte) []byte {
	out := make([]byte, 8+len(dns))
	binary.BigEndian.PutUint32(out[0:], sessionID)
	binary.BigEndian.PutUint32(out[4:], seq)
	copy(out[8:], dns)
	return out
}

func parseWire(p []byte) (uint32, uint32, []byte, bool) {
	if len(p) < 8 {
		return 0, 0, nil, false
	}
	return binary.BigEndian.Uint32(p[0:]), binary.BigEndian.Uint32(p[4:]), p[8:], true
}
