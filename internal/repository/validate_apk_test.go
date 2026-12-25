package repository

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

func apkDoc(class Class, member string) *Document {
	d := &Document{Class: class, Format: apkFormat}
	if member != "" {
		d.APK = json.RawMessage(member)
	}
	return d
}

// TestR_APK_016_ARemotesKeysAreRequiredCheckedAndListed: an apk remote without upstream keys, with keys that do not parse, with
// a private key or with a key too weak to trust (the reason weak_key) is refused at /apk/upstreamKeys; valid keys are listed read-only with their algorithm, size and key id, and a list a
// client writes back is dropped and derived again. A local repository's member is not checked. One P-256 key made for the test.
func TestR_APK_016_ARemotesKeysAreRequiredCheckedAndListed(t *testing.T) {
	key := testPEMKey(t)
	keys, _ := json.Marshal(key)
	entry := catalog.Entry{ID: apkFormat}
	short, err := rsa.GenerateKey(rand.Reader, 1024) //nolint:gosec // G403: the short key the check refuses
	if err != nil {
		t.Fatal(err)
	}
	weak, _ := json.Marshal(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&short.PublicKey)})))
	for name, c := range map[string]struct{ member, code string }{
		"no member":     {"", errs.FieldRequired.String()},
		"no keys":       {`{"upstreamKeys":""}`, errs.FieldRequired.String()},
		"no key":        {`{"upstreamKeys":"not a key"}`, errs.ReasonPublicKey.String()},
		"a private key": {`{"upstreamKeys":"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"}`, errs.ReasonPublicKey.String()},
		"a weak key":    {`{"upstreamKeys":` + string(weak) + `}`, errs.ReasonWeakKey.String()},
	} {
		v := &validation{}
		validateAPK(v, entry, apkDoc(Remote, c.member))
		if len(v.fields) != 1 || v.fields[0].Pointer != apkKeysPointer || v.fields[0].Rule() != c.code {
			t.Errorf("%s: %+v", name, v.fields)
		}
	}

	d := apkDoc(Remote, `{"upstreamKeys":`+string(keys)+`,"upstreamKeyList":[{"algorithm":"RSA","bits":1,"keyId":"x"}]}`)
	stripAPKReadOnly(entry, d)
	v := &validation{}
	validateAPK(v, entry, d)
	var got struct {
		List []apkListedKey `json:"upstreamKeyList"`
	}
	if err := json.Unmarshal(d.APK, &got); err != nil || len(v.fields) != 0 || len(got.List) != 1 ||
		got.List[0].Algorithm != "ECDSA P-256" || got.List[0].Bits != 256 || len(got.List[0].KeyID) != 32 {
		t.Fatalf("valid keys: %+v, %s", v.fields, d.APK)
	}

	v = &validation{}
	validateAPK(v, entry, apkDoc(Local, `{"upstreamKeys":"not a key"}`))
	if len(v.fields) != 0 {
		t.Fatalf("a local repository: %+v", v.fields)
	}
}
