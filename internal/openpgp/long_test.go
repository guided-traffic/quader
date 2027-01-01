package openpgp_test

import (
	"bytes"
	"crypto"
	"errors"
	"strings"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_DEB_020_AnRSAKeyAbove8192BitsVerifiesNothing: a certificate that signs with an RSA key of more than 8192 bits is refused where an
// administrator saves it, as an upstream's key and as an anchor's, for its size and not as a weak one; a kept set is read with it, no
// signature of that key counts, and the refusal names the key. A repository's own key is held to the bounds of its import alone. Unit, one
// certificate of 6 KB and one signature, about 0.3 s.
func TestR_DEB_020_AnRSAKeyAbove8192BitsVerifiesNothing(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	public, key := openpgptest.LongRSA(t, now.Add(-time.Hour))
	long := []byte(public)
	_, anchor := openpgp.ParseCertificates(long, now, openpgp.Limits{})
	_, upstream := openpgp.ParseArchiveKeys(long, now, openpgp.Limits{}, openpgp.KeyPolicy{})
	for at, err := range map[string]error{"an anchor": anchor, "an upstream's keys": upstream} {
		if !errors.Is(err, openpgp.ErrInvalid) || errors.Is(err, openpgp.ErrWeakKey) || !strings.Contains(err.Error(), "has an RSA key above 8192 bits") {
			t.Errorf("%s: %v, want the refusal that names the key's size", at, err)
		}
	}

	var sig bytes.Buffer
	document := []byte("Quader test document\n")
	if err := pgp.DetachSign(&sig, key, bytes.NewReader(document), &packet.Config{DefaultHash: crypto.SHA512, Time: func() time.Time { return now }}); err != nil {
		t.Fatal(err)
	}
	kept, err := openpgp.ParseStoredCertificates(long, openpgp.Limits{})
	if err != nil || len(kept) != 1 {
		t.Fatalf("a kept set: %d certificates, %v", len(kept), err)
	}
	_, err = openpgp.VerifyDetached(document, sig.Bytes(), kept, now, openpgp.Limits{})
	if openpgp.Reason(err) != openpgp.ReasonLargeKey || !strings.Contains(err.Error(), `the key "Long key" is larger than Quader verifies with: it is an RSA key above 8192 bits`) {
		t.Errorf("a signature of a kept key: %v, want the refusal that names the key", err)
	}
	own, err := openpgp.ParseOwnCertificates(long, openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if signer, err := openpgp.VerifyDetached(document, sig.Bytes(), own, now, openpgp.Limits{}); err != nil || signer != own[0].Fingerprint {
		t.Errorf("a signature of a repository's own key: %q, %v", signer, err)
	}
}
