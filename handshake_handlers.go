package main

import (
	"time"
)

// createClientSession runs the X25519 handshake and installs the resulting
// session as t.session. Returns nil only after the handshake completes.
func (t *Tunnel) createClientSession() error {
	priv, pub, err := generateX25519Keypair()
	if err != nil {
		return err
	}
	cNonce, err := generateNonce16()
	if err != nil {
		return err
	}
	id := randomU32NonZero()
	s := newSession(id, t.bootstrapAEAD)
	s.localPriv = priv
	s.localPub = pub
	s.cNonce = cNonce
	s.setPeer(t.serverAddr)
	t.setClientSession(s)

	payload := buildHelloPayload(pub, cNonce)
	if !t.queueFrame(s, 0, pktHello, payload, true) {
		return errHelloQueueFull
	}

	deadline := time.Now().Add(t.cfg.StreamOpenTimeout)
	retryEvery := t.cfg.OpenRetry
	if retryEvery <= 0 {
		retryEvery = 700 * time.Millisecond
	}
	ticker := time.NewTicker(retryEvery)
	defer ticker.Stop()

	for {
		if s.handshakeDone.Load() {
			t.metrics.HandshakeOK.Add(1)
			return nil
		}
		if time.Now().After(deadline) {
			t.metrics.HandshakeFail.Add(1)
			return errHandshakeTimeout
		}
		select {
		case <-t.ctx.Done():
			return errShutdown
		case <-ticker.C:
			if s.handshakeDone.Load() {
				t.metrics.HandshakeOK.Add(1)
				return nil
			}
			t.queueFrame(s, 0, pktHello, payload, true)
		}
	}
}

// handleHello runs on the server when the client's HELLO is received.
// It is idempotent: a duplicate HELLO replays the saved HELLO_ACK.
func (t *Tunnel) handleHello(s *Session, payload []byte) {
	pub, nonce, ver, ok := parseHelloPayload(payload)
	if !ok || ver != wireVersion {
		t.metrics.HandshakeFail.Add(1)
		return
	}

	s.hsMu.Lock()
	if s.handshakeDone.Load() {
		// Retry: rebuild the HELLO_ACK from stored state and re-send.
		serverPub := s.localPub
		serverNonce := s.sNonce
		s.hsMu.Unlock()
		ack := buildHelloPayload(serverPub, serverNonce)
		t.queueFrame(s, 0, pktHelloAck, ack, true)
		return
	}

	// Phase 7 (S1): only bootstrap-replay-check the very first HELLO that
	// would cause us to derive ECDH state. Re-sends from a legitimate client
	// arrive with the same nonce *after* handshakeDone is true (handled
	// above), so they bypass this gate.
	if t.bootstrapReplaySeen(nonce) {
		s.hsMu.Unlock()
		t.metrics.BootstrapReplayDrop.Add(1)
		return
	}

	priv, srvPub, err := generateX25519Keypair()
	if err != nil {
		s.hsMu.Unlock()
		t.metrics.HandshakeFail.Add(1)
		return
	}
	srvNonce, err := generateNonce16()
	if err != nil {
		s.hsMu.Unlock()
		t.metrics.HandshakeFail.Add(1)
		return
	}
	s.localPriv = priv
	s.localPub = srvPub
	s.remotePub = pub
	s.cNonce = nonce
	s.sNonce = srvNonce

	shared, err := computeECDH(priv, pub)
	if err != nil {
		s.hsMu.Unlock()
		t.metrics.HandshakeFail.Add(1)
		return
	}
	if err := s.activate(t.psk, shared); err != nil {
		s.hsMu.Unlock()
		t.metrics.HandshakeFail.Add(1)
		return
	}
	s.hsMu.Unlock()

	ack := buildHelloPayload(srvPub, srvNonce)
	t.queueFrame(s, 0, pktHelloAck, ack, true)
	t.metrics.HandshakeOK.Add(1)
}

// handleHelloAck runs on the client when HELLO_ACK arrives.
func (t *Tunnel) handleHelloAck(s *Session, payload []byte) {
	pub, nonce, ver, ok := parseHelloPayload(payload)
	if !ok || ver != wireVersion {
		t.metrics.HandshakeFail.Add(1)
		return
	}
	s.hsMu.Lock()
	defer s.hsMu.Unlock()
	if s.handshakeDone.Load() {
		return // already activated; ignore late HELLO_ACK
	}
	s.remotePub = pub
	s.sNonce = nonce
	shared, err := computeECDH(s.localPriv, pub)
	if err != nil {
		t.metrics.HandshakeFail.Add(1)
		return
	}
	if err := s.activate(t.psk, shared); err != nil {
		t.metrics.HandshakeFail.Add(1)
		return
	}
}
