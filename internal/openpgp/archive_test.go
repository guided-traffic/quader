package openpgp

import (
	"bytes"
	"crypto"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// TestR_DEB_020_AnUpstreamsKeyFileIsTakenAsItIsPublished: the keys of a remote are read as distributions publish them (Q-RPM-1870): an
// expired, a revoked and a not yet valid key beside a valid one are kept in the set and refuse nothing, text around and between the armored
// blocks is passed over, the blocks together are the set; the reader of the stored text answers the same keys. Keys made by the test,
// milliseconds.
func TestR_DEB_020_AnUpstreamsKeyFileIsTakenAsItIsPublished(t *testing.T) {
	created := base.Add(-48 * time.Hour)
	current := string(publicBlock(t, newEntity(t, "current", created, nil)))
	second := string(publicBlock(t, newEntity(t, "second", created, nil)))
	expired := string(publicBlock(t, expiredEntity(t, "old")))
	future := string(publicBlock(t, newEntity(t, "future", base.Add(time.Hour), nil)))
	gone := newEntity(t, "revoked", created, nil)
	if err := gone.RevokeKey(packet.NoReason, "", &packet.Config{Time: func() time.Time { return base.Add(-time.Hour) }}); err != nil {
		t.Fatal(err)
	}
	revoked := string(publicBlock(t, gone))
	listing := "pub   4096R/FD431D51 2009-10-22\nuid                  Vendor (release key 2) <security@example.com>\n\n"

	for name, tc := range map[string]struct {
		text string
		want []string
	}{
		"an expired key before the current one": {expired + current, []string{"old", "current"}},
		"an expired key after the current one":  {current + expired, []string{"current", "old"}},
		"a revoked key beside the current one":  {revoked + current, []string{"revoked", "current"}},
		"a key of tomorrow":                     {current + future, []string{"current", "future"}},
		"text before the block":                 {listing + current, []string{"current"}},
		"text after the block":                  {current + "\nImport it with your package manager.\n", []string{"current"}},
		"text between two blocks":               {listing + current + listing + second, []string{"current", "second"}},
		"line ends of another system":           {strings.ReplaceAll(listing+current, "\n", "\r\n"), []string{"current"}},
	} {
		t.Run(name, func(t *testing.T) {
			saved, err := ParseArchiveKeys([]byte(tc.text), base, Limits{})
			if err != nil {
				t.Fatalf("refused: %v", err)
			}
			stored, err := ParseStoredArchiveKeys([]byte(tc.text), Limits{})
			if err != nil {
				t.Fatalf("the stored text does not read: %v", err)
			}
			if got := userIDs(saved); !slices.Equal(got, tc.want) || !slices.Equal(userIDs(stored), tc.want) {
				t.Errorf("keys = %v at the save, %v stored, want %v", got, userIDs(stored), tc.want)
			}
		})
	}
}

// TestR_DEB_020_AKeyFileOfAnUpstreamIsRefusedForWhatItLacks: a file whose every key has expired says so with each key's name, once per
// name; an expired key hides no other fault: a weak or non-signing key beside a valid one, secret key material in or around a block, a
// block of another kind, an open block and the bound of 32 keys, which counts expired keys too, refuse the text. Milliseconds.
func TestR_DEB_020_AKeyFileOfAnUpstreamIsRefusedForWhatItLacks(t *testing.T) {
	created := base.Add(-48 * time.Hour)
	entity := newEntity(t, "current", created, nil)
	current := string(publicBlock(t, entity))
	expired := string(publicBlock(t, expiredEntity(t, "old")))
	weak := string(publicBlock(t, newEntity(t, "weak", created, func(c *packet.Config) { c.Algorithm = packet.PubKeyAlgoRSA; c.RSABits = 1536 })))
	many := strings.Repeat(current, 32) + expired

	_, err := ParseArchiveKeys([]byte(expired+string(publicBlock(t, expiredEntity(t, "old")))+string(publicBlock(t, expiredEntity(t, "older")))), base, Limits{})
	var ended *ExpiredKeysError
	if !errors.As(err, &ended) || !errors.Is(err, ErrInvalid) || !slices.Equal(ended.Names, []string{"old", "older"}) {
		t.Errorf("only expired keys: %v, want the names old and older", err)
	} else if s := err.Error(); !strings.Contains(s, `"old" (`) || !strings.Contains(s, "expired") || !strings.Contains(s, "current key") {
		t.Errorf("only expired keys: %q names no key or not what helps", s)
	}

	for name, tc := range map[string]struct{ text, want string }{
		"a weak key beside a valid one":  {current + weak, "RSA key below 2048"},
		"a secret key block":             {current + string(secretBlock(t, entity)), "secret key material"},
		"a secret key around the block":  {"> -----BEGIN RSA PRIVATE KEY-----\n" + current, "secret key material"},
		"a signature":                    {current + "-----BEGIN PGP SIGNATURE-----\n\nAAAA\n-----END PGP SIGNATURE-----\n", "PGP SIGNATURE"},
		"an open block":                  {current + "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nAAAA\n", "not closed"},
		"text alone":                     {"Download the key from our page.", "no armored block"},
		"an expired key above the bound": {many, "at most 32"},
	} {
		if _, err := ParseArchiveKeys([]byte(tc.text), base, Limits{}); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.want) || errors.As(err, &ended) {
			t.Errorf("%s: %v, want ErrInvalid with %q", name, err, tc.want)
		}
	}
}

func expiredEntity(t *testing.T, uid string) *pgp.Entity {
	t.Helper()
	return newEntity(t, uid, base.Add(-4*365*24*time.Hour), func(c *packet.Config) { c.KeyLifetimeSecs = 365 * 24 * 3600 })
}

func userIDs(certs []Certificate) []string {
	out := make([]string, 0, len(certs))
	for _, c := range certs {
		out = append(out, c.UserID)
	}
	return out
}

// TestR_DEB_020_AKeyWhoseSigningSubkeyHasEndedCountsAsExpired: a save asks for a key that can verify a signature now, as a fetch does
// (Q-RPM-1872): a certificate whose primary key only certifies and whose signing subkey has expired or is revoked verifies nothing, is
// refused as expired on its own and passed over beside a valid key; with a second signing subkey that is valid it is taken, a weak subkey
// that has expired aside. A certificate that never had a signing key still "cannot sign". Keys made by the test, milliseconds.
func TestR_DEB_020_AKeyWhoseSigningSubkeyHasEndedCountsAsExpired(t *testing.T) {
	created := base.Add(-400 * 24 * time.Hour)
	at := func() time.Time { return created }
	// certifier has a primary key that does not sign, and the signing subkeys the configurations make.
	certifier := func(uid string, subs ...*packet.Config) *pgp.Entity {
		e := newEntity(t, uid, created, nil)
		e.Identities[uid].SelfSignature.FlagSign = false
		rebind(t, e, created)
		for _, c := range subs {
			if err := e.AddSigningSubkey(c); err != nil {
				t.Fatal(err)
			}
		}
		return e
	}
	lasting := func(days uint32) *packet.Config {
		return &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA, DefaultHash: crypto.SHA512, Time: at, KeyLifetimeSecs: days * 24 * 3600}
	}
	weak := &packet.Config{Algorithm: packet.PubKeyAlgoRSA, RSABits: 1536, DefaultHash: crypto.SHA512, Time: at, KeyLifetimeSecs: 365 * 24 * 3600}
	expired := certifier("subkey expired", lasting(365))
	revoked := certifier("subkey revoked", lasting(0))
	if err := revoked.RevokeSubkey(&revoked.Subkeys[len(revoked.Subkeys)-1], packet.KeySuperseded, "", &packet.Config{Time: at}); err != nil {
		t.Fatal(err)
	}
	current := publicBlock(t, newEntity(t, "current", created, nil))

	for _, e := range []*pgp.Entity{expired, revoked} {
		text := publicBlock(t, e)
		stored, err := ParseStoredArchiveKeys(text, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		uid := stored[0].UserID
		// What the fetch says of a signature the subkey made while it was valid.
		signed := created.Add(24 * time.Hour)
		var doc bytes.Buffer
		w, err := clearsign.Encode(&doc, e.Subkeys[len(e.Subkeys)-1].PrivateKey, &packet.Config{DefaultHash: crypto.SHA512, Time: func() time.Time { return signed }})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(release))
		_ = w.Close()
		if _, _, err := VerifyClear(doc.Bytes(), stored, base, Limits{}); !errors.Is(err, ErrVerify) {
			t.Fatalf("%s: the fetch takes its signature (%v); the save's rule would differ", uid, err)
		}
		var ended *ExpiredKeysError
		if _, err := ParseArchiveKeys(text, base, Limits{}); !errors.As(err, &ended) || !slices.Equal(ended.Names, []string{uid}) {
			t.Errorf("%s alone: %v, want it refused as expired", uid, err)
		}
		if got, err := ParseArchiveKeys(append(append([]byte{}, text...), current...), base, Limits{}); err != nil || len(got) != 2 {
			t.Errorf("%s beside a valid key: %d keys, %v; want both kept", uid, len(got), err)
		}
	}
	for name, e := range map[string]*pgp.Entity{
		"a valid signing subkey beside an expired one":      certifier("rolled", lasting(365), lasting(0)),
		"a valid signing subkey beside an expired weak one": certifier("grown", weak, lasting(0)),
	} {
		if _, err := ParseArchiveKeys(publicBlock(t, e), base, Limits{}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ParseArchiveKeys(publicBlock(t, certifier("no signer")), base, Limits{}); err == nil || !strings.Contains(err.Error(), "cannot sign") {
		t.Errorf("a key without a signing key: %v, want cannot sign", err)
	}
}
