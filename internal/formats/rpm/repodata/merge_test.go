package repodata_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
)

func cand(name, evr, arch, id string) repodata.Candidate {
	return repodata.Candidate{Name: name, Arch: arch, EVR: rpmver.ParseEVR(evr), PkgID: id}
}

// A <NEVRA> comes from the first member that has it, a claimed name from its claimer alone, a file once; filelists and other follow.
func TestR_RPM_019_MergeChoosesByNEVRAAndClaims(t *testing.T) {
	m := repodata.NewMerge(func(name string) (int, bool) { return 1, name == "claimed" })
	steps := []struct {
		member int
		c      repodata.Candidate
		want   bool
	}{
		{0, cand("a", "1.0-1", "x86_64", "id1"), true},
		{0, cand("a", "1.0-1", "aarch64", "id2"), true},       // another arch: another <NEVRA>
		{0, cand("claimed", "1.0-1", "noarch", "id3"), false}, // member 1 claims it
		{1, cand("a", "0:1.0-1", "x86_64", "id4"), false},     // the same <NEVRA>: the first member's
		{1, cand("a", "1.0-2", "x86_64", "id5"), true},
		{1, cand("claimed", "1.0-1", "noarch", "id6"), true},
		{1, cand("b", "1.0-1", "noarch", "id1"), false}, // a file member 0 already gave
	}
	for _, s := range steps {
		if got := m.Take(s.member, s.c); got != s.want {
			t.Errorf("Take(%d, %+v) = %v, want %v", s.member, s.c, got, s.want)
		}
	}
	if m.Count() != 4 || !m.Chosen(0, "id1") || m.Chosen(1, "id1") || m.Chosen(1, "id4") || !m.Chosen(1, "id6") {
		t.Errorf("Chosen does not follow Take: count %d", m.Count())
	}
}

// noneLeft fails the test for an element the merge leaves out.
func noneLeft(t *testing.T) func(error) {
	return func(why error) { t.Errorf("an element is left out: %v", why) }
}

func readers(docs ...string) []repodata.Document {
	var rs []repodata.Document
	for _, d := range docs {
		rs = append(rs, func() (io.Reader, error) { return strings.NewReader(d), nil })
	}
	return rs
}

func TestR_RPM_020_MergeUpdateinfo(t *testing.T) {
	a := `<?xml version="1.0"?><updates><update type="security"><id>RLSA-1</id><title>one</title></update>` +
		`<update type="bugfix"><id>RLBA-2</id></update></updates>`
	b := `<updates>
  <update type="security"><id>RLSA-1</id><title>other</title></update>
  <update type="enhancement"><id>X-3</id><references><reference href="https://example.com/?a=1&amp;b=2"/></references></update>
</updates>`
	out, err := repodata.MergeUpdateinfo(readers(a, b), repodata.DefaultLimits(), noneLeft(t))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Update []struct {
			ID    string `xml:"id"`
			Title string `xml:"title"`
		} `xml:"update"`
	}
	if err := xml.Unmarshal(out, &doc); err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	if len(doc.Update) != 3 || doc.Update[0].Title != "one" || doc.Update[2].ID != "X-3" || !bytes.Contains(out, []byte("a=1&amp;b=2")) {
		t.Errorf("merged:\n%s", out)
	}
	if _, err := repodata.MergeUpdateinfo(readers(`<updates><update><id>a</id></update>`), repodata.DefaultLimits(), noneLeft(t)); !errors.Is(err, repodata.ErrInvalid) {
		t.Errorf("a cut document: %v", err)
	}
}

func TestR_RPM_020_MergeComps(t *testing.T) {
	a := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE comps PUBLIC "-//Red Hat, Inc.//DTD Comps info//EN" "comps.dtd">
<comps>
  <group><id>core</id><name>Core</name><packagelist><packagereq>bash</packagereq></packagelist></group>
  <environment><id>minimal</id></environment>
  <langpacks><match name="a" install="a-%s"/></langpacks>
</comps>`
	b := `<comps><group><id>core</id><name>Other core</name></group><group><id>tools</id></group>` +
		`<category><id>base</id></category><langpacks><match name="b" install="b-%s"/></langpacks></comps>`
	out, err := repodata.MergeComps(readers(a, b), repodata.DefaultLimits(), noneLeft(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<name>Core</name>", "<id>tools</id>", "<id>minimal</id>", "<id>base</id>", `name="a"`} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("merged lacks %s:\n%s", want, out)
		}
	}
	for _, not := range []string{"Other core", `name="b"`} {
		if bytes.Contains(out, []byte(not)) {
			t.Errorf("merged holds %s:\n%s", not, out)
		}
	}
	if err := xml.Unmarshal(out, new(struct{})); err != nil {
		t.Errorf("not well-formed: %v", err)
	}
}

func TestR_RPM_020_MergeModules(t *testing.T) {
	a := `---
document: modulemd
version: 2
data:
  name: nodejs
  stream: 20
  version: 8100020240101
  context: abc
  arch: x86_64
...
---
document: modulemd-defaults
version: 1
data:
  module: nodejs
  stream: 20
...
`
	b := `--- 
document: modulemd
version: 2
data: {name: nodejs, stream: "20", version: 8100020240101, context: abc, arch: x86_64, summary: other}
...
---
document: modulemd
version: 2
data: {name: nodejs, stream: "22", version: 1, context: abc, arch: x86_64}
---
document: modulemd-defaults
version: 1
data: {module: nodejs, stream: 22}
`
	out, err := repodata.MergeModules(t.Context(), readers(a, b), repodata.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(out))
	var kinds []string
	for {
		var d struct {
			Document string `yaml:"document"`
			Data     struct {
				Stream  string `yaml:"stream"`
				Summary string `yaml:"summary"`
			} `yaml:"data"`
		}
		if err := dec.Decode(&d); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("%v:\n%s", err, out)
		}
		if d.Data.Summary != "" {
			t.Errorf("the second member's copy of a stream was kept:\n%s", out)
		}
		kinds = append(kinds, d.Document+":"+d.Data.Stream)
	}
	if strings.Join(kinds, " ") != "modulemd:20 modulemd-defaults:20 modulemd:22" {
		t.Errorf("documents %v:\n%s", kinds, out)
	}
	if _, err := repodata.MergeModules(t.Context(), readers("---\n- a list\n"), repodata.DefaultLimits()); !errors.Is(err, repodata.ErrInvalid) {
		t.Errorf("a document that is no mapping: %v", err)
	}
}
