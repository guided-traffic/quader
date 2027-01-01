package store

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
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

// TestR_SIG_006_TheSourceOfUpstreamKeysNamesEveryPlaceTheyAreReadFrom: what a check read its upstream keys from is the same whatever the
// order of the rows, and another one where a remote, its setting or a stored document differs. Microseconds.
func TestR_SIG_006_TheSourceOfUpstreamKeysNamesEveryPlaceTheyAreReadFrom(t *testing.T) {
	rows := func() []q.SignatureUpstreamKeysRow {
		return []q.SignatureUpstreamKeysRow{{RepoID: 1, OpenpgpKeys: "a"}, {RepoID: 2, VsxKeyBlob: []byte{1}, VsxKeyID: "k"}, {RepoID: 2, VsxKeyBlob: []byte{2}, VsxKeyID: "l"}}
	}
	want := keysSource(rows())
	turned := rows()
	slices.Reverse(turned)
	if keysSource(turned) != want {
		t.Error("the order of the rows changes the source")
	}
	for name, change := range map[string]func(r []q.SignatureUpstreamKeysRow){
		"another remote":           func(r []q.SignatureUpstreamKeysRow) { r[0].RepoID = 3 },
		"OpenPGP keys":             func(r []q.SignatureUpstreamKeysRow) { r[0].OpenpgpKeys = "b" },
		"PEM keys":                 func(r []q.SignatureUpstreamKeysRow) { r[0].OpenpgpKeys, r[0].PemKeys = "", "a" },
		"npm keys document":        func(r []q.SignatureUpstreamKeysRow) { r[0].NpmKeysBlob = []byte{1} },
		"Terraform answer":         func(r []q.SignatureUpstreamKeysRow) { r[0].TerraformAnswerBlob = []byte{1} },
		"VS Code extension key":    func(r []q.SignatureUpstreamKeysRow) { r[1].VsxKeyBlob = []byte{3} },
		"VS Code extension key ID": func(r []q.SignatureUpstreamKeysRow) { r[1].VsxKeyID = "m" },
	} {
		r := rows()
		change(r)
		if keysSource(r) == want {
			t.Errorf("%s: the source stays the same", name)
		}
	}
	if keysSource(nil) != (KeysSource{}) || want == (KeysSource{}) {
		t.Error("the zero source is the one of no remote, and of nothing else")
	}
}
