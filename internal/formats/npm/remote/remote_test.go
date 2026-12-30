package remote_test

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
)

// sri is the integrity of a content text.
func sri(content string) string {
	sum := sha512.Sum512([]byte(content))
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

// doc builds an upstream document of a package with the given versions; tamper edits the
// decoded document before it is encoded.
func doc(t testing.TB, name string, versions []string, tamper func(m map[string]any)) []byte {
	t.Helper()
	vs := map[string]any{}
	times := map[string]string{"created": "2020-01-01T00:00:00.000Z", "modified": "2024-05-01T10:00:00.000Z"}
	for _, v := range versions {
		vs[v] = map[string]any{
			"name": name, "version": v, "description": "d " + v,
			"dist": map[string]any{
				"tarball": "https://registry.example.org/" + name + "/-/" + lastSegment(name) + "-" + v + ".tgz", "integrity": sri(name + v),
				"shasum": "0123456789abcdef0123456789abcdef01234567", "signatures": []any{map[string]string{"keyid": "k", "sig": "s"}},
			},
			"_npmUser": map[string]any{"name": "u", "trustedPublisher": map[string]string{"id": "x"}},
		}
		times[v] = "2023-02-03T04:05:06.000Z"
	}
	m := map[string]any{
		"_id": name, "_rev": "12-abc", "name": name, "dist-tags": map[string]string{"latest": versions[len(versions)-1]},
		"versions": vs, "time": times, "readme": "a <b> & c", "maintainers": []any{map[string]string{"name": "u"}},
	}
	if tamper != nil {
		tamper(m)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func lastSegment(name string) string {
	if i := strings.IndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}

func TestR_NPM_024_CheckAcceptsADocumentAndReadsTheFacts(t *testing.T) {
	b := doc(t, "@acme/ui", []string{"1.0.0", "2.0.0-rc.1", "1.5.0"}, nil)
	d, err := remote.Check(bytes.NewReader(b), "@acme/ui")
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "@acme/ui" || !d.Modified.Equal(time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("name %q, modified %v", d.Name, d.Modified)
	}
	var got []string
	for _, v := range d.Versions {
		got = append(got, v.Version)
		if v.Integrity != sri("@acme/ui"+v.Version) || v.Shasum != "0123456789abcdef0123456789abcdef01234567" || v.PublishedAt.IsZero() {
			t.Errorf("%s: facts %+v", v.Version, v)
		}
	}
	// The facts are in the order of the version texts, whatever order the upstream listed them in.
	if strings.Join(got, ",") != "1.0.0,1.5.0,2.0.0-rc.1" {
		t.Errorf("versions = %v", got)
	}
	if d.Tarballs["1.5.0"] != "https://registry.example.org/@acme/ui/-/ui-1.5.0.tgz" {
		t.Errorf("tarball = %q", d.Tarballs["1.5.0"])
	}
}

func TestR_NPM_024_CheckRefusesWhatThePageListsAsInvalid(t *testing.T) {
	good := []string{"1.0.0", "1.1.0"}
	edit := func(f func(v map[string]any, m map[string]any)) func(map[string]any) {
		return func(m map[string]any) {
			f(m["versions"].(map[string]any)["1.1.0"].(map[string]any), m)
		}
	}
	cases := []struct {
		name   string
		doc    []byte
		reason string
	}{
		{"a name other than the requested", doc(t, "left-pad", good, func(m map[string]any) { m["name"] = "impostor" }), "name"},
		{"a version entry that names another version", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { v["version"] = "9.9.9" })), "another version"},
		{"a version entry that names another package", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { v["name"] = "other" })), "another package"},
		{"a tarball that is not absolute", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { v["dist"].(map[string]any)["tarball"] = "/left-pad/-/x.tgz" })), "tarball"},
		{"a tarball with another scheme", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { v["dist"].(map[string]any)["tarball"] = "ftp://x/y.tgz" })), "tarball"},
		{"a version without a tarball", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { delete(v["dist"].(map[string]any), "tarball") })), "tarball"},
		{"a version without a dist", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { delete(v, "dist") })), "dist"},
		{"an integrity that is no SRI", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { v["dist"].(map[string]any)["integrity"] = "md5-xyz" })), "integrity"},
		{"an integrity with the wrong digest length", doc(t, "left-pad", good, edit(func(v, _ map[string]any) { v["dist"].(map[string]any)["integrity"] = "sha512-AAAA" })), "integrity"},
		{"a document that is no object", []byte(`["x"]`), "object"},
		{"invalid JSON", []byte(`{"name":"left-pad",`), "JSON"},
		{"two documents", append(doc(t, "left-pad", good, nil), []byte(` {}`)...), "more than one"},
		{"no name", []byte(`{"versions":{}}`), "no name"},
		// A member is read by its exact name, as a client reads it, and one that is read is named once (Q-NPM-850).
		{"a version entry whose Name alone is right", bytes.Replace([]byte(entryOf(`"name":"other",`, "")), []byte(`"name":"left-pad","version"`), []byte(`"Name":"left-pad","version"`), 1), "another package"},
		{"a version entry that names its name twice", []byte(entryOf(`"name":"other",`, "")), "named twice"},
		{"a version entry with two dists", []byte(entryOf(`"dist":{},`, "")), "named twice"},
		{"a dist with two tarballs", []byte(entryOf("", `"tarball":"https://r.example/a.tgz",`)), "named twice"},
		{"two versions members", []byte(`{"name":"left-pad","versions":{},"versions":{}}`), "twice"},
		{"two time members", []byte(`{"name":"left-pad","time":{},"time":{}}`), "twice"},
		{"a member nobody reads, twice", []byte(`{"name":"left-pad","x":1,"x":2}`), "twice"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := remote.Check(bytes.NewReader(c.doc), "left-pad")
			e, ok := errs.As(err)
			if !ok || e.Code != errs.CodeNPMInvalidUpstreamDocument || e.Kind != errs.UpstreamFailed {
				t.Fatalf("err = %v, want 502 npm_invalid_upstream_document", err)
			}
			if !strings.Contains(e.Detail, c.reason) {
				t.Errorf("detail %q does not say %q", e.Detail, c.reason)
			}
		})
	}
}

// entryOf is a document of left-pad's version 1.0.0 with more members before its entry's own and before its dist's.
func entryOf(entry, dist string) string {
	return `{"name":"left-pad","versions":{"1.0.0":{` + entry + `"name":"left-pad","version":"1.0.0","dist":{` + dist +
		`"tarball":"https://r.example/left-pad-1.0.0.tgz","shasum":"0123456789abcdef0123456789abcdef01234567"}}}}`
}

// TestR_NPM_024_OtherSpellingsOfAMemberAreUnknownMembers: Integrity and Shasum beside the exact names decide nothing, and a member of an
// entry that Quader does not read may be named twice; the document that is refused is refused by both readers. Unit, a few hundred bytes.
func TestR_NPM_024_OtherSpellingsOfAMemberAreUnknownMembers(t *testing.T) {
	exact, other := sri("exact"), sri("other")
	d, err := remote.Check(strings.NewReader(entryOf(`"Version":"9.9.9","x":1,"x":[2],`,
		`"integrity":"`+exact+`","Integrity":"`+other+`","Shasum":"none",`)), "left-pad")
	if err != nil || len(d.Versions) != 1 || d.Versions[0].Integrity != exact || d.Versions[0].Shasum != "0123456789abcdef0123456789abcdef01234567" {
		t.Errorf("read %+v, %v; want the integrity %s", d, err, exact)
	}
	for _, twice := range []string{`{"name":"p","versions":{},"versions":{}}`, `{"name":"p","readme":"a","readme":"b"}`} {
		if _, err := remote.Parse([]byte(twice)); err == nil {
			t.Errorf("Parse read %s", twice)
		}
	}
}

func TestR_NPM_024_CheckToleratesWhatRegistriesDo(t *testing.T) {
	// Old versions have a shasum and no integrity; a document may have no time map; a
	// package may have no version yet.
	b := doc(t, "left-pad", []string{"1.0.0"}, func(m map[string]any) {
		delete(m["versions"].(map[string]any)["1.0.0"].(map[string]any)["dist"].(map[string]any), "integrity")
		delete(m, "time")
	})
	d, err := remote.Check(bytes.NewReader(b), "left-pad")
	if err != nil {
		t.Fatal(err)
	}
	if v := d.Versions[0]; v.Integrity != "" || v.Shasum == "" || !v.PublishedAt.IsZero() || !d.Modified.IsZero() {
		t.Errorf("facts = %+v, modified %v", v, d.Modified)
	}
	for _, empty := range []string{`{"name":"left-pad"}`, `{"name":"left-pad","versions":null}`, `{"name":"left-pad","versions":{}}`} {
		if d, err := remote.Check(strings.NewReader(empty), "left-pad"); err != nil || len(d.Versions) != 0 {
			t.Errorf("%s: %v %v", empty, d, err)
		}
	}
}

func TestR_NPM_025_RewriteSetsTheTarballOfEveryVersionAndKeepsTheRest(t *testing.T) {
	b := doc(t, "@acme/ui", []string{"1.0.0", "1.5.0"}, nil)
	prefix := remote.TarballPrefix("https://quader.example.com/api/npm/npm-remote/", "@acme/ui")
	if prefix != "https://quader.example.com/api/npm/npm-remote/@acme/ui/-/" {
		t.Fatalf("prefix = %q", prefix)
	}
	out, err := remote.Rewrite(b, "@acme/ui", prefix)
	if err != nil {
		t.Fatal(err)
	}
	var in, got struct {
		Versions map[string]struct {
			Dist     map[string]json.RawMessage `json:"dist"`
			NPMUser  json.RawMessage            `json:"_npmUser"`
			Desc     string                     `json:"description"`
			Name     string                     `json:"name"`
			Original json.RawMessage            `json:"-"`
		} `json:"versions"`
		Readme string `json:"readme"`
		Rev    string `json:"_rev"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	for v, e := range got.Versions {
		var tarball string
		_ = json.Unmarshal(e.Dist["tarball"], &tarball)
		if tarball != prefix+"ui-"+v+".tgz" {
			t.Errorf("%s: tarball %q", v, tarball)
		}
		// R-NPM-027: signatures, the publisher fields and everything else pass through.
		if !bytes.Equal(e.Dist["signatures"], in.Versions[v].Dist["signatures"]) || !bytes.Equal(e.Dist["integrity"], in.Versions[v].Dist["integrity"]) ||
			!bytes.Equal(e.NPMUser, in.Versions[v].NPMUser) || e.Desc != in.Versions[v].Desc {
			t.Errorf("%s: a member changed: %s", v, out)
		}
	}
	if got.Readme != "a <b> & c" || got.Rev != "12-abc" {
		t.Errorf("readme %q, rev %q", got.Readme, got.Rev)
	}
	if strings.Contains(string(out), "registry.example.org") {
		t.Errorf("the output still names the upstream: %s", out)
	}
}

// TestR_NPM_027_TheServedDocumentCarriesNoInlineTarball (Q-NPM-23700): the member _attachments, the inline tarballs of a registry's
// database form, is left out of the full document whole, and an unknown member beside it stays. Unit, a few hundred bytes, microseconds.
func TestR_NPM_027_TheServedDocumentCarriesNoInlineTarball(t *testing.T) {
	b := doc(t, "a", []string{"1.0.0"}, func(m map[string]any) {
		m["_attachments"] = map[string]any{"a-1.0.0.tgz": map[string]any{"length": 3, "data": "QUJD"}}
		m["_attached"] = "kept"
	})
	out, err := remote.Rewrite(b, "a", remote.TarballPrefix("https://quader.example.com/api/npm/npm-remote/", "a"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("_attachments")) || bytes.Contains(out, []byte("QUJD")) {
		t.Errorf("the document carries an inline tarball: %s", out)
	}
	if !bytes.Contains(out, []byte(`"_attached":"kept"`)) {
		t.Errorf("an unknown member is gone: %s", out)
	}
}

// TestR_NPM_024_AKeyThatIsNoCanonicalVersionIsNoVersion (Q-NPM-180): a key of versions that is no SemVer version in its canonical form
// names a tarball no client can fetch (R-NPM-015). Its entry is read past, whatever it holds, and no document lists it. The addresses
// are built from an escaped version whatever they are asked for. Unit, a few hundred bytes, microseconds.
func TestR_NPM_024_AKeyThatIsNoCanonicalVersionIsNoVersion(t *testing.T) {
	const prefix, hostile = "https://quader.example/api/npm/t/r/p/-/", "/../x?y#z"
	raw := doc(t, "p", []string{"1.0.0", "1.0.0+b", "v2.0.0", hostile}, func(m map[string]any) {
		m["versions"].(map[string]any)["3"] = "no object"
	})
	d, err := remote.Check(bytes.NewReader(raw), "p")
	if err != nil || len(d.Versions) != 1 || d.Versions[0].Version != "1.0.0" || len(d.Tarballs) != 1 {
		t.Fatalf("Check: %+v, %v", d, err)
	}
	p, err := remote.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	full, errFull := p.Full("p", prefix, "")
	short, errShort := p.Abbreviated("p", prefix, false)
	for name, served := range map[string][]byte{"full": full, "abbreviated": short} {
		var m struct {
			Versions map[string]json.RawMessage `json:"versions"`
		}
		if err := json.Unmarshal(served, &m); errFull != nil || errShort != nil || err != nil || len(m.Versions) != 1 || m.Versions["1.0.0"] == nil {
			t.Errorf("the %s document lists %d versions: %v, %v, %v", name, len(m.Versions), errFull, errShort, err)
		}
	}
	for _, v := range []string{"1.0.0+b", "v2.0.0", hostile, "3"} {
		if _, ok, err := p.Version("p", prefix, v); ok || err != nil {
			t.Errorf("the version %q is served, %v", v, err)
		}
	}

	e, err := remote.Entry(json.RawMessage(`{"dist":{"attestations":{"url":"https://r.example/x"}}}`), prefix, "p", hostile, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Dist struct {
			Tarball      string `json:"tarball"`
			Attestations struct {
				URL string `json:"url"`
			} `json:"attestations"`
		} `json:"dist"`
	}
	if err := json.Unmarshal(e, &got); err != nil {
		t.Fatal(err)
	}
	escaped := url.PathEscape(hostile)
	if want := prefix + "p-" + escaped + ".tgz"; got.Dist.Tarball != want {
		t.Errorf("tarball %s, want %s", got.Dist.Tarball, want)
	}
	if want := "https://quader.example/api/npm/t/r/-/npm/v1/attestations/p@" + escaped; got.Dist.Attestations.URL != want {
		t.Errorf("attestations %s, want %s", got.Dist.Attestations.URL, want)
	}
}

func TestR_NPM_025_RewriteIsDeterministicAndIdempotent(t *testing.T) {
	b := doc(t, "left-pad", []string{"1.3.0", "1.0.0", "1.2.0-beta.1", "1.2.0"}, nil)
	prefix := "https://t.example/api/npm/r/left-pad/-/"
	one, err := remote.Rewrite(b, "left-pad", prefix)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := remote.Rewrite(b, "left-pad", prefix)
	three, err := remote.Rewrite(one, "left-pad", prefix)
	if err != nil || !bytes.Equal(one, two) || !bytes.Equal(one, three) {
		t.Fatalf("not stable: %v\n%s\n%s", err, one, three)
	}
	// The versions are in SemVer order, as the local documents list them.
	p, _ := remote.Parse(one)
	if got := strings.Join(p.Ordered(), ","); got != "1.0.0,1.2.0-beta.1,1.2.0,1.3.0" {
		t.Errorf("order = %s", got)
	}
}

func TestR_NPM_011_AbbreviatedAndVersionDocumentsAreDerivedFromTheFullOne(t *testing.T) {
	b := doc(t, "left-pad", []string{"1.0.0", "1.1.0"}, func(m map[string]any) {
		m["versions"].(map[string]any)["1.1.0"].(map[string]any)["scripts"] = map[string]string{"test": "x"}
		m["versions"].(map[string]any)["1.1.0"].(map[string]any)["dependencies"] = map[string]string{"a": "^1"}
		m["dist-tags"].(map[string]string)["next"] = "1.0.0"
	})
	p, err := remote.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	prefix := "https://t.example/api/npm/r/left-pad/-/"
	ab, err := p.Abbreviated("left-pad", prefix, true)
	if err != nil {
		t.Fatal(err)
	}
	var a struct {
		Name     string                     `json:"name"`
		Modified string                     `json:"modified"`
		Tags     map[string]string          `json:"dist-tags"`
		Versions map[string]map[string]any  `json:"versions"`
		Time     map[string]json.RawMessage `json:"time"`
	}
	if err := json.Unmarshal(ab, &a); err != nil {
		t.Fatal(err)
	}
	e := a.Versions["1.1.0"]
	if a.Name != "left-pad" || a.Modified != "2024-05-01T10:00:00.000Z" || a.Tags["next"] != "1.0.0" || len(a.Time) == 0 {
		t.Errorf("abbreviated = %s", ab)
	}
	if _, ok := e["scripts"]; ok {
		t.Error("an install document carries scripts")
	}
	if _, ok := e["description"]; ok {
		t.Error("an install document carries the description")
	}
	if e["dependencies"] == nil || e["dist"].(map[string]any)["tarball"] != prefix+"left-pad-1.1.0.tgz" {
		t.Errorf("entry = %v", e)
	}
	if noTime, _ := p.Abbreviated("left-pad", prefix, false); strings.Contains(string(noTime), `"time"`) {
		t.Error("abbreviated_time off still adds the time map")
	}

	// The document of a version is the entry of the full document, by number or by tag.
	full, _ := p.Full("left-pad", prefix, "")
	var fd struct {
		Versions map[string]json.RawMessage `json:"versions"`
	}
	_ = json.Unmarshal(full, &fd)
	for _, ref := range []string{"1.1.0", "latest"} {
		got, ok, err := p.Version("left-pad", prefix, ref)
		if err != nil || !ok || !bytes.Equal(got, fd.Versions["1.1.0"]) {
			t.Errorf("version %s: %v %v\n%s", ref, ok, err, got)
		}
	}
	if _, ok, _ := p.Version("left-pad", prefix, "9.9.9"); ok {
		t.Error("an unknown version has a document")
	}
}

func TestR_NPM_024_UpstreamURLs(t *testing.T) {
	base, _ := url.Parse("https://registry.example.org/mirror/")
	cases := []struct {
		path     string
		document bool
		want     string
	}{
		{"lodash", true, "https://registry.example.org/mirror/lodash"},
		{"@acme/ui", true, "https://registry.example.org/mirror/@acme%2Fui"},
		{"@acme/ui/-/ui-1.0.0.tgz", false, "https://registry.example.org/mirror/@acme/ui/-/ui-1.0.0.tgz"},
		{"lodash/-/lodash-4.17.21.tgz", false, "https://registry.example.org/mirror/lodash/-/lodash-4.17.21.tgz"},
		{"lodash/-/lodash 1.tgz", false, "https://registry.example.org/mirror/lodash/-/lodash%201.tgz"},
	}
	for _, c := range cases {
		u, err := remote.URL(base, c.path, c.document)
		if err != nil || u.String() != c.want {
			t.Errorf("%s: %v %v, want %s", c.path, u, err, c.want)
		}
	}
	for _, bad := range []string{"a/../b", "a//b", "./a", "a\x00b"} {
		if _, err := remote.URL(base, bad, false); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	req, err := remote.Request(context.Background(), base, "lodash", true)
	if err != nil || req.Header.Get("Accept") != "application/json" || req.Method != "GET" {
		t.Errorf("request = %+v, %v", req, err)
	}
}

func TestR_NPM_025_DigestsOfTheAnnouncement(t *testing.T) {
	if got := remote.SHA512(sri("x") + " sha1-AAAAAAAAAAAAAAAAAAAAAAAAAAA="); len(got) != 64 {
		t.Errorf("sha512 of an SRI list = %d bytes", len(got))
	}
	if remote.SHA512("sha1-AAAAAAAAAAAAAAAAAAAAAAAAAAA=") != nil || remote.SHA512("") != nil {
		t.Error("a digest without sha512 has one")
	}
	if len(remote.SHA1("0123456789abcdef0123456789abcdef01234567")) != 20 || remote.SHA1("xyz") != nil {
		t.Error("shasum")
	}
}

func TestR_NPM_024_TheDocumentOfTensOfMegabytesIsCheckedAsAStream(t *testing.T) {
	// 1,000 versions with a 16 KiB description each: about 16 MB, as the large packages of the
	// public registry are. The check keeps the facts only.
	big := strings.Repeat("x", 16<<10)
	versions := make([]string, 0, 1000)
	for i := range 1000 {
		versions = append(versions, "1.0."+strconv.Itoa(i))
	}
	b := doc(t, "big", versions, func(m map[string]any) {
		for _, v := range m["versions"].(map[string]any) {
			v.(map[string]any)["description"] = big
		}
	})
	d, err := remote.Check(bytes.NewReader(b), "big")
	if err != nil || len(d.Versions) != 1000 {
		t.Fatalf("%v %d", err, len(d.Versions))
	}
}

// FuzzRewrite: Rewrite never panics, and what it writes is a JSON document that
// rewriting again does not change (the idempotence check 4 of the conformance kit asks for).
func FuzzRewrite(f *testing.F) {
	f.Add(doc(f, "left-pad", []string{"1.0.0", "1.1.0"}, nil))
	f.Add(doc(f, "@acme/ui", []string{"2.0.0-rc.1"}, nil))
	f.Add([]byte(`{"name":"x","versions":{"1.0.0":{"dist":{"tarball":"http://h/x.tgz"}}}}`))
	f.Add([]byte(`{"versions":{"a":null,"b":[],"c":{"dist":null}}}`))
	f.Add([]byte(`[]`))
	f.Fuzz(func(t *testing.T, in []byte) {
		prefix := "https://t.example/api/npm/r/x/-/"
		out, err := remote.Rewrite(in, "x", prefix)
		if err != nil {
			return
		}
		if !json.Valid(out) {
			t.Fatalf("the output is no JSON: %s", out)
		}
		again, err := remote.Rewrite(out, "x", prefix)
		if err != nil || !bytes.Equal(out, again) {
			t.Fatalf("not idempotent: %v\n%s\n%s", err, out, again)
		}
		p, err := remote.Parse(out)
		if err != nil {
			t.Fatal(err)
		}
		for v, raw := range p.Versions {
			var e struct {
				Dist struct {
					Tarball string `json:"tarball"`
				} `json:"dist"`
			}
			if json.Unmarshal(raw, &e) == nil && e.Dist.Tarball != prefix+"x-"+v+".tgz" {
				t.Fatalf("%q: tarball %q", v, e.Dist.Tarball)
			}
		}
		if ab, err := p.Abbreviated("x", prefix, true); err != nil || !json.Valid(ab) {
			t.Fatalf("abbreviated: %v %s", err, ab)
		}
	})
}
