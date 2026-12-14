package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_SIG_006_ATerraformDownloadAnswerNamesTheUpstreamsKeys: the integrity check of a Terraform remote's upstream signature reads
// the keys the stored download answer names in signing_keys (Q-SIG-499): each armored key that parses, by its fingerprint; a key that
// does not parse and an answer that is no JSON name none. Microseconds; one RSA public key of a few kilobytes.
func TestR_SIG_006_ATerraformDownloadAnswerNamesTheUpstreamsKeys(t *testing.T) {
	pub := openpgptest.RSAPublicArmored(t)
	doc, err := json.Marshal(map[string]any{"signing_keys": map[string]any{"gpg_public_keys": []map[string]string{
		{"key_id": openpgptest.RSAFingerprint[24:], "ascii_armor": string(pub)},
		{"key_id": "0000000000000000", "ascii_armor": "not a key"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	got := terraformAnswerKeys(doc)
	if len(got) != 1 || !strings.EqualFold(got[0].Fingerprint, openpgptest.RSAFingerprint) {
		t.Fatalf("keys of the answer: %+v, want the one RSA key %s", got, openpgptest.RSAFingerprint)
	}
	if got := terraformAnswerKeys([]byte("<html>")); got != nil {
		t.Errorf("keys of an answer that is no JSON: %+v, want none", got)
	}
}
