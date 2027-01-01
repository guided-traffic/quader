package repository

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_RPM_017_ARemotesUpstreamKeysAreCheckedOnSave: rpm.upstreamKeys passes the checks of deb.upstreamKeys when the document is written
// (R-DEB-020): a text that is no key and more than 32 keys answer invalid_value at the member with the reason public_key, a key too weak
// to trust weak_key, a file whose every key has expired expired, its detail naming the key by its user ID before its fingerprint; valid keys and none are
// taken, and a local repository is told that the member is a remote's. Unit, about 10 ms, keys of 1 KB made by the test and two public ones of the tree.
func TestR_RPM_017_ARemotesUpstreamKeysAreCheckedOnSave(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	check := rpmValidation(t)
	keys := func(text string) string {
		raw, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return `,"rpm":{"upstreamKeys":` + string(raw) + `}`
	}
	a, _ := generated(t)
	b, _ := generated(t)
	var many strings.Builder
	for range 33 {
		k, _ := generated(t)
		many.WriteString(k)
	}
	for name, member := range map[string]string{"two keys": keys(a + b), "an empty text": keys(" \n"), "null": `,"rpm":{"upstreamKeys":null}`, "no member": ""} {
		if v := check("remote", member); len(v.fields) != 0 {
			t.Errorf("%s: refused: %+v", name, v.fields)
		}
	}
	for name, c := range map[string]struct {
		text, detail string
		reason       errs.Reason
	}{
		"a text that is no key": {"not a key", "no armored block", errs.ReasonPublicKey},
		"more than 32 keys":     {many.String(), "33 keys, at most 32", errs.ReasonPublicKey},
		// Leap 15.6's own key file, which openSUSE signed for a time that has passed.
		"a key that expired": {
			read("../formats/rpm/keys/testdata/leap-15.6-repomd.xml.key"),
			`"openSUSE Project Signing Key <opensuse@opensuse.org>" (AD485664E901B867051AB15F35A2F86E29B700A4) has expired. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry. For an archive that no longer changes, switch on "Accept signatures of expired keys" (rpm.acceptExpiredKeys) in the advanced settings.`, errs.ReasonExpired,
		},
		"a key too weak to trust": {a + read("../openpgp/testdata/dsa1024.asc"), "(6AC3ABD8416BF364C5C484901788FD3BCF9A3DAF) has a DSA key below 2048 bits", errs.ReasonWeakKey},
	} {
		v := check("remote", keys(c.text))
		if len(v.fields) != 1 || v.fields[0].Pointer != "/rpm/upstreamKeys" || v.fields[0].Code != errs.FieldInvalid || v.fields[0].Reason != c.reason ||
			!strings.Contains(v.fields[0].Detail, c.detail) || strings.HasPrefix(v.fields[0].Detail, "openpgp:") {
			t.Errorf("%s: %+v, want the reason %s and a detail with %q", name, v.fields, c.reason, c.detail)
		}
	}
	if v := check("local", keys("not a key")); len(v.fields) != 1 || v.fields[0].Reason != errs.ReasonNotForKind {
		t.Errorf("a local repository: %+v, want the member refused for its class alone", v.fields)
	}
}

// rpmValidation checks a repository of a catalog whose RPM format has the product's settings schema, as a create does.
func rpmValidation(t *testing.T) func(class, member string) *validation {
	t.Helper()
	schema, err := os.ReadFile("../formats/rpm/settings.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	cat := testCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: rpmFormat, Classes: []Class{Local, Remote, Virtual}, Layout: rpmFormat, ProtocolBasePath: "/api/rpm/{project}/{key}/", PatternSubject: SubjectPath,
		SettingsSchema: schema,
	}})
	return func(class, member string) *validation {
		body := `{"key":"vendor","class":"` + class + `","format":"rpm"` + member
		if class == "remote" {
			body += `,"remote":{"url":"https://rpm.example.com/"}`
		}
		d, err := DecodeDocument([]byte(body + "}"))
		if err != nil {
			t.Fatal(err)
		}
		_, v := validate(cat, &d, true)
		return v
	}
}

// TestR_RPM_027_ADistributionOutsideTheListIsRefused (Q-RPM-85340): a local and a remote repository name one of the distributions whose
// advisories Quader imports, or none; a virtual one has no such setting.
func TestR_RPM_027_ADistributionOutsideTheListIsRefused(t *testing.T) {
	check := rpmValidation(t)
	for _, c := range []struct {
		class, value string
		refused      errs.FieldCode
	}{
		{"local", `"rocky"`, errs.FieldCode{}},
		{"remote", `"alma"`, errs.FieldCode{}},
		{"remote", `"opensuse"`, errs.FieldCode{}},
		{"local", `null`, errs.FieldCode{}},
		{"local", `"debian"`, errs.FieldNotOneOf},
		{"remote", `"Rocky"`, errs.FieldNotOneOf},
		{"virtual", `"rocky"`, errs.FieldInvalid},
	} {
		v := check(c.class, `,"rpm":{"distribution":`+c.value+`}`)
		if c.refused == (errs.FieldCode{}) && len(v.fields) == 0 {
			continue
		}
		if len(v.fields) != 1 || v.fields[0].Pointer != "/rpm/distribution" || v.fields[0].Code != c.refused {
			t.Errorf("%s with %s: %+v, want %v", c.class, c.value, v.fields, c.refused)
		}
	}
}
