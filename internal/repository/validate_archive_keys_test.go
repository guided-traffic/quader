package repository

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/deb/archivekeys"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_RPM_017_R_DEB_020_ARemotesUpstreamKeysAreTakenAsPublished: a remote of either format takes the key file its upstream publishes
// (Q-RPM-1870): an expired key beside the current one and the text around the block refuse nothing, the text is stored as it was pasted
// and read again; a file whose every key has expired answers the reason expired with the keys' user IDs. An update that leaves the keys as
// they are does not check them again, one that changes them checks the new text whole. Unit, about 10 ms, keys of 1 KB made by the test.
func TestR_RPM_017_R_DEB_020_ARemotesUpstreamKeysAreTakenAsPublished(t *testing.T) {
	now := time.Now()
	current := openpgptest.PublicOf(t, "Vendor current", "keys@example.com", now.Add(-48*time.Hour), 0)
	expired := openpgptest.PublicOf(t, "Vendor 2022", "keys@example.com", now.Add(-1000*24*time.Hour), 365*24*time.Hour)
	older := openpgptest.PublicOf(t, "Vendor 2020", "keys@example.com", now.Add(-2000*24*time.Hour), 365*24*time.Hour)
	listing := "pub   4096R/FD431D51 2022-10-22\nuid                  Vendor <keys@example.com>\n\n"

	for _, format := range []string{rpmFormat, debFormat} {
		t.Run(format, func(t *testing.T) {
			s := &Service{cat: archiveCatalog(t, format)}
			doc := func(keys, note string) Document {
				member, err := json.Marshal(map[string]string{"upstreamKeys": keys})
				if err != nil {
					t.Fatal(err)
				}
				d, err := DecodeDocument([]byte(`{"key":"vendor","class":"remote","format":"` + format + `","description":"` + note +
					`","remote":{"url":"https://packages.example.com/"},"` + format + `":` + string(member) + `}`))
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			for name, c := range map[string]struct {
				keys string
				read int
			}{
				"an expired key beside the current one": {expired + current, 2},
				"text around the block":                 {listing + current + "\nCompare the fingerprint.\n", 1},
			} {
				d := doc(c.keys, "")
				if _, v := validate(s.cat, &d, true); len(v.fields) != 0 {
					t.Errorf("%s: refused: %+v", name, v.fields)
				}
				raw := d.RPM
				if format == debFormat {
					raw = d.Deb
				}
				if got := len(upstreamKeyIDs(&d)); got != c.read {
					t.Errorf("%s: %d fingerprints read from the stored text, want %d", name, got, c.read)
				}
				if got := debKeysOf(debMemberMap(raw)); got != strings.TrimSpace(c.keys) {
					t.Errorf("%s: the stored text is not the pasted one", name)
				}
			}

			wantExpired := func(name string, v *validation, names ...string) {
				t.Helper()
				if len(v.fields) != 1 || v.fields[0].Pointer != "/"+format+"/upstreamKeys" || v.fields[0].Code != errs.FieldInvalid ||
					v.fields[0].Reason != errs.ReasonExpired || !slices.Equal(v.fields[0].Names, names) ||
					!strings.HasPrefix(v.fields[0].Detail, "the key") || !strings.Contains(v.fields[0].Detail, "the distribution's current key") ||
					!strings.Contains(v.fields[0].Detail, "("+format+".acceptExpiredKeys)") {
					t.Errorf("%s: %+v, want the reason expired with the names %q", name, v.fields, names)
				}
			}
			d := doc(older+expired, "")
			_, v := validate(s.cat, &d, true)
			wantExpired("a new repository", v, "Vendor 2020 <keys@example.com>", "Vendor 2022 <keys@example.com>")

			// The unsaved connection test runs with expired keys, which its stage Signature names (Q-RPM-1873); any other refusal stays.
			d = doc(older+expired, "")
			d.probeOnly = true
			if _, v := validate(s.cat, &d, false); len(v.fields) != 0 {
				t.Errorf("the connection test of expired keys: refused: %+v", v.fields)
			}
			d = doc("not a key", "")
			d.probeOnly = true
			if _, v := validate(s.cat, &d, false); len(v.fields) != 1 || v.fields[0].Reason != errs.ReasonPublicKey {
				t.Errorf("the connection test of a text that is no key: %+v, want public_key", v.fields)
			}

			// The stored key has expired since it was saved.
			stored := doc(expired, "before")
			if nd, v := s.checkUpdate(stored, doc(expired+"\n", "after")); len(v.fields) != 0 {
				t.Errorf("an update of another setting: refused: %+v", v.fields)
			} else if format == debFormat && !strings.Contains(string(nd.Deb), `"userId":"Vendor 2022 <keys@example.com>"`) &&
				!strings.Contains(string(nd.Deb), `"userId":"Vendor 2022 \u003ckeys@example.com\u003e"`) {
				t.Errorf("an update of another setting: the list of the keys is gone: %s", nd.Deb)
			}
			_, v = s.checkUpdate(stored, doc(expired+older, "before"))
			wantExpired("an update of the keys", v, "Vendor 2022 <keys@example.com>", "Vendor 2020 <keys@example.com>")
			if _, v = s.checkUpdate(stored, doc(expired+current, "before")); len(v.fields) != 0 {
				t.Errorf("the current key added: refused: %+v", v.fields)
			}
		})
	}
}

// TestR_RPM_017_R_DEB_020_ARemoteIsToldToAcceptExpiredKeys: with acceptExpiredKeys a remote of either format takes a file whose every key has
// expired and carries the format's warning; the setting is refused without keys and on a repository of another class, a file that is no key or
// holds only weak keys is refused as ever, and switching the setting off judges the keys again. Unit, milliseconds, keys of 1 KB made by the
// test and one public one of the tree.
func TestR_RPM_017_R_DEB_020_ARemoteIsToldToAcceptExpiredKeys(t *testing.T) {
	now := time.Now()
	expired := openpgptest.PublicOf(t, "Vendor 2022", "keys@example.com", now.Add(-1000*24*time.Hour), 365*24*time.Hour)
	current := openpgptest.PublicOf(t, "Vendor current", "keys@example.com", now.Add(-48*time.Hour), 0)
	weak, err := os.ReadFile("../openpgp/testdata/dsa1024.asc")
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{rpmFormat, debFormat} {
		t.Run(format, func(t *testing.T) {
			s := &Service{cat: archiveCatalog(t, format)}
			doc := func(class Class, keys string, accept bool) Document {
				member := map[string]any{"acceptExpiredKeys": accept}
				if keys != "" {
					member["upstreamKeys"] = keys
				}
				body := map[string]any{"key": "vendor", "class": class, "format": format, format: member}
				if class == Remote {
					body["remote"] = map[string]any{"url": "https://archive.example.com/"}
				}
				raw, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				d, err := DecodeDocument(raw)
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			setting := "/" + format + "/acceptExpiredKeys"
			for name, c := range map[string]struct {
				class   Class
				keys    string
				accept  bool
				pointer string
				reason  errs.Reason
				warned  bool
			}{
				"expired keys, accepted":          {Remote, expired, true, "", errs.Reason{}, true},
				"a valid key beside, accepted":    {Remote, expired + current, true, "", errs.Reason{}, true},
				"a valid key, not accepted":       {Remote, current, false, "", errs.Reason{}, false},
				"expired keys, not accepted":      {Remote, expired, false, "/" + format + "/upstreamKeys", errs.ReasonExpired, false},
				"no keys":                         {Remote, "", true, setting, errs.ReasonNeedsOther, false},
				"a text that is no key, accepted": {Remote, "not a key", true, "/" + format + "/upstreamKeys", errs.ReasonPublicKey, true},
				"a weak key, accepted":            {Remote, string(weak), true, "/" + format + "/upstreamKeys", errs.ReasonWeakKey, true},
				"a local repository":              {Local, "", true, setting, errs.ReasonNotForKind, false},
			} {
				d := doc(c.class, c.keys, c.accept)
				_, v := validate(s.cat, &d, true)
				if (c.pointer == "") != (len(v.fields) == 0) || (len(v.fields) > 0 && (v.fields[0].Pointer != c.pointer || v.fields[0].Reason != c.reason)) {
					t.Errorf("%s: %+v, want %q at %q", name, v.fields, c.reason, c.pointer)
				}
				warned := slices.ContainsFunc(v.warnings, func(w Warning) bool { return w.Code == format+"_expired_keys_accepted" && w.Pointer == setting })
				if c.pointer == "" && warned != c.warned {
					t.Errorf("%s: warnings %+v, want the warning: %v", name, v.warnings, c.warned)
				}
			}

			on, off := doc(Remote, expired, true), doc(Remote, expired, false)
			if _, v := s.checkUpdate(on, off); len(v.fields) != 1 || v.fields[0].Reason != errs.ReasonExpired {
				t.Errorf("switched off with expired keys: %+v, want the reason expired", v.fields)
			}
			if _, v := s.checkUpdate(off, on); len(v.fields) != 0 {
				t.Errorf("switched on with the stored keys: %+v", v.fields)
			}
			product := doc(Remote, expired, false)
			product.Project = wellknown.ProjectKey
			if _, v := validate(s.cat, &product, false); !slices.ContainsFunc(v.fields, func(f errs.FieldError) bool {
				return f.Reason == errs.ReasonExpired && !strings.Contains(f.Detail, "acceptExpiredKeys")
			}) {
				t.Errorf("a repository of the product is told of a setting nobody can switch: %+v", v.fields)
			}
		})
	}
}

// archiveCatalog is the catalog of the tests with the format's own settings schema.
func archiveCatalog(t *testing.T, format string) *catalog.Registry {
	t.Helper()
	schema, err := os.ReadFile("../formats/" + format + "/settings.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	cat := testCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: catalog.ID(format), Classes: []Class{Local, Remote}, Layout: format, ProtocolBasePath: "/api/" + format + "/{project}/{key}/",
		PatternSubject: SubjectPath, SettingsSchema: schema,
	}})
	return cat
}

// TestR_DEB_019_ARemoteIsToldToAcceptReleasesPastTheirValidUntil: deb.acceptExpiredReleases needs keys, is a remote's alone, and a remote
// that has it on carries a warning of its own (Q-DEB-23060). Unit, milliseconds, a key of 1 KB.
func TestR_DEB_019_ARemoteIsToldToAcceptReleasesPastTheirValidUntil(t *testing.T) {
	keys := openpgptest.PublicOf(t, "Vendor", "keys@example.com", time.Now().Add(-48*time.Hour), 0)
	const setting = "/deb/acceptExpiredReleases"
	for name, c := range map[string]struct {
		class  Class
		keys   any
		on     bool
		reason errs.Reason
		warned bool
	}{
		"with keys":          {Remote, keys, true, errs.Reason{}, true},
		"off":                {Remote, keys, false, errs.Reason{}, false},
		"off, without keys":  {Remote, nil, false, errs.Reason{}, false},
		"without keys":       {Remote, nil, true, errs.ReasonNeedsOther, false},
		"a local repository": {Local, nil, true, errs.ReasonNotForKind, false},
	} {
		body := map[string]any{"key": "vendor", "class": c.class, "format": debFormat, "deb": map[string]any{"acceptExpiredReleases": c.on}}
		if c.class == Remote {
			body["remote"] = map[string]any{"url": "https://archive.example.com/"}
			body["deb"] = map[string]any{"acceptExpiredReleases": c.on, "upstreamKeys": c.keys}
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		d, err := DecodeDocument(raw)
		if err != nil {
			t.Fatal(err)
		}
		_, v := validate(archiveCatalog(t, debFormat), &d, true)
		var reason errs.Reason
		for _, f := range v.fields {
			if f.Pointer == setting {
				reason = f.Reason
			}
		}
		warned := slices.ContainsFunc(v.warnings, func(w Warning) bool { return w.Code == "deb_expired_releases_accepted" && w.Pointer == setting })
		if reason != c.reason || warned != c.warned {
			t.Errorf("%s: %+v, warnings %+v", name, v.fields, v.warnings)
		}
	}
}

// TestR_REPO_062_ARemoteOfDebiansOldReleasesIsSavedWithItsTwoWarnings: the settings the preset of Debian's archive carries are saved as they
// are, all thirteen keys listed, and the repository says what it accepts (formats/debian.md Q-DEB-105280). Unit, milliseconds, the ring.
func TestR_REPO_062_ARemoteOfDebiansOldReleasesIsSavedWithItsTwoWarnings(t *testing.T) {
	member, err := json.Marshal(map[string]any{
		"upstreamKeys": string(archivekeys.DebianRemoved()), "acceptExpiredKeys": true, "acceptExpiredReleases": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := DecodeDocument([]byte(`{"key":"old","class":"remote","format":"deb","remote":{"url":"https://archive.debian.org/debian/"},"deb":` + string(member) + `}`))
	if err != nil {
		t.Fatal(err)
	}
	_, v := validate(archiveCatalog(t, debFormat), &d, true)
	if len(v.fields) != 0 {
		t.Fatalf("refused: %+v", v.fields)
	}
	for _, code := range []string{"deb_expired_keys_accepted", "deb_expired_releases_accepted"} {
		if !slices.ContainsFunc(v.warnings, func(w Warning) bool { return w.Code == code }) {
			t.Errorf("no warning %s: %+v", code, v.warnings)
		}
	}
	var saved struct {
		Keys []json.RawMessage `json:"upstreamKeyList"`
	}
	if err := json.Unmarshal(d.Deb, &saved); err != nil || len(saved.Keys) != 13 {
		t.Errorf("%d keys listed, %v", len(saved.Keys), err)
	}
}
