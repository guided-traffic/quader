package repodata_test

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// without is doc without the part that names other channels, read and copied as a remote serves it.
func without(t testing.TB, doc string, feed func(io.Reader) io.Reader) (string, repodata.Span) {
	t.Helper()
	s, err := repodata.FindRelations(feed(strings.NewReader(doc)), untrusted.Limits{})
	if err != nil {
		t.Fatalf("%s: %v", doc, err)
	}
	var out bytes.Buffer
	if err := repodata.CopyWithout(&out, feed(strings.NewReader(doc)), s); err != nil {
		t.Fatalf("%s: %v", doc, err)
	}
	return out.String(), s
}

func asIs(r io.Reader) io.Reader { return r }

// TestR_CONDA_013_AClassicIndexNamesNoOtherChannel: a classic index is copied without its info's channel_relations, wherever the member
// and the info stand and whatever kind it is, every other byte as the upstream wrote it. Unit tier, documents of about 300 bytes, fed whole
// and one byte at a time, microseconds.
func TestR_CONDA_013_AClassicIndexNamesNoOtherChannel(t *testing.T) {
	// The records hold the same text as a member, as a value and inside a string, and the sections behind them are not Quader's.
	const (
		rest = `"packages":{"a-1-0.tar.bz2":{"channel_relations":{"base":"../x"},"summary":"\"info\":{\"channel_relations\":1}"}},` +
			`"packages.conda":{},"removed":["b-1-0.conda"],"repodata_version":2,"v3":{"channel_relations":{"base":"../y"}}`
		rel = `"channel_relations":{"base":"../conda-forge"}`
		// A member that names packages of the channel itself passes (Q-CONDA-87).
		detectors = `"virtual_package_detectors": {"acme-detect": ["__acme", "__acme_abi"]}`
	)
	first := func(info string) string { return `{"info":` + info + `,` + rest + `}` }
	last := func(info string) string { return `{` + rest + `,"info":` + info + `}` }
	pretty := func(info string) string { return "{\n  \"info\": " + info + ",\n  \"packages\": {}\n}\n" }
	for _, c := range []struct{ name, doc, want string }{
		{"the first member", first(`{` + rel + `,"subdir":"noarch"}`), first(`{"subdir":"noarch"}`)},
		{"the last member", first(`{"subdir":"noarch",` + rel + `}`), first(`{"subdir":"noarch"}`)},
		{"between two", first(`{"subdir":"noarch",` + rel + `,"x":[1,{"y":2}]}`), first(`{"subdir":"noarch","x":[1,{"y":2}]}`)},
		{"beside the channel's detectors", first(`{"subdir":"noarch",` + rel + `,` + detectors + `}`), first(`{"subdir":"noarch",` + detectors + `}`)},
		{"alone", first(`{` + rel + `}`), first(`{}`)},
		{"the info behind the records", last(`{"subdir":"noarch",` + rel + `}`), last(`{"subdir":"noarch"}`)},
		{"a text", first(`{"channel_relations":"../sib","subdir":"noarch"}`), first(`{"subdir":"noarch"}`)},
		{"a number", first(`{"subdir":"noarch","channel_relations":-1.5e3}`), first(`{"subdir":"noarch"}`)},
		{"null", first(`{"channel_relations":null}`), first(`{}`)},
		{"its name spelled with an escape", first(`{"channel\u005frelati\u006Fns":{"base":"../sib"},"subdir":"noarch"}`), first(`{"subdir":"noarch"}`)},
		{"a value that holds what ends one", first(`{"channel_relations":{"base":"../a\"},}"} , "subdir":"noarch"}`), first(`{ "subdir":"noarch"}`)},
		{
			"indented, the first member",
			pretty("{\n    \"channel_relations\": {\n      \"base\": \"../sib\"\n    },\n    \"subdir\": \"noarch\"\n  }"),
			pretty("{\n    \"subdir\": \"noarch\"\n  }"),
		},
		{
			"indented, the last member",
			pretty("{\n    \"subdir\": \"noarch\",\n    \"channel_relations\": {\n      \"base\": \"../sib\"\n    }\n  }"),
			pretty("{\n    \"subdir\": \"noarch\"\n  }"),
		},
		{"none", first(`{"subdir":"noarch"}`), ""},
		{"none, the info behind the records", last(`{"subdir":"noarch"}`), ""},
		{"the name in another letter case, and deeper", first(`{"Channel_Relations":1,"x":{"channel_relations":2}}`), ""},
		{"an empty info", first(`{}`), ""},
		{"no info", `{` + rest + `}`, ""},
	} {
		for how, feed := range map[string]func(io.Reader) io.Reader{"whole": asIs, "by the byte": iotest.OneByteReader} {
			want := c.want
			if want == "" {
				want = c.doc
			}
			got, s := without(t, c.doc, feed)
			if got != want || (s == repodata.Span{}) != (c.want == "") {
				t.Errorf("%s, %s: %+v\n%s\nwant\n%s", c.name, how, s, got, want)
			}
			if err := repodata.NewReader(strings.NewReader(got), untrusted.Limits{}).CheckAddresses(); err != nil {
				t.Errorf("%s, %s: the copy is no index a remote stores: %v", c.name, how, err)
			}
		}
	}

	t.Run("R-CONDA-013 an info that comes first is found in the document's head", func(t *testing.T) {
		head := strings.NewReader(`{"info":{"subdir":"noarch"},` + strings.Repeat(" ", 100_000))
		_, err := repodata.FindRelations(io.MultiReader(head, iotest.ErrReader(io.ErrUnexpectedEOF)), untrusted.Limits{})
		if err != nil || head.Len() == 0 {
			t.Errorf("the read went on behind the info: %d bytes left, %v", head.Len(), err)
		}
	})
	t.Run("R-CONDA-013 what no remote stores is refused", func(t *testing.T) {
		for _, doc := range []string{
			`{"info":{"channel_relations":1,"channel_relations":2}}`, `{"info":[]}`, `{"info":{"subdir":"noarch"`, `{"packages":{}`, `[]`, ``,
		} {
			if s, err := repodata.FindRelations(strings.NewReader(doc), untrusted.Limits{}); !untrusted.IsRefused(err) {
				t.Errorf("%s: %+v, %v", doc, s, err)
			}
		}
	})
}

// FuzzR_CONDA_013_NoRelationPasses: of a document a remote stores, the copy is one too, and the tree another reader builds of it is the
// document's without the info's channel_relations.
func FuzzR_CONDA_013_NoRelationPasses(f *testing.F) {
	f.Add(`{"info":{"subdir":"noarch", "channel_relations" : {"base":"../a"} },"packages":{"a-1-0.tar.bz2":{"name":"a"}}}`)
	f.Add(`{"packages":{},"info":{"channel\u005frelations":"}","x":1}}`)
	f.Fuzz(func(t *testing.T, doc string) {
		var want map[string]any
		if repodata.NewReader(strings.NewReader(doc), untrusted.Limits{}).CheckAddresses() != nil || json.Unmarshal([]byte(doc), &want) != nil {
			return
		}
		if info, ok := want["info"].(map[string]any); ok {
			delete(info, "channel_relations")
		}
		out, _ := without(t, doc, iotest.HalfReader)
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%q became %q: %v", doc, out, err)
		}
		a, _ := json.Marshal(got)
		if b, _ := json.Marshal(want); !bytes.Equal(a, b) {
			t.Fatalf("%q became %q", doc, out)
		}
		if err := repodata.NewReader(strings.NewReader(out), untrusted.Limits{}).CheckAddresses(); err != nil {
			t.Fatalf("%q became %q: %v", doc, out, err)
		}
	})
}
