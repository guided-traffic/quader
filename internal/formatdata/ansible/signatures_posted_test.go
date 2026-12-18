package ansible

import (
	"crypto"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_SIG_031_APostedSignatureWithoutAFingerprintIsRefused: a posted signature that names its key by the key ID alone, a version 3
// packet or a version 4 packet without the issuer fingerprint subpacket, is refused with signature_invalid before anything is stored, for
// the signature is served and removed by its key's fingerprint (signatures.md R-SIG-031). Unit, milliseconds, packets of half a kilobyte
// the test signs with the RSA fixture key.
func TestR_SIG_031_APostedSignatureWithoutAFingerprintIsRefused(t *testing.T) {
	manifest := []byte(`{"collection_info":{"namespace":"acme","name":"tools","version":"1.0.0"}}`)
	at := openpgptest.RSACreated.Add(time.Hour)
	for name, sig := range map[string][]byte{
		"version 3":                       openpgptest.SignV3(t, manifest, packet.SigTypeBinary, crypto.SHA256, at),
		"version 4 with the key ID alone": openpgptest.SignV4KeyID(t, manifest, at),
	} {
		_, err := postedFacts(string(openpgptest.ArmorSignature(t, sig)))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeSignatureInvalid || !strings.Contains(e.Detail, "names no issuer fingerprint") {
			t.Errorf("%s: %v, want signature_invalid for a signature without a fingerprint", name, err)
		}
	}
}
