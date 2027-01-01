package repository

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// generated is a public key made for the test and its fingerprint.
func generated(t *testing.T) (armored, fingerprint string) {
	t.Helper()
	_, public, fp, err := openpgp.Generate("test", time.Now().Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return string(public), fp
}

func debDoc(class Class, member map[string]any, remote string) *Document {
	raw, _ := json.Marshal(member)
	d := &Document{Class: class, Format: "deb"}
	d.Deb = raw
	if remote != "" {
		d.Remote = json.RawMessage(remote)
	}
	return d
}

func debEntry() catalog.Entry { return catalog.Entry{ID: "deb"} }

// TestR_DEB_020_ValidateDebChecksTheKeysAndListsThem: a remote's keys are checked when they are saved and listed read-only beside them,
// each with its fingerprint, its user ID and its creation time, in their order (Q-UI-2064); what a client writes back is dropped and
// derived again. Two keys made for the test, milliseconds.
func TestR_DEB_020_ValidateDebChecksTheKeysAndListsThem(t *testing.T) {
	a, fpA := generated(t)
	b, fpB := generated(t)
	d := debDoc(Remote, map[string]any{"upstreamKeys": a + b}, "")
	v := &validation{}
	validateDeb(v, debEntry(), d)
	if len(v.fields) != 0 || len(v.warnings) != 0 {
		t.Fatalf("a valid block: %+v %+v", v.fields, v.warnings)
	}
	var m struct {
		List []struct {
			Fingerprint, UserID string
			Created             time.Time
		} `json:"upstreamKeyList"`
	}
	if err := json.Unmarshal(d.Deb, &m); err != nil || len(m.List) != 2 || m.List[0].Fingerprint != fpA || m.List[1].Fingerprint != fpB {
		t.Fatalf("list = %+v, %v", m.List, err)
	}
	if k := m.List[0]; k.UserID != "test" || time.Since(k.Created) < time.Hour || time.Since(k.Created) > 3*time.Hour || k.Created.Location() != time.UTC {
		t.Errorf("the first key = %+v, want the user ID test and a creation two hours ago in UTC", k)
	}
	// What a client reads back and writes again is dropped before the schema sees it and derived again.
	stripArchiveKeyList(debEntry(), d)
	if strings.Contains(string(d.Deb), "upstreamKeyList") {
		t.Error("the read-only member stays")
	}

	v = &validation{}
	validateDeb(v, debEntry(), debDoc(Remote, map[string]any{"upstreamKeys": "not a key"}, ""))
	if len(v.fields) != 1 || v.fields[0].Pointer != "/deb/upstreamKeys" || v.fields[0].Code != errs.FieldInvalid {
		t.Errorf("a block that is no key: %+v", v.fields)
	}

	// A key that reads and is too weak to trust is refused for that, not as a key that does not read (Q-DEB-1320).
	weak, err := os.ReadFile("../openpgp/testdata/dsa1024.asc")
	if err != nil {
		t.Fatal(err)
	}
	v = &validation{}
	validateDeb(v, debEntry(), debDoc(Remote, map[string]any{"upstreamKeys": string(weak)}, ""))
	if len(v.fields) != 1 || v.fields[0].Reason != errs.ReasonWeakKey {
		t.Errorf("a key too weak to trust: %+v", v.fields)
	}
}

// TestR_DEB_020_R_RPM_017_AListedKeyNamesItsEnd: the read-only list of a Debian and of an RPM remote names when each key ends, and nothing for
// one without an end; a list a client writes is dropped and derived again. Two keys made by the test, milliseconds.
func TestR_DEB_020_R_RPM_017_AListedKeyNamesItsEnd(t *testing.T) {
	created := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Second)
	ends := openpgptest.PublicOf(t, "Archive 2027", "keys@example.com", created, 30*24*time.Hour)
	lasts := openpgptest.PublicOf(t, "Archive", "keys@example.com", created, 0)
	member, _ := json.Marshal(map[string]any{"upstreamKeys": ends + lasts, "upstreamKeyList": []any{map[string]any{"fingerprint": "written by a client"}}})
	listed := func(format string, d *Document, info catalog.Entry, run func(*validation, catalog.Entry, *Document)) json.RawMessage {
		v := &validation{}
		stripArchiveKeyList(info, d)
		if strings.Contains(string(d.Deb)+string(d.RPM), "upstreamKeyList") {
			t.Errorf("%s: the list a client wrote stays", format)
		}
		if run(v, info, d); len(v.fields) != 0 {
			t.Fatalf("%s: %+v", format, v.fields)
		}
		if format == "rpm" {
			return d.RPM
		}
		return d.Deb
	}
	for format, raw := range map[string]json.RawMessage{
		"deb": listed("deb", &Document{Class: Remote, Format: "deb", Deb: member}, debEntry(), validateDeb),
		"rpm": listed("rpm", &Document{Class: Remote, Format: "rpm", RPM: member}, catalog.Entry{ID: "rpm"}, validateRPM),
	} {
		var m struct {
			List []map[string]any `json:"upstreamKeyList"`
		}
		if err := json.Unmarshal(raw, &m); err != nil || len(m.List) != 2 || m.List[0]["userId"] != "Archive 2027 <keys@example.com>" {
			t.Fatalf("%s: the list %v, %v", format, m.List, err)
		}
		if want := created.Add(30 * 24 * time.Hour).Format(time.RFC3339); m.List[0]["expiresAt"] != want {
			t.Errorf("%s: the first key ends at %v, want %s", format, m.List[0]["expiresAt"], want)
		}
		if end, ok := m.List[1]["expiresAt"]; ok {
			t.Errorf("%s: a key without an end ends at %v", format, end)
		}
	}
}

func TestR_DEB_020_AListedUserIDIsCutToItsSchemaBound(t *testing.T) {
	if got := listedUserID("Debian Archive <ftpmaster@debian.org>"); got != "Debian Archive <ftpmaster@debian.org>" {
		t.Fatalf("a short user ID changed: %q", got)
	}
	long := strings.Repeat("ü", listedUserIDMax+5)
	if got := []rune(listedUserID(long)); len(got) != listedUserIDMax {
		t.Fatalf("a long user ID kept %d characters, want %d", len(got), listedUserIDMax)
	}
}

func TestValidateDebWarnsForARemoteWithoutKeysAndRefusesAMirrorWithout(t *testing.T) {
	v := &validation{}
	validateDeb(v, debEntry(), debDoc(Remote, map[string]any{}, `{"mode":"pullThrough"}`))
	if len(v.fields) != 0 || len(v.warnings) != 1 || v.warnings[0].Code != "deb_upstream_unverified" {
		t.Errorf("pull-through without keys: %+v %+v", v.fields, v.warnings)
	}
	v = &validation{}
	validateDeb(v, debEntry(), debDoc(Remote, map[string]any{}, `{"mode":"mirror"}`))
	rules := map[string]string{}
	for _, f := range v.fields {
		rules[f.Pointer] = f.Rule()
	}
	if len(v.fields) != 2 || rules["/deb/upstreamKeys"] != errs.FieldRequired.String() || rules["/deb/mirror/suites"] != errs.FieldRequired.String() {
		t.Errorf("a mirror without keys and suites: %+v", v.fields)
	}
	// With suites and keys it is accepted.
	k, _ := generated(t)
	v = &validation{}
	validateDeb(v, debEntry(), debDoc(Remote, map[string]any{"upstreamKeys": k, "mirror": map[string]any{"suites": []string{"stable"}}}, `{"mode":"mirror"}`))
	if len(v.fields) != 0 {
		t.Errorf("a mirror with keys and suites: %+v", v.fields)
	}
	// Another class or another format is not this rule's.
	v = &validation{}
	validateDeb(v, debEntry(), debDoc(Local, map[string]any{}, ""))
	validateDeb(v, catalog.Entry{ID: "npm"}, debDoc(Remote, map[string]any{}, ""))
	if len(v.fields) != 0 || len(v.warnings) != 0 {
		t.Errorf("other repositories: %+v %+v", v.fields, v.warnings)
	}
}

func TestDebMemberUnverifiedIsARemoteDebianRepositoryWithoutKeys(t *testing.T) {
	a, _ := generated(t)
	withKeys, _ := json.Marshal(map[string]any{"deb": map[string]any{"upstreamKeys": a}})
	for _, c := range []struct {
		format, class string
		config        string
		want          bool
	}{
		{"deb", "remote", `{"deb":{}}`, true},
		{"deb", "remote", `{}`, true},
		{"deb", "remote", `{"deb":{"upstreamKeys":null}}`, true},
		{"deb", "remote", string(withKeys), false},
		{"deb", "local", `{}`, false},
		{"npm", "remote", `{}`, false},
	} {
		if got := debMemberUnverified(c.format, c.class, []byte(c.config)); got != c.want {
			t.Errorf("%+v = %v", c, got)
		}
	}
}

func TestDebKeysRemovedListsTheFingerprintsAnUpdateTakesOut(t *testing.T) {
	a, fpA := generated(t)
	b, fpB := generated(t)
	cur := debDoc(Remote, map[string]any{"upstreamKeys": a + b}, "")
	cur.Format, cur.Class = "deb", Remote
	next := debDoc(Remote, map[string]any{"upstreamKeys": b}, "")
	if got := upstreamKeysRemoved(cur, next); len(got) != 1 || got[0] != fpA {
		t.Errorf("removing a = %v", got)
	}
	none := debDoc(Remote, map[string]any{}, "")
	if got := upstreamKeysRemoved(cur, none); len(got) != 2 {
		t.Errorf("removing all = %v", got)
	}
	if got := upstreamKeysRemoved(next, cur); len(got) != 0 {
		t.Errorf("adding a = %v", got)
	}
	local := &Document{Class: Local, Format: "deb"}
	if got := upstreamKeysRemoved(local, none); len(got) != 0 {
		t.Errorf("a local repository = %v", got)
	}
	_ = fpB

	// Switching deb.acceptExpiredKeys off leaves the releases of the keys that have expired to be verified again, beside those of the
	// removed keys; while it stays on, or was off, only the removed ones are (Q-DEB-7390).
	old := openpgptest.PublicOf(t, "old", "keys@example.com", time.Now().Add(-1000*24*time.Hour), 365*24*time.Hour)
	fpOld := upstreamKeyIDs(debDoc(Remote, map[string]any{"upstreamKeys": old}, ""))[0]
	accepting := debDoc(Remote, map[string]any{"upstreamKeys": old + a, "acceptExpiredKeys": true}, "")
	strict := debDoc(Remote, map[string]any{"upstreamKeys": old + a}, "")
	if got := debKeysDistrusted(accepting, strict, []string{"X"}); len(got) != 2 || got[0] != "X" || got[1] != fpOld {
		t.Errorf("switched off: %v, want the removed key and %s", got, fpOld)
	}
	if got := debKeysDistrusted(accepting, accepting, nil); len(got) != 0 {
		t.Errorf("still on: %v", got)
	}
	if got := debKeysDistrusted(strict, accepting, nil); len(got) != 0 {
		t.Errorf("switched on: %v", got)
	}
}

func TestTheNarrowedEntryCarriesTheRemovedFingerprintsAsAPart(t *testing.T) {
	e := narrowedEntry{RepositoryID: "1", Key: "p/r", UpstreamKeysRemoved: []string{strings.Repeat("A", 40)}}
	if parts := e.parts(); len(parts) != 1 || parts[0] != partUpstreamKeysRemoved {
		t.Errorf("parts = %v", parts)
	}
	for fp, ok := range map[string]bool{strings.Repeat("A", 40): true, strings.Repeat("a", 40): false, "ABCD": false, strings.Repeat("G", 40): false} {
		if validFingerprint(fp) != ok {
			t.Errorf("validFingerprint(%q) = %v", fp, !ok)
		}
	}
}
