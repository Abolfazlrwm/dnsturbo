package main

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
)

// Phase 5 (O): builds DNS question for any domain and record type.
func buildDNSQuestion(domain string, qtype uint16) []byte {
	var q []byte
	for {
		i := 0
		for i < len(domain) && domain[i] != '.' {
			i++
		}
		label := domain[:i]
		q = append(q, byte(len(label)))
		q = append(q, []byte(label)...)
		if i >= len(domain) {
			break
		}
		domain = domain[i+1:]
	}
	q = append(q, 0)
	q = appendU16(q, qtype)
	q = appendU16(q, 1)
	return q
}

// Phase 5 (O): randomly select domain and record type.
func randomDNSQuestion(cfg Config) []byte {
	var randBuf [1]byte
	_, _ = rand.Read(randBuf[:])
	idx := int(randBuf[0]) % len(cfg.CDNDomains)
	domain := cfg.CDNDomains[idx]
	qtypes := []uint16{1, 28, 16, 43}
	_, _ = rand.Read(randBuf[:])
	qtype := qtypes[randBuf[0]%4]

	return buildDNSQuestion(domain, qtype)
}

func dnsWrap(ciphertext []byte, response bool, cfg Config) []byte {
	flags := uint16(0x0100)
	if response {
		var randBuf [1]byte
		_, _ = rand.Read(randBuf[:])
		flags = 0x8000
		if randBuf[0]%2 == 0 {
			flags |= 0x0080
		}
		_, _ = rand.Read(randBuf[:])
		if randBuf[0]%2 == 0 {
			flags |= 0x0100
		}
	}

	var rdLen int
	var fakeARecord []byte
	if response {
		fakeARecord = make([]byte, 0, 16)
		var ip [4]byte
		_, _ = rand.Read(ip[:])
		fakeARecord = append(fakeARecord, 0xc0, 0x0c)
		fakeARecord = appendU16(fakeARecord, 1)
		fakeARecord = appendU16(fakeARecord, 1)
		fakeARecord = appendU32(fakeARecord, 300)
		fakeARecord = appendU16(fakeARecord, 4)
		fakeARecord = append(fakeARecord, ip[:]...)
		rdLen = 2 + len(ciphertext)
	} else {
		rdLen = 2 + len(ciphertext)
	}

	cap0 := cfg.DNSMinLen
	if 64+len(ciphertext)+len(fakeARecord) > cap0 {
		cap0 = 64 + len(ciphertext) + len(fakeARecord)
	}
	p := make([]byte, 0, cap0)

	var txid [2]byte
	_, _ = rand.Read(txid[:])
	p = append(p, txid[0], txid[1])
	p = appendU16(p, flags)
	p = appendU16(p, 1)
	ancount := uint16(0)
	if response {
		ancount = 1
	}
	p = appendU16(p, ancount)
	p = appendU16(p, 0)
	p = appendU16(p, 1)

	dnsQ := randomDNSQuestion(cfg)
	p = append(p, dnsQ...)

	if response && len(fakeARecord) > 0 {
		p = append(p, fakeARecord...)
	}

	p = append(p, 0)
	p = appendU16(p, 0x0029)
	p = appendU16(p, 1500)
	p = appendU32(p, 0)
	p = appendU16(p, uint16(rdLen))
	p = appendU16(p, uint16(len(ciphertext)))
	p = append(p, ciphertext...)

	var padBuf [1]byte
	_, _ = rand.Read(padBuf[:])
	variance := int(padBuf[0])%(2*cfg.DNSPadVariance+1) - cfg.DNSPadVariance
	targetLen := cfg.DNSMinLen + variance
	if targetLen < cfg.DNSMinLen-cfg.DNSPadVariance {
		targetLen = cfg.DNSMinLen - cfg.DNSPadVariance
	}

	if len(p) < targetLen {
		old := len(p)
		p = append(p, make([]byte, targetLen-len(p))...)
		_, _ = rand.Read(p[old:])
	}
	return p
}

func skipDNSName(p []byte, pos int) (int, error) {
	for pos < len(p) {
		b := p[pos]
		if b == 0 {
			return pos + 1, nil
		}
		if b&0xc0 == 0xc0 {
			return pos + 2, nil
		}
		pos += int(b) + 1
	}
	return 0, errors.New("bad dns name")
}

func dnsUnwrap(p []byte) ([]byte, error) {
	if len(p) < 12 {
		return nil, errors.New("short dns")
	}
	qd := int(binary.BigEndian.Uint16(p[4:]))
	an := int(binary.BigEndian.Uint16(p[6:]))
	ns := int(binary.BigEndian.Uint16(p[8:]))
	ar := int(binary.BigEndian.Uint16(p[10:]))
	pos := 12

	// Questions: [name][type:2][class:2] — no TTL or rdLen.
	skipQuestions := func(count int) error {
		for i := 0; i < count; i++ {
			newPos, err := skipDNSName(p, pos)
			if err != nil {
				return err
			}
			pos = newPos + 4 // skip type(2) + class(2)
			if pos > len(p) {
				return errors.New("bad question")
			}
		}
		return nil
	}

	// Resource records: [name][type:2][class:2][ttl:4][rdlen:2][rdata:rdlen].
	skipRRs := func(count int) error {
		for i := 0; i < count; i++ {
			newPos, err := skipDNSName(p, pos)
			if err != nil {
				return err
			}
			pos = newPos
			if pos+10 > len(p) {
				return errors.New("bad rr header")
			}
			rdLen := int(binary.BigEndian.Uint16(p[pos+8:]))
			pos += 10 + rdLen
			if pos > len(p) {
				return errors.New("bad rdlen")
			}
		}
		return nil
	}

	if err := skipQuestions(qd); err != nil {
		return nil, err
	}
	if err := skipRRs(an); err != nil {
		return nil, errors.New("bad answer")
	}
	if err := skipRRs(ns); err != nil {
		return nil, errors.New("bad authority")
	}

	for i := 0; i < ar; i++ {
		if pos >= len(p) {
			return nil, errors.New("bad ar")
		}
		newPos, err := skipDNSName(p, pos)
		if err != nil {
			return nil, err
		}
		pos = newPos

		if pos+10 > len(p) {
			return nil, errors.New("bad rr")
		}
		typ := binary.BigEndian.Uint16(p[pos:])
		rdLen := int(binary.BigEndian.Uint16(p[pos+8:]))
		off := pos + 10
		end := off + rdLen
		if end > len(p) {
			return nil, errors.New("bad rdlen")
		}
		if typ == 0x0029 {
			if rdLen < 2 {
				return nil, errors.New("short opt")
			}
			n := int(binary.BigEndian.Uint16(p[off:]))
			if off+2+n > end {
				return nil, errors.New("bad clen")
			}
			return p[off+2 : off+2+n], nil
		}
		pos = end
	}
	return nil, errors.New("no opt")
}
