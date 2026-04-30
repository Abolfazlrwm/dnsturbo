package main

// HELLO frame layout (encrypted with the bootstrap AEAD, then DNS-wrapped):
//   [version:1][ephPub:32][nonce:16] = 49 bytes
//
// HELLO is sent by the client to initiate a session; HELLO_ACK is the server
// reply. After both sides have exchanged HELLOs, each derives the session key
// via deriveSessionKey(psk, ECDH(localPriv, remotePub), cNonce, sNonce, sid).

func buildHelloPayload(ephPub [32]byte, nonce [16]byte) []byte {
	out := make([]byte, 49)
	out[0] = wireVersion
	copy(out[1:], ephPub[:])
	copy(out[33:], nonce[:])
	return out
}

func parseHelloPayload(p []byte) (pub [32]byte, nonce [16]byte, ver byte, ok bool) {
	if len(p) < 49 {
		return
	}
	ver = p[0]
	copy(pub[:], p[1:33])
	copy(nonce[:], p[33:49])
	ok = true
	return
}
