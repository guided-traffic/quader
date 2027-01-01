package anchors

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/signatures"
)

// checkSigstore checks a Sigstore identity anchor's material (R-SIG-015, Q-SIG-27): the issuer an HTTPS URL (any issuer, "", only in
// stored material: the shipped sigstore-public is the one anchor that uses it), exactly one of the identity and its pattern, and the
// trust root public or an own trusted_root.json that parses and holds a certificate authority and a log or a timestamp authority.
func checkSigstore(m *SigstoreMaterial, c checking) (*Parsed, error) {
	if err := sigstoreIssuer(m.Issuer, c); err != nil {
		return nil, err
	}
	out := &ParsedSigstore{Issuer: m.Issuer, Identity: m.Identity}
	var err error
	if out.Pattern, err = sigstoreIdentity(m); err != nil {
		return nil, err
	}
	if err := sigstoreTrustRoot(m, c); err != nil {
		return nil, err
	}
	issuer := m.Issuer
	if issuer == "" {
		issuer = "any issuer"
	}
	identity := m.Identity
	if identity == "" {
		identity = m.IdentityPattern
	}
	describes := []Fingerprint{{Kind: "sigstore", Value: m.TrustRoot, Subject: issuer + " " + identity}}
	if m.TrustRoot == TrustRootOwn {
		doc, err := OneSpelling(m.TrustedRoot)
		if err != nil {
			return nil, refuse("/sigstore/trustedRoot", errs.ReasonTrustedRoot, "the trusted root is no JSON document: "+err.Error())
		}
		out.TrustedRoot = append([]byte(nil), m.TrustedRoot...)
		describes = append(describes, Fingerprint{Kind: "sha256", Value: sha256Hex(doc), Subject: "trusted_root.json"})
	}
	return &Parsed{Sigstore: out, Describes: describes}, nil
}

// OneSpelling is a JSON document without insignificant blanks and with the members of its objects by name: two documents of one value are
// equal in it. PostgreSQL's jsonb spells a stored document its own way, so a fingerprint or a comparison of bytes needs it.
func OneSpelling(doc json.RawMessage) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// sigstoreIssuer checks the issuer: an absolute HTTPS URL with a host, of at most the bytes a block's issuer has, so that every identity
// an anchor with an issuer trusts can be blocked (Q-SIG-125110); "" (any issuer) is refused on save.
func sigstoreIssuer(issuer string, c checking) error {
	const ptr = "/sigstore/issuer"
	if issuer == "" {
		if c.atSave {
			return refuseField(errs.Required(ptr, "the issuer is needed: an HTTPS URL"))
		}
		return nil
	}
	u, err := url.Parse(issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return refuse(ptr, errs.ReasonHTTPS, "the issuer is an HTTPS URL")
	}
	if len(issuer) > signatures.MaxBlockIssuer {
		return refuseField(errs.AtMost(ptr, signatures.MaxBlockIssuer, errs.UnitBytes))
	}
	return nil
}

// sigstoreIdentity checks that exactly one of the identity and its pattern is set and compiles the pattern, anchored; nil for an exact
// identity.
func sigstoreIdentity(m *SigstoreMaterial) (*regexp.Regexp, error) {
	switch {
	case m.Identity != "" && m.IdentityPattern != "":
		return nil, refuse("/sigstore/identityPattern", errs.ReasonOneOfTwo, "the identity is an exact value or a pattern, not both")
	case m.Identity == "" && m.IdentityPattern == "":
		return nil, refuseField(errs.Required("/sigstore/identity", "the identity is needed: an exact value or a pattern"))
	case m.Identity != "":
		if len(m.Identity) > maxIdentityLength {
			return nil, refuseField(errs.AtMost("/sigstore/identity", maxIdentityLength, errs.UnitCharacters))
		}
		return nil, nil
	}
	if len(m.IdentityPattern) > maxPatternLength {
		return nil, refuseField(errs.AtMost("/sigstore/identityPattern", maxPatternLength, errs.UnitCharacters))
	}
	re, err := anchored(m.IdentityPattern)
	if err != nil {
		return nil, refuse("/sigstore/identityPattern", errs.ReasonRegexp, "the pattern is no RE2 pattern: "+err.Error())
	}
	return re, nil
}

// sigstoreTrustRoot checks the trust root: public without a document, or own with a trusted_root.json that sigstore-go reads, that holds
// at least one certificate authority and at least one transparency log or timestamp authority, and whose RSA keys have at most 8192 bits.
// At save the document has at most 512 KiB; a stored one is bounded by its row, whose text of it is longer.
func sigstoreTrustRoot(m *SigstoreMaterial, c checking) error {
	const ptr = "/sigstore/trustedRoot"
	switch m.TrustRoot {
	case TrustRootPublic:
		if len(m.TrustedRoot) != 0 {
			return refuse(ptr, errs.ReasonNeedsOther, "a trusted root is given only with the trust root own")
		}
		return nil
	case TrustRootOwn:
	default:
		return refuseField(errs.NotOneOf("/sigstore/trustRoot", "public", "own"))
	}
	if len(m.TrustedRoot) == 0 {
		return refuseField(errs.Required(ptr, "the trust root own needs a private Sigstore's trusted_root.json"))
	}
	if c.atSave && len(m.TrustedRoot) > maxTrustedRootBytes {
		return refuseField(errs.AtMost(ptr, maxTrustedRootBytes, errs.UnitBytes))
	}
	tr, err := root.NewTrustedRootFromJSON(m.TrustedRoot)
	if err != nil {
		return refuse(ptr, errs.ReasonTrustedRoot, "the trusted root does not parse as Sigstore's trusted_root.json: "+err.Error())
	}
	if len(tr.FulcioCertificateAuthorities()) == 0 {
		return refuse(ptr, errs.ReasonTrustedRoot, "the trusted root holds no certificate authority")
	}
	if len(tr.RekorLogs()) == 0 && len(tr.TimestampingAuthorities()) == 0 {
		return refuse(ptr, errs.ReasonTrustedRoot, "the trusted root holds neither a transparency log nor a timestamp authority")
	}
	if err := rootKeysFit(tr); err != nil {
		return err
	}
	return logIDsMatch(tr)
}

// rootKeysFit refuses a trusted root with an RSA key above maxRSABits: of a certificate of its authorities or of a log. What else a key is
// stays sigstore-go's to judge, which reads the document.
func rootKeysFit(tr *root.TrustedRoot) error {
	fits := func(name string, pub any) error {
		if k, ok := pub.(*rsa.PublicKey); ok && k.N.BitLen() > maxRSABits {
			return refuse("/sigstore/trustedRoot", errs.ReasonTrustedRoot, fmt.Sprintf("%s has an RSA key of %d bits, above %d", name, k.N.BitLen(), maxRSABits))
		}
		return nil
	}
	for _, c := range rootCertificates(tr) {
		if err := fits("the certificate "+c.Subject.String(), c.PublicKey); err != nil {
			return err
		}
	}
	for _, logs := range []map[string]*root.TransparencyLog{tr.RekorLogs(), tr.CTLogs()} {
		for _, l := range logs {
			if err := fits("the log "+l.BaseURL, l.PublicKey); err != nil {
				return err
			}
		}
	}
	return nil
}

// rootCertificates are the certificates of a trusted root's certificate authorities and timestamp authorities.
func rootCertificates(tr *root.TrustedRoot) []*x509.Certificate {
	var out []*x509.Certificate
	for _, a := range tr.FulcioCertificateAuthorities() {
		if f, ok := a.(*root.FulcioCertificateAuthority); ok {
			out = append(append(out, f.Root), f.Intermediates...)
		}
	}
	for _, a := range authoritiesOf(tr) {
		out = append(append(out, a.Root, a.Leaf), a.Intermediates...)
	}
	return slices.DeleteFunc(out, func(c *x509.Certificate) bool { return c == nil })
}

// logIDsMatch refuses a trusted root with a transparency log or a certificate transparency log whose ID its key does not make: the
// SHA-256 of the key's SubjectPublicKeyInfo (RFC 6962 3.2, Sigstore's TransparencyLogInstance.log_id), or for an Ed25519 log of signed
// notes (Rekor v2) the SHA-256 of the origin (the base URL's host), a newline, the byte 1 and the key (C2SP signed-note key ID; both
// verified against the public root the release ships). sigstore-go does not compare them, and a root that claimed another log's ID, the
// public log's included, with a key of its own would contradict every root that knows that log: no two roots can then disagree about one.
func logIDsMatch(tr *root.TrustedRoot) error {
	const ptr = "/sigstore/trustedRoot"
	for _, logs := range []map[string]*root.TransparencyLog{tr.RekorLogs(), tr.CTLogs()} {
		for _, l := range logs {
			der, err := x509.MarshalPKIXPublicKey(l.PublicKey)
			if err != nil {
				return refuse(ptr, errs.ReasonTrustedRoot, "the key of the log "+l.BaseURL+" cannot be encoded: "+err.Error())
			}
			if sum := sha256.Sum256(der); bytes.Equal(sum[:], l.ID) || noteKeyID(l, l.ID) {
				continue
			}
			return refuse(ptr, errs.ReasonTrustedRoot, "the log "+l.BaseURL+" has an ID that its public key does not make")
		}
	}
	return nil
}

// noteKeyID reports whether id is the signed-note key ID of an Ed25519 log: SHA-256(origin || "\n" || 0x01 || key).
func noteKeyID(l *root.TransparencyLog, id []byte) bool {
	key, ok := l.PublicKey.(ed25519.PublicKey)
	if !ok {
		return false
	}
	u, err := url.Parse(l.BaseURL)
	if err != nil || u.Host == "" {
		return false
	}
	h := sha256.New()
	h.Write([]byte(u.Host + "\n\x01"))
	h.Write(key)
	return bytes.Equal(h.Sum(nil), id)
}
