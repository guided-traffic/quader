package repokeys

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

// KindOpenPGP is the name of the OpenPGP kind.
const KindOpenPGP = "openpgp"

func init() { registerKind(openPGP{}) }

// openPGP is the kind of internal/openpgp (R-REPO-080, Debian's rules of Q-DEB-10): a generated key is a version 4 key of algorithm 22
// (EdDSALegacy over Ed25519) whose binding self-signature carries its creation time (Q-DEB-40); an import is EdDSALegacy or RSA of at
// least 3072 bits under the module's rules; the public block is one armoured block of certificates.
type openPGP struct{}

var openPGPFingerprint = regexp.MustCompile(`^[0-9A-F]{40}$`)

func (openPGP) Name() string { return KindOpenPGP }

func (openPGP) ValidFingerprint(text string) bool { return openPGPFingerprint.MatchString(text) }

func (openPGP) Generate(owner Owner, created, now time.Time) (Material, error) {
	secret, _, _, err := openpgp.Generate("quader "+owner.Ref(), created)
	if err != nil {
		return Material{}, err
	}
	defer clear(secret)
	key, err := openpgp.ParseSecret(secret, nil, now, openpgp.Limits{})
	if err != nil {
		return Material{}, err
	}
	return openPGPMaterial(key)
}

func (openPGP) Import(_ Owner, armored, passphrase []byte, now time.Time) (Material, error) {
	key, err := openpgp.ParseSecret(armored, passphrase, now, openpgp.Limits{})
	if err != nil {
		if errors.Is(err, openpgp.ErrInvalid) || errors.Is(err, openpgp.ErrUnsupportedKey) {
			return Material{}, fmt.Errorf("%w: %w", ErrRefused, err)
		}
		return Material{}, err
	}
	return openPGPMaterial(key)
}

func openPGPMaterial(key *openpgp.Key) (Material, error) {
	secret, err := key.SecretArmored()
	if err != nil {
		return Material{}, fmt.Errorf("repokeys: serialize the secret key: %w", err)
	}
	return Material{
		Fingerprint: key.Fingerprint, Algorithm: int(key.Algorithm), Bits: key.Bits, Created: key.Created, BoundSince: key.BoundSince,
		Public: string(openpgp.ArmorCertificates(key.Certificate())), Secret: secret,
	}, nil
}

// PublicBlock reads every stored certificate and armours them together, primary first (R-DEB-018, R-RPM-006). They were judged when the key
// was generated or imported, not as a key that verifies a stranger's files.
func (openPGP) PublicBlock(publics []string) ([]byte, error) {
	var certs []openpgp.Certificate
	for _, p := range publics {
		parsed, err := openpgp.ParseOwnCertificates([]byte(p), openpgp.Limits{})
		if err != nil {
			return nil, err
		}
		certs = append(certs, parsed...)
	}
	if len(certs) == 0 {
		return nil, nil
	}
	return openpgp.ArmorCertificates(certs...), nil
}
