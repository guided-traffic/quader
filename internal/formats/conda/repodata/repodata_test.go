package repodata_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// entry is a record of a classic index in a test: its file name and its JSON.
type entry struct{ file, record string }

func classic(t *testing.T, subdir string, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := repodata.NewWriter(&b, subdir)
	for _, e := range entries {
		typ := condapkg.Conda
		if strings.HasSuffix(e.file, condapkg.ExtTarBz2) {
			typ = condapkg.TarBz2
		}
		if err := w.Add(typ, e.file, []byte(e.record)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func readAll(t testing.TB, doc string, l untrusted.Limits) ([]repodata.Entry, repodata.Info, error) {
	t.Helper()
	r := repodata.NewReader(strings.NewReader(doc), l)
	var out []repodata.Entry
	for {
		e, err := r.Next()
		if errors.Is(err, io.EOF) {
			return out, r.Info(), nil
		}
		if err != nil {
			return out, r.Info(), err
		}
		out = append(out, e)
	}
}

// TestR_CONDA_007_TheClassicIndexWrittenAndRead: the streaming writer writes CEP-36's document, an empty noarch included, and the
// streaming reader reads it back record by record; the reader also reads an indented document whose info comes last, with members it
// passes over. Unit tier, documents under 1 KB, milliseconds.
func TestR_CONDA_007_TheClassicIndexWrittenAndRead(t *testing.T) {
	if got := string(classic(t, "noarch")); got != `{"info":{"subdir":"noarch"},"packages":{},"packages.conda":{},"removed":[],"repodata_version":1}` {
		t.Fatalf("an empty noarch: %s", got)
	}
	recs := []entry{
		{"acme-hello-1.0.0-py_0.tar.bz2", `{"build":"py_0","name":"acme-hello","version":"1.0.0"}`},
		{"acme-hello-1.0.0-py_0.conda", `{"build":"py_0","name":"acme-hello","version":"1.0.0"}`},
		{"acme-tool-2.0-h0_1.conda", `{"build":"h0_1","depends":["acme-hello >=1"],"name":"acme-tool","version":"2.0"}`},
	}
	doc := classic(t, "linux-64", recs...)
	var schema struct {
		Info            struct{ Subdir string }
		Packages        map[string]map[string]any
		PackagesConda   map[string]map[string]any `json:"packages.conda"`
		Removed         []string
		RepodataVersion int `json:"repodata_version"`
	}
	if err := json.Unmarshal(doc, &schema); err != nil {
		t.Fatal(err)
	}
	if schema.Info.Subdir != "linux-64" || len(schema.Packages) != 1 || len(schema.PackagesConda) != 2 || schema.Removed == nil ||
		schema.RepodataVersion != 1 || schema.PackagesConda["acme-tool-2.0-h0_1.conda"]["name"] != "acme-tool" {
		t.Fatalf("the document %s", doc)
	}
	got, info, err := readAll(t, string(doc), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if info.Subdir != "linux-64" || len(got) != 3 || got[0].Type != condapkg.TarBz2 || got[2].Type != condapkg.Conda {
		t.Fatalf("read %+v %+v", got, info)
	}
	for i, e := range got {
		if e.File != recs[i].file || string(e.Record) != recs[i].record {
			t.Errorf("record %d: %s %s", i, e.File, e.Record)
		}
	}

	t.Run("R-CONDA-007 a .tar.bz2 after a .conda is the caller's error", func(t *testing.T) {
		w := repodata.NewWriter(io.Discard, "noarch")
		_ = w.Add(condapkg.Conda, "a-1-0.conda", []byte(`{}`))
		if err := w.Add(condapkg.TarBz2, "a-1-0.tar.bz2", []byte(`{}`)); err == nil {
			t.Fatal("written")
		}
	})

	t.Run("R-CONDA-007 an upstream's document: indented, info last, members Quader does not know", func(t *testing.T) {
		doc := `{
  "packages.conda": {
    "b-1-0.conda": {
      "name": "b", "depends": ["x \"quoted\" }"],
      "nested": {"a": [1, {"b": null}]}
    }
  },
  "removed": ["old-1-0.tar.bz2"],
  "signatures": {"b-1-0.conda": {"k": "v"}},
  "repodata_version": 1,
  "packages": {},
  "info": {"subdir": "osx-arm64", "base_url": "https://files.example.org/osx-arm64/", "platform": "osx"}
}
`
		got, info, err := readAll(t, doc, untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || string(got[0].Record) != `{"name":"b","depends":["x \"quoted\" }"],"nested":{"a":[1,{"b":null}]}}` ||
			info.Subdir != "osx-arm64" || info.BaseURL != "https://files.example.org/osx-arm64/" {
			t.Fatalf("read %+v %+v", got, info)
		}
	})
}

// TestR_CONDA_007_TheClassicReaderRefuses: the reader holds a document to its bounds and its form without ever holding the document:
// a record past its bound, nesting past the bound, a stream past its bound, a section named twice, data after the end, a record that
// is no object, a document cut short. Unit tier, documents of a few hundred bytes to 300 KB, milliseconds.
func TestR_CONDA_007_TheClassicReaderRefuses(t *testing.T) {
	big := `{"packages":{"a-1-0.tar.bz2":{"x":"` + strings.Repeat("y", repodata.MaxRawRecordBytes) + `"}}}`
	deep := `{"packages":{"a-1-0.tar.bz2":` + strings.Repeat("[", 10) + strings.Repeat("]", 10) + `}}`
	skippedDeep := `{"other":` + strings.Repeat("[", 10) + strings.Repeat("]", 10) + `}`
	for name, c := range map[string]struct {
		doc     string
		l       untrusted.Limits
		tooLong bool
	}{
		"a record past its bound":         {big, untrusted.Limits{}, true},
		"a record nested too deep":        {deep, untrusted.Limits{JSONDepth: 5}, true},
		"a member passed over too deep":   {skippedDeep, untrusted.Limits{JSONDepth: 5}, true},
		"a stream past its bound":         {`{"packages":{}}   `, untrusted.Limits{StreamBytes: 10}, true},
		"packages twice":                  {`{"packages":{},"packages":{}}`, untrusted.Limits{}, false},
		"info twice":                      {`{"info":{},"info":{}}`, untrusted.Limits{}, false},
		"data after the end":              {`{"packages":{}} {}`, untrusted.Limits{}, false},
		"a record that is a list":         {`{"packages":{"a-1-0.tar.bz2":[1]}}`, untrusted.Limits{}, false},
		"a record that is not JSON":       {`{"packages":{"a-1-0.tar.bz2":{"a":tru}}}`, untrusted.Limits{}, false},
		"a section that is a list":        {`{"packages":[]}`, untrusted.Limits{}, false},
		"members without a comma":         {`{"packages":{"a-1-0.tar.bz2":{} "b-1-0.tar.bz2":{}}}`, untrusted.Limits{}, false},
		"a document cut short":            {`{"packages":{"a-1-0.tar.bz2":{"a":1}`, untrusted.Limits{}, false},
		"a name that is no string":        {`{"packages":{1:{}}}`, untrusted.Limits{}, false},
		"an info that is no object":       {`{"info":"noarch"}`, untrusted.Limits{}, false},
		"a document that is no object":    {`[]`, untrusted.Limits{}, false},
		"an empty stream":                 {``, untrusted.Limits{}, false},
		"a string that does not end":      {`{"packages":{"a-1-0.tar.bz2":{"a":"b}}}`, untrusted.Limits{}, false},
		"a name longer than its bound":    {`{"` + strings.Repeat("k", 2000) + `":1}`, untrusted.Limits{}, true},
		"an info longer than its bound":   {`{"info":{"subdir":"` + strings.Repeat("k", 70_000) + `"}}`, untrusted.Limits{}, true},
		"a literal that is no JSON value": {`{"removed":@}`, untrusted.Limits{}, false},
	} {
		_, _, err := readAll(t, c.doc, c.l)
		if c.tooLong && !untrusted.IsTooLarge(err) || !c.tooLong && !untrusted.IsRefused(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// FuzzR_CONDA_007_ReadClassic: the streaming reader ends every input with records, io.EOF or a refusal, and never panics.
func FuzzR_CONDA_007_ReadClassic(f *testing.F) {
	f.Add(`{"info":{"subdir":"noarch"},"packages":{"a-1-0.tar.bz2":{"name":"a"}},"packages.conda":{},"removed":[],"repodata_version":1}`)
	f.Add(`{"packages":{"a-1-0.tar.bz2":{"x":"\"}"}}}`)
	f.Fuzz(func(t *testing.T, doc string) {
		got, _, _ := readAll(t, doc, untrusted.Limits{JSONDepth: 16})
		for _, e := range got {
			if !json.Valid(e.Record) {
				t.Fatalf("a record that is not JSON: %q", e.Record)
			}
		}
	})
}

// FuzzR_CONDA_013_NoAddressPasses: a JSON document that passes the check for addresses holds none in the tree another reader builds of it.
func FuzzR_CONDA_013_NoAddressPasses(f *testing.F) {
	f.Add(`{"info":{"subdir":"noarch"},"packages":{"a-1-0.tar.bz2":{"name":"a","url":""}},"v3":{"whl":{"a-1-0":{"urls":[],"x":["url"]}}}}`)
	f.Add(`{"packages":{"a-1-0.tar.bz2":{"\u0075rl" : [ "https://cdn.example.test/"]}},"base_url":null}`)
	f.Fuzz(func(t *testing.T, doc string) {
		var top map[string]any
		if repodata.NewReader(iotest.HalfReader(strings.NewReader(doc)), untrusted.Limits{}).CheckAddresses() != nil || json.Unmarshal([]byte(doc), &top) != nil {
			return
		}
		for _, sec := range []string{"packages", "packages.conda"} {
			recs, _ := top[sec].(map[string]any)
			for _, r := range recs { // the keys are file names, not members
				if holdsAddress(r) {
					t.Fatalf("a record's address passed: %q", doc)
				}
			}
			delete(top, sec)
		}
		if holdsAddress(top) {
			t.Fatalf("an address passed: %q", doc)
		}
	})
}

func holdsAddress(v any) bool {
	switch v := v.(type) {
	case []any:
		return slices.ContainsFunc(v, holdsAddress)
	case map[string]any:
		for k, x := range v {
			if s := fmt.Sprint(x); (k == "url" || k == "urls" || k == "base_url") && x != nil && s != "" && s != "[]" && s != "map[]" || holdsAddress(x) {
				return true
			}
		}
	}
	return false
}
