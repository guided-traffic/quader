package anchors

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// tsaCert is a certificate of a generated timestamp authority, with its key.
type tsaCert struct {
	der []byte
	c   *x509.Certificate
	key *ecdsa.PrivateKey
}

// tsaIssue makes a certificate of name for key (a new one when nil), signed by parent, or by itself when parent is nil.
func tsaIssue(t *testing.T, name string, ca bool, key *ecdsa.PrivateKey, parent *tsaCert) *tsaCert {
	t.Helper()
	if key == nil {
		key = p256(t)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: name}, NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0),
		BasicConstraintsValid: true, IsCA: ca, KeyUsage: x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping},
	}
	if !ca {
		tmpl.KeyUsage = x509.KeyUsageDigitalSignature
	}
	signer, by := tmpl, crypto.Signer(key)
	if parent != nil {
		signer, by = parent.c, parent.key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signer, key.Public(), by)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &tsaCert{der: der, c: c, key: key}
}

// tsaEntry is an entry of timestampAuthorities: the chain, the leaf first, valid from start to end (no end when zero).
func tsaEntry(start, end time.Time, chain ...*tsaCert) map[string]any {
	certs := []any{}
	for _, c := range chain {
		certs = append(certs, map[string]any{"rawBytes": c.der})
	}
	validFor := map[string]any{"start": start.Format(time.RFC3339)}
	if !end.IsZero() {
		validFor["end"] = end.Format(time.RFC3339)
	}
	return map[string]any{"uri": "https://tsa.example.test", "certChain": map[string]any{"certificates": certs}, "validFor": validFor}
}

// rootWith is a trusted_root.json with the given timestamp authorities.
func rootWith(t *testing.T, authorities ...map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"mediaType": "application/vnd.dev.sigstore.trustedroot+json;version=0.1", "timestampAuthorities": authorities,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_SIG_015_AnOwnRootDoesNotContradictThePublicTimestampAuthority: an own trust root that names the public root's timestamp authority
// is saved only when what the authority signs verifies against it too: the public entry repeated, or the authority's issuer certified by
// another root, passes; the authority's certificate under a root that did not issue it, without a root, or for a shorter time is refused at
// the trusted root. A root that names another authority passes, and the public root the release ships agrees with itself. Unit,
// milliseconds, generated certificates and the shipped trusted_root.json.
func TestR_SIG_015_AnOwnRootDoesNotContradictThePublicTimestampAuthority(t *testing.T) {
	pubRoot := tsaIssue(t, "Public root", true, nil, nil)
	issuer := tsaIssue(t, "Public issuer", true, nil, pubRoot)
	leaf := tsaIssue(t, "Public authority", false, nil, issuer)
	other := tsaIssue(t, "Other root", true, nil, nil)
	crossed := tsaIssue(t, "Public issuer", true, issuer.key, other)
	private := tsaIssue(t, "Private authority", false, nil, other)
	start, open := now.AddDate(0, -6, 0), time.Time{}
	public := rootWith(t, tsaEntry(start, open, leaf, issuer, pubRoot))

	for name, tc := range map[string]struct {
		own     []byte
		refused bool
	}{
		"the public entry repeated":                     {public, false},
		"another authority":                             {rootWith(t, tsaEntry(start, open, private, other)), false},
		"no authority":                                  {rootWith(t), false},
		"the issuer certified by another root":          {rootWith(t, tsaEntry(start, open, leaf, crossed, other)), false},
		"the public entry beside a wrong one":           {rootWith(t, tsaEntry(start, open, leaf, other), tsaEntry(start, open, leaf, issuer, pubRoot)), false},
		"the authority under another chain":             {rootWith(t, tsaEntry(start, open, leaf, other)), true},
		"the authority without a chain":                 {rootWith(t, tsaEntry(start, open, leaf)), true},
		"its issuer under a root that did not issue it": {rootWith(t, tsaEntry(start, open, issuer, other)), true},
		"the authority from a later day":                {rootWith(t, tsaEntry(now, open, leaf, issuer, pubRoot)), true},
		"the authority until an earlier day":            {rootWith(t, tsaEntry(start, now, leaf, issuer, pubRoot)), true},
	} {
		t.Run(name, func(t *testing.T) {
			m := Material{Sigstore: &SigstoreMaterial{Issuer: "https://issuer.example.test", Identity: "ci", TrustRoot: TrustRootOwn, TrustedRoot: tc.own}}
			err := AgreesWithPublicRoot(KindSigstore, m, public)
			if tc.refused {
				wantInvalid(t, err, errs.ReasonTrustedRoot.String(), "/sigstore/trustedRoot")
			} else if err != nil {
				t.Fatalf("refused: %v", err)
			}
		})
	}

	shipped, err := os.ReadFile("../shipped/data/targets/trusted_root.json")
	if err != nil {
		t.Fatal(err)
	}
	own := Material{Sigstore: &SigstoreMaterial{TrustRoot: TrustRootOwn, TrustedRoot: shipped}}
	if err := AgreesWithPublicRoot(KindSigstore, own, shipped); err != nil {
		t.Fatalf("the shipped public root against itself: %v", err)
	}
	if err := AgreesWithPublicRoot(KindSigstore, Material{Sigstore: &SigstoreMaterial{TrustRoot: TrustRootPublic}}, public); err != nil {
		t.Fatalf("the trust root public: %v", err)
	}
}
