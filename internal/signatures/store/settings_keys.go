package store

import (
	"crypto/x509"
	"encoding/pem"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// The keys a remote's settings name for its upstream (R-SIG-006, Q-SIG-31, Q-SIG-515): what the integrity check of a signature the remote
// attaches may verify with, never an anchor.

// maxPEMKeys bounds the keys read from one apk.upstreamKeys: the repository service saves at most 32 (formats/alpine.md R-APK-016), so
// only a row written around it holds more.
const maxPEMKeys = 32

// armoredKeys parses the armored OpenPGP certificates of deb.upstreamKeys or rpm.upstreamKeys, the key file as the upstream publishes it
// (Q-RPM-1870), by the rules of an OpenPGP anchor, one by one, so that a key no anchor takes (an expired DSA key beside the current one)
// leaves the others; a text that does not parse names none.
func armoredKeys(text string) []anchors.OpenPGPCertificate {
	if text == "" {
		return nil
	}
	certs, err := openpgp.ParseStoredArchiveKeys([]byte(text), openpgp.Limits{}, openpgp.KeyPolicy{})
	if err != nil {
		return nil
	}
	var out []anchors.OpenPGPCertificate
	for _, c := range certs {
		m := anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: string(openpgp.ArmorCertificates(c))}}
		if p, err := anchors.Parse(anchors.KindOpenPGP, m); err == nil {
			out = append(out, p.OpenPGP...)
		}
	}
	return out
}

// pemKeys parses the PEM public keys of apk.upstreamKeys (formats/alpine.md R-APK-016): each block `PUBLIC KEY` (SubjectPublicKeyInfo)
// or `RSA PUBLIC KEY` (PKCS #1) by the rules of a public-key anchor, one by one, so that a block that does not parse leaves the others.
// apk-rsa verifies with the RSA keys among them; the ECDSA P-256 keys of an OpenWrt tree verify no package, which carries no signature.
func pemKeys(text string) []anchors.ParsedKey {
	var out []anchors.ParsedKey
	rest := []byte(text)
	for len(out) < maxPEMKeys {
		block, after := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = after
		der := block.Bytes
		switch block.Type {
		case "PUBLIC KEY":
		case "RSA PUBLIC KEY":
			k, err := x509.ParsePKCS1PublicKey(block.Bytes)
			if err != nil {
				continue
			}
			if der, err = x509.MarshalPKIXPublicKey(k); err != nil {
				continue
			}
		default:
			continue
		}
		entry := anchors.PublicKeyEntry{PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}
		if p, err := anchors.Parse(anchors.KindPublicKey, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{entry}}}); err == nil {
			out = append(out, p.Public...)
		}
	}
	return out
}
