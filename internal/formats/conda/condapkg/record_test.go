package condapkg_test

import (
	"bytes"
	"crypto/md5" //nolint:gosec // md5 is a member of a conda record (CEP-36), not a security check
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func digestsOf(b []byte) condapkg.Digests {
	return condapkg.Digests{MD5: md5.Sum(b), SHA256: sha256.Sum256(b), Size: int64(len(b))} //nolint:gosec // see the import
}

// R-CONDA-005: the record is index.json's members as the file holds them, without arch and platform, which conda's indexer leaves out,
// and with Quader's own md5, sha256 and size replacing what index.json names; run_exports joins the stored and the shard's record and never the classic one; the bytes are the same whatever
// the order of index.json's members; the stored record reads back. Microseconds; the fixture of 1,071 bytes.
func TestR_CONDA_005_TheRecordOfAFile(t *testing.T) {
	file := fixture(t, helloConda)
	p, err := read(t, file, helloConda, "noarch")
	if err != nil {
		t.Fatal(err)
	}
	p.Index.Members["md5"] = json.RawMessage(`"00000000000000000000000000000000"`) // as if index.json named one
	r, err := p.NewRecord(digestsOf(file))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(file)
	var classic map[string]any
	if err := json.Unmarshal(r.ClassicJSON(), &classic); err != nil {
		t.Fatal(err)
	}
	if classic["sha256"] != hexOf(sum[:]) || classic["size"] != float64(len(file)) || classic["md5"] == "00000000000000000000000000000000" {
		t.Errorf("classic %v", classic)
	}
	if _, ok := classic["run_exports"]; ok || classic["timestamp"] != float64(1765929600000) || classic["noarch"] != "python" {
		t.Errorf("classic %v", classic)
	}
	for _, m := range []string{"arch", "platform"} { // null in the fixture's index.json
		if _, ok := classic[m]; ok {
			t.Errorf("classic %v names %s", classic, m)
		}
	}
	if !bytes.Contains(r.JSON(), []byte(`"run_exports":{"weak":["acme-hello >=1.0.0"]}`)) {
		t.Errorf("stored %s", r.JSON())
	}
	var asBytes []string
	for _, m := range r.Members(condapkg.Shard) {
		if m.Bytes != nil {
			asBytes = append(asBytes, m.Key)
		}
		if m.Key == "sha256" && !bytes.Equal(m.Bytes, sum[:]) {
			t.Errorf("the shard's sha256 %x", m.Bytes)
		}
		if m.Key == "run_exports" && string(m.JSON) != `{"weak":["acme-hello >=1.0.0"]}` {
			t.Errorf("the shard's run_exports %s", m.JSON)
		}
	}
	if strings.Join(asBytes, ",") != "md5,sha256" {
		t.Errorf("the shard's record carries %v as bytes", asBytes)
	}
	back, err := condapkg.ParseRecord(r.JSON())
	if err != nil || !bytes.Equal(back.JSON(), r.JSON()) || back.Digests != r.Digests {
		t.Fatalf("read back: %s, %v", back.JSON(), err)
	}
	if got := r.Properties(); got["conda.name"] != "acme-hello" || got["conda.buildNumber"] != "0" || got["conda.noarch"] != "python" ||
		got["conda.license"] != "MIT" || got["conda.subdir"] != "noarch" || len(got) != 7 {
		t.Errorf("properties %v", got)
	}
	// The same members in another order, with other white space, are the same record.
	reordered := `{ "version": "1.0.0", "subdir": "noarch", "name": "acme-hello", "license": "MIT", "build_number": 0,
		"noarch": "python", "depends": [ "python >=3.9" ], "build": "py_0", "timestamp": 1765929600000, "platform": null, "arch": null }`
	ix, err := condapkg.ParseIndex([]byte(reordered), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	p.Index = ix
	r2, err := p.NewRecord(digestsOf(file))
	if err != nil || !bytes.Equal(r2.JSON(), r.JSON()) {
		t.Errorf("reordered:\n%s\n%s", r2.JSON(), r.JSON())
	}
}

func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	var s strings.Builder
	for _, c := range b {
		s.WriteByte(digits[c>>4])
		s.WriteByte(digits[c&15])
	}
	return s.String()
}

// R-CONDA-004, R-CONDA-005: index.json's members are checked by their kind; noarch is read as conda reads it. Microseconds; strings.
func TestR_CONDA_005_TheIndexMembers(t *testing.T) {
	base := map[string]any{"name": "a", "version": "1.0", "build": "0", "build_number": 0, "subdir": "linux-64"}
	with := func(k string, v any) []byte {
		m := map[string]any{}
		for kk, vv := range base {
			m[kk] = vv
		}
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
		b, _ := json.Marshal(m)
		return b
	}
	for _, c := range []struct {
		name string
		doc  []byte
		what string
	}{
		{"no build_number", with("build_number", nil), "build_number"},
		{"a negative build_number", with("build_number", -1), "build_number"},
		{"a fractional build_number", with("build_number", 1.5), "build_number"},
		{"a build_number string", with("build_number", "1"), "build_number"},
		{"no subdir", with("subdir", nil), "no subdir string"},
		{"a subdir CEP-26 refuses", with("subdir", "Linux-64"), "no subdir of CEP-26"},
		{"a version conda cannot order", with("version", "1..0"), "not one conda orders"},
		{"depends not a list of strings", with("depends", []any{1}), "depends"},
		{"constrains a string", with("constrains", "x"), "constrains"},
		{"license a number", with("license", 1), "license"},
		{"noarch unknown", with("noarch", "java"), "noarch kind"},
		{"noarch a number", with("noarch", 1), "noarch"},
		{"not an object", []byte(`[]`), "not a JSON object"},
	} {
		_, err := condapkg.ParseIndex(c.doc, untrusted.Limits{})
		wantRefused(t, err, c.what)
	}
	for v, want := range map[any]string{true: "generic", false: "", "Python": "python", "generic": "generic", "": ""} {
		ix, err := condapkg.ParseIndex(with("noarch", v), untrusted.Limits{})
		if err != nil || ix.Noarch != want {
			t.Errorf("noarch %v: %q, %v", v, ix.Noarch, err)
		}
	}
	if _, err := condapkg.ParseIndex(with("license", strings.Repeat("x", condapkg.MaxRecordBytes)), untrusted.Limits{}); err != nil {
		t.Fatal(err)
	}
	p := condapkg.Package{}
	p.Index, _ = condapkg.ParseIndex(with("license", strings.Repeat("x", condapkg.MaxRecordBytes)), untrusted.Limits{})
	_, err := p.NewRecord(condapkg.Digests{})
	wantRefused(t, err, "more than 65536")
}

// indexWith is an index.json of the five required members and member, written as given.
func indexWith(member string) []byte {
	return []byte(`{"name":"a","version":"1.0","build":"0","build_number":0,"subdir":"noarch",` + member + `}`)
}

// R-CONDA-005: what an index.json carries into the index every client of the channel reads is one thing to all of them. A text that is
// no UTF-8, half a surrogate pair and a member named twice refuse the file at any level, in run_exports.json too, and the refusal names
// the member; so does a member the clients' readers type that is of another kind. Microseconds; strings.
func TestR_CONDA_005_WhatTwoReadersReadDifferentlyIsRefused(t *testing.T) {
	for _, c := range []struct{ name, member, what string }{
		{"a byte that is no UTF-8", "\"license_family\":\"M\xffT\"", `"/license_family"`},
		{"a byte that is no UTF-8, below", "\"note\":{\"a\":[\"\xff\"]}", `"/note/a/0"`},
		{"a name that is no UTF-8", "\"no\xffte\":1", "UTF-8"},
		{"half a surrogate pair", `"license_family":"\ud800"`, `"/license_family"`},
		{"half a surrogate pair in a name", `"\ud800":1`, "surrogate"},
		{"a member twice", `"license":"MIT","license":"BSD"`, `"/license" twice`},
		{"a member twice by escape", `"note":1,"\u006eote":2`, `"/note" twice`},
		{"a member twice, below", `"note":{"a":1,"a":2}`, `"/note/a" twice`},

		{"depends of a null", `"depends":[null]`, "depends"},
		{"timestamp a text", `"timestamp":"1765929600000"`, "timestamp"},
		{"timestamp a fraction", `"timestamp":1.5`, "timestamp"},
		{"timestamp below zero", `"timestamp":-1`, "timestamp"},
		{"timestamp of the year 9999", `"timestamp":253370764800000`, "timestamp"},
		{"license_family a number", `"license_family":1`, "license_family"},
		{"features a list", `"features":["a"]`, "features"},
		{"python_site_packages_path a number", `"python_site_packages_path":1`, "python_site_packages_path"},
		{"track_features a number", `"track_features":1`, "track_features"},
		{"track_features of numbers", `"track_features":[1]`, "track_features"},
		{"purls a text", `"purls":"pkg:pypi/a"`, "purls"},
		{"flags of numbers", `"flags":[1]`, "flags"},
		{"extra_depends a list", `"extra_depends":["a"]`, "extra_depends"},
		{"extra_depends of texts", `"extra_depends":{"x":"a"}`, "extra_depends"},
		{"legacy_bz2_md5 no digest", `"legacy_bz2_md5":"x"`, "legacy_bz2_md5"},
		{"legacy_bz2_size a text", `"legacy_bz2_size":"1"`, "legacy_bz2_size"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := condapkg.ParseIndex(indexWith(c.member), untrusted.Limits{})
			wantRefused(t, err, c.what)
		})
	}
	info := infoOf(indexHello)
	info[1].body = "{\"weak\":[\"\xff\"]}"
	_, err := read(t, condaOf(t, "acme-hello-1.0.0-py_0", info), helloConda, "noarch")
	wantRefused(t, err, `run_exports.json`)
	wantRefused(t, err, `"/weak/0"`)
}

// R-CONDA-005: a record names no address, at any depth (base_url, url, urls; Q-CONDA-4620), and no file name of the uploader's (fn), and a
// typed member that is null, which pixi's reader refuses, is left out; every other member is kept, whatever its kind. Each such record is
// one document to every reader.
// Microseconds; strings.
func TestR_CONDA_005_WhatARecordKeepsAndLeavesOut(t *testing.T) {
	digests := `"build_number":0,"md5":"9dd4e461268c8034f5c8564e155c67a6"`
	for _, c := range []struct{ name, member, want string }{
		{"another address and file name", `"url":"https://example.org/x.conda","urls":["https://example.org/x.conda"],"fn":"x.conda"`, digests},
		{
			"an address by its name in an escape, one below another member", `"b_note":{"a":[{"url":"https://example.org","b":1}],"ur\u006c":"x"},"base\u005furl":"/"`,
			`"b_note":{"a":[{"b":1}]},"build":"0"`,
		},
		{"what is no address by its exact name", `"b_note":{"URL":"https://example.org","home":"url"}`, `"b_note":{"URL":"https://example.org","home":"url"}`},
		{"null", `"depends":null,"constrains":null,"track_features":null,"purls":null,"flags":null,"extra_depends":null,"timestamp":null`, digests},
		{"a noarch that says nothing", `"noarch":""`, `"name":"a","sha256"`},
		{
			"the typed members", `"track_features":["a","b"], "timestamp":253370764799999, "purls":["pkg:pypi/a"], "flags":[], "extra_depends":{"x":["b >=1"]}`,
			`"build_number":0,"extra_depends":{"x":["b >=1"]},"flags":[],"md5":"9dd4e461268c8034f5c8564e155c67a6"`,
		},
		{"other members", "\"b_note\":{\"a\": [1e999, \"\\ud83d\\ude00 \u00fc\"]},\"build_a\":null", "\"b_note\":{\"a\":[1e999,\"\\ud83d\\ude00 \u00fc\"]}"},
	} {
		ix, err := condapkg.ParseIndex(indexWith(c.member), untrusted.Limits{})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		r, err := condapkg.Package{Index: ix}.NewRecord(digestsOf([]byte("x")))
		if err != nil || !strings.Contains(string(r.ClassicJSON()), c.want) {
			t.Errorf("%s: %s, %v, want %s in it", c.name, r.ClassicJSON(), err, c.want)
		}
		for _, form := range [][]byte{r.JSON(), r.ClassicJSON()} {
			if _, err := untrusted.CompactJSON(form, untrusted.Limits{}); err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
		}
	}
}

// R-CONDA-005 (Q-CONDA-4620): run_exports.json goes into the shard as index.json does, so it names no address either. Microseconds; a file
// under 1 KB.
func TestR_CONDA_005_RunExportsNameNoAddress(t *testing.T) {
	info := infoOf(indexHello)
	info[1].body = `{"url": ["https://example.org"], "weak": ["acme-hello >=1.0.0"]}`
	p, err := read(t, condaOf(t, "acme-hello-1.0.0-py_0", info), helloConda, "noarch")
	if err != nil || string(p.RunExports) != `{"weak":["acme-hello >=1.0.0"]}` {
		t.Fatalf("%s, %v", p.RunExports, err)
	}
}

// FuzzR_CONDA_005_ParseRecord: whatever the bytes, a record that reads back writes the same bytes again.
func FuzzR_CONDA_005_ParseRecord(f *testing.F) {
	ix, _ := condapkg.ParseIndex([]byte(indexHello), untrusted.Limits{})
	r, _ := condapkg.Package{Index: ix, RunExports: json.RawMessage(`{"weak":[]}`)}.NewRecord(digestsOf([]byte("x")))
	f.Add(r.JSON())
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := condapkg.ParseRecord(data)
		if err != nil {
			return
		}
		again, err := condapkg.ParseRecord(r.JSON())
		if err != nil || !bytes.Equal(again.JSON(), r.JSON()) {
			t.Fatalf("%s reads back as %s, %v", r.JSON(), again.JSON(), err)
		}
	})
}
