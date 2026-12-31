package anchors

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bounds of the material (R-SIG-015). The trusted root's bound is the save's alone and half of what the row's check holds, because
// PostgreSQL's text of a jsonb has a blank after every colon and comma (Q-SIG-66880); stored material is read in that text.
const (
	maxCABytes          = 64 << 10
	maxCACertificates   = 16
	maxOpenPGPBytes     = 256 << 10
	maxOpenPGPCerts     = 32
	maxPublicKeys       = 32
	maxPublicKeyPEM     = 16 << 10
	maxTrustedRootBytes = 512 << 10
	maxPatternLength    = 512
	maxIdentityLength   = 1024
	maxSANPatterns      = 16
	maxSubjectValue     = 256
)

// MemberOf is the member of [Material] of a kind, as its JSON names it: the first segment of every pointer of a refusal.
func MemberOf(kind string) string {
	switch kind {
	case KindCA:
		return "ca"
	case KindOpenPGP:
		return "openpgp"
	case KindPublicKey:
		return "publicKey"
	}
	return "sigstore"
}

// checking is one check of material: at save (now set, the checks of the time of saving applied) or of stored material (now zero).
type checking struct {
	now    time.Time
	atSave bool
}

func validate(kind string, m Material, now time.Time) (*Parsed, error) {
	p, err := check(kind, m, checking{now: now, atSave: true})
	if err != nil {
		return nil, err
	}
	if err := refuseNUL(m); err != nil {
		return nil, err
	}
	return p, nil
}

func parse(kind string, m Material) (*Parsed, error) {
	return check(kind, m, checking{})
}

// check applies the checks of R-SIG-015 in their order: the kind, no secret anywhere in the material, exactly the kind's member, then the
// kind's own checks.
func check(kind string, m Material, c checking) (*Parsed, error) {
	if !KindValid(kind) {
		return nil, refuseField(errs.NotOneOf("/kind", KindCA, KindOpenPGP, KindPublicKey, KindSigstore))
	}
	if err := scanSecrets(m); err != nil {
		return nil, err
	}
	if err := onlyMember(kind, m); err != nil {
		return nil, err
	}
	switch kind {
	case KindCA:
		return checkCA(m.CA, c)
	case KindOpenPGP:
		return checkOpenPGP(m.OpenPGP, c)
	case KindPublicKey:
		return checkPublicKeys(m.PublicKey)
	default:
		return checkSigstore(m.Sigstore, c)
	}
}

// onlyMember refuses material whose kind's member is missing or that sets the member of another kind.
func onlyMember(kind string, m Material) error {
	set := map[string]bool{
		KindCA:        m.CA != nil,
		KindOpenPGP:   m.OpenPGP != nil,
		KindPublicKey: m.PublicKey != nil,
		KindSigstore:  m.Sigstore != nil,
	}
	for _, k := range []string{KindCA, KindOpenPGP, KindPublicKey, KindSigstore} {
		if k != kind && set[k] {
			return refuse("/"+MemberOf(k), errs.ReasonNotForKind, "only the member of the kind "+kind+" may be set")
		}
	}
	if !set[kind] {
		return refuseField(errs.Required("/"+MemberOf(kind), "the material of the kind "+kind+" is missing"))
	}
	return nil
}

// privateBlock matches the first line of a PEM block of a private key of any type (PKCS#1, PKCS#8, SEC 1, OpenSSH, encrypted) and of an
// armored OpenPGP secret key.
var privateBlock = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY[A-Z ]*-----`)

// field is one text of the material with its JSON pointer.
type field struct {
	pointer string
	text    string
}

// fields lists every text the material carries, of every member, so that a secret is found wherever it was put.
func fields(m Material) []field {
	var out []field
	if ca := m.CA; ca != nil {
		out = append(out, field{"/ca/certificates", ca.Certificates}, field{"/ca/use", ca.Use})
		for k, v := range ca.Subject {
			out = append(out, field{"/ca/subject/" + k, k + v})
		}
		for i, p := range ca.SubjectAltNames {
			out = append(out, field{fmt.Sprintf("/ca/subjectAltNames/%d", i), p})
		}
	}
	if pgp := m.OpenPGP; pgp != nil {
		out = append(out, field{"/openpgp/keys", pgp.Keys})
	}
	if pk := m.PublicKey; pk != nil {
		for i, k := range pk.Keys {
			out = append(out, field{fmt.Sprintf("/publicKey/keys/%d/pem", i), k.PEM}, field{fmt.Sprintf("/publicKey/keys/%d/keyid", i), k.KeyID})
		}
	}
	if s := m.Sigstore; s != nil {
		out = append(out, field{"/sigstore/issuer", s.Issuer}, field{"/sigstore/identity", s.Identity},
			field{"/sigstore/identityPattern", s.IdentityPattern}, field{"/sigstore/trustRoot", s.TrustRoot},
			field{"/sigstore/trustedRoot", string(s.TrustedRoot)})
	}
	return out
}

// scanSecrets refuses material that holds a private key or an OpenPGP secret key in any of its texts (R-SIG-015: an anchor's material
// is public data).
func scanSecrets(m Material) error {
	for _, f := range fields(m) {
		if privateBlock.MatchString(f.text) {
			return secretMaterial(f.pointer, "the material holds a private key; an anchor holds public material only")
		}
	}
	return nil
}

// refuseNUL refuses a text that holds the character U+0000, which a jsonb column does not take.
func refuseNUL(m Material) error {
	for _, f := range fields(m) {
		if strings.ContainsRune(f.text, 0) {
			return refuse(f.pointer, errs.ReasonPlainText, "the text holds the character U+0000")
		}
	}
	if m.Sigstore != nil && jsonHoldsNUL(m.Sigstore.TrustedRoot) {
		return refuse("/sigstore/trustedRoot", errs.ReasonPlainText, "a text of the trusted root holds the character U+0000")
	}
	return nil
}

// jsonHoldsNUL reports whether a string of a JSON document that parsed holds U+0000, which JSON writes as an escape only.
func jsonHoldsNUL(doc json.RawMessage) bool {
	if !bytes.Contains(doc, []byte(`\u0000`)) {
		return false
	}
	for dec := json.NewDecoder(bytes.NewReader(doc)); ; {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		if s, ok := tok.(string); ok && strings.ContainsRune(s, 0) {
			return true
		}
	}
}

// refuse is a refusal of the code invalid_value with its reason and the detail in plain words.
func refuse(pointer string, reason errs.Reason, detail string) *Invalid {
	return refuseField(errs.InvalidValue(pointer, reason, detail))
}

// refuseField is a refusal of any field code (R-API-009).
func refuseField(f errs.FieldError) *Invalid {
	return &Invalid{Field: f}
}

// secretMaterial is the refusal of material that holds secret key material.
func secretMaterial(pointer, detail string) *Invalid {
	return refuse(pointer, errs.ReasonSecretMaterial, detail)
}

// anchored compiles an RE2 pattern so that it matches the whole value.
func anchored(pattern string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(`^(?:` + pattern + `)$`)
	if err != nil {
		return nil, fmt.Errorf("compile pattern: %w", err)
	}
	return re, nil
}

// sha256Hex is the lower-case hex SHA-256 of b.
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
