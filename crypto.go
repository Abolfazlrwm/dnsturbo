package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"sync"

	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"
)

// nonceWrapThreshold: trigger forced session close before AES-GCM nonce reuse.
// txSeq is uint32; cap well below 2^32 for safety margin.
const nonceWrapThreshold uint32 = 0xFFFF0000

// deriveBootstrapKey derives the PSK-only AEAD key used exclusively for
// HELLO / HELLO_ACK packets, before the X25519 ECDH session key exists.
func deriveBootstrapKey(psk string) ([]byte, error) {
	r := hkdf.New(sha256.New,
		[]byte(psk),
		[]byte("dnsturbo-v6-bootstrap-salt"),
		[]byte("dnsturbo-v6-bootstrap"))
	out := make([]byte, 32)
	if _, err := io.ReadFull(r, out); err != nil {
		return nil, err
	}
	return out, nil
}

// deriveSessionKey mixes the PSK with the X25519 shared secret and the two
// nonces exchanged during the handshake to produce a forward-secret key.
func deriveSessionKey(psk string, ecdhShared, cNonce, sNonce []byte, sessionID uint32) ([]byte, error) {
	var sidBytes [4]byte
	binary.BigEndian.PutUint32(sidBytes[:], sessionID)
	salt := make([]byte, 0, 4+len(cNonce)+len(sNonce))
	salt = append(salt, sidBytes[:]...)
	salt = append(salt, cNonce...)
	salt = append(salt, sNonce...)
	ikm := make([]byte, 0, len(psk)+len(ecdhShared))
	ikm = append(ikm, []byte(psk)...)
	ikm = append(ikm, ecdhShared...)
	r := hkdf.New(sha256.New, ikm, salt, []byte("dnsturbo-v6-session"))
	out := make([]byte, 32)
	if _, err := io.ReadFull(r, out); err != nil {
		return nil, err
	}
	return out, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func generateX25519Keypair() (priv, pub [32]byte, err error) {
	if _, err = io.ReadFull(rand.Reader, priv[:]); err != nil {
		return
	}
	p, e := curve25519.X25519(priv[:], curve25519.Basepoint)
	if e != nil {
		err = e
		return
	}
	copy(pub[:], p)
	return
}

func computeECDH(priv, peerPub [32]byte) ([]byte, error) {
	return curve25519.X25519(priv[:], peerPub[:])
}

func generateNonce16() ([16]byte, error) {
	var n [16]byte
	if _, err := rand.Read(n[:]); err != nil {
		return n, err
	}
	return n, nil
}

func buildNonce(dst *[12]byte, direction byte, sessionID, seq uint32) []byte {
	dst[0] = direction
	dst[1], dst[2], dst[3] = 0, 0, 0
	binary.BigEndian.PutUint32(dst[4:], sessionID)
	binary.BigEndian.PutUint32(dst[8:], seq)
	return dst[:]
}

func encryptWith(aead cipher.AEAD, direction byte, sessionID, seq uint32, plain []byte) []byte {
	var n [12]byte
	return aead.Seal(nil, buildNonce(&n, direction, sessionID, seq), plain, nil)
}

func decryptWith(aead cipher.AEAD, direction byte, sessionID, seq uint32, ct []byte) ([]byte, error) {
	var n [12]byte
	return aead.Open(nil, buildNonce(&n, direction, sessionID, seq), ct, nil)
}

// ReplayWindow: 256-bit sliding-window protector keyed on packet seq.
// bit i corresponds to (high - i): bit 0 = high.
type ReplayWindow struct {
	mu   sync.Mutex
	high uint32
	bits [4]uint64
}

// CheckAndMark returns true if seq has not been seen within the window.
// Caller must only proceed with packet processing when the result is true.
func (rw *ReplayWindow) CheckAndMark(seq uint32) bool {
	rw.mu.Lock()
	defer rw.mu.Unlock()
	if seq == 0 {
		return false
	}
	if rw.high == 0 {
		rw.high = seq
		rw.bits = [4]uint64{1, 0, 0, 0}
		return true
	}
	if seq > rw.high {
		shift := seq - rw.high
		if shift >= 256 {
			rw.bits = [4]uint64{}
		} else {
			for i := uint32(0); i < shift; i++ {
				rw.bits[3] = (rw.bits[3] << 1) | (rw.bits[2] >> 63)
				rw.bits[2] = (rw.bits[2] << 1) | (rw.bits[1] >> 63)
				rw.bits[1] = (rw.bits[1] << 1) | (rw.bits[0] >> 63)
				rw.bits[0] = rw.bits[0] << 1
			}
		}
		rw.high = seq
		rw.bits[0] |= 1
		return true
	}
	bit := rw.high - seq
	if bit >= 256 {
		return false
	}
	word := bit / 64
	mask := uint64(1) << (bit % 64)
	if rw.bits[word]&mask != 0 {
		return false
	}
	rw.bits[word] |= mask
	return true
}
