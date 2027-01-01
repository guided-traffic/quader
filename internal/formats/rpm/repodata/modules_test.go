package repodata_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/workmem"
)

// treeLedger is a memory guard that records what a parse charges and gives back.
type treeLedger struct {
	charges    int
	held, peak int64
	refuse     error
}

func (l *treeLedger) ChargeWork(_ context.Context, n int64) (func(), error) {
	if l.refuse != nil {
		return nil, l.refuse
	}
	l.charges++
	l.held += n
	l.peak = max(l.peak, l.held)
	return func() { l.held -= n }, nil
}

// readModules reads doc both ways a modules file is read: as an upload and as a virtual repository's member.
func readModules(ctx context.Context, doc string, lim repodata.Limits) map[string]error {
	_, merge := repodata.MergeModules(ctx, readers(doc), lim)
	return map[string]error{"the upload": repodata.CheckAttached(ctx, repodata.NameModules, strings.NewReader(doc), lim), "the merge": merge}
}

// R-RPM-011 and R-RPM-020 (Q-RPM-210): what a modules file may cost is decided before the YAML module sees a document. A list of 200,000
// entries in 400 KB is refused uncharged, so no tree of it was built; a stream that names 5,000 artifacts, over twice the largest of a
// distribution, passes; the trees of three documents are charged one at a time and given back. 400 KB and 150 KB, milliseconds.
func TestR_RPM_011_AModuleDocumentIsBoundedBeforeItIsParsed(t *testing.T) {
	lim := repodata.DefaultLimits()
	stream := func(name string, artifacts int) string {
		return "---\ndocument: modulemd\nversion: 2\ndata:\n  name: " + name + "\n  stream: 1\n  artifacts:\n    rpms:\n" +
			strings.Repeat("    - quader-0:1.0-1.x86_64\n", artifacts) + "...\n"
	}
	read := func(doc string, lim repodata.Limits) (treeLedger, map[string]error) {
		var l treeLedger
		errs := readModules(workmem.With(t.Context(), &l), doc, lim)
		return l, errs
	}

	l, got := read("---\ndocument: modulemd\ndata: {name: a, x: ["+strings.Repeat("a,", 200_000)+"]}\n", lim)
	for who, err := range got {
		if !errors.Is(err, repodata.ErrInvalid) {
			t.Errorf("a list of 200,000 entries, %s: %v; want ErrInvalid", who, err)
		}
	}
	if l.charges != 0 {
		t.Errorf("a list of 200,000 entries was charged %d times; want none, since no tree is built", l.charges)
	}

	l, got = read(stream("a", 5000), lim)
	for who, err := range got {
		if err != nil {
			t.Errorf("a stream of 5,000 artifacts, %s: %v", who, err)
		}
	}
	one := l.peak
	if l.charges != 2 || l.held != 0 || one < 5000*256 {
		t.Errorf("a stream of 5,000 artifacts: %d charges, %d bytes at once, %d held afterwards", l.charges, one, l.held)
	}
	if l, _ = read(stream("a", 5000)+stream("b", 100)+stream("c", 100), lim); l.charges != 6 || l.peak != one || l.held != 0 {
		t.Errorf("three documents: %d charges, %d bytes at once, %d held afterwards; want the largest document's %d alone", l.charges, l.peak, l.held, one)
	}

	lim.ModuleBytes = 200
	if _, got = read(stream("a", 1), lim); got["the upload"] != nil || got["the merge"] != nil {
		t.Errorf("a document within the bound of its bytes: %v", got)
	}
	for label, doc := range map[string]string{
		"a document of many lines past the bound": stream("a", 10),
		"a comment past the bound":                "---\n#" + strings.Repeat("x", 300) + "\ndocument: modulemd\n",
	} {
		if _, got = read(doc, lim); !errors.Is(got["the upload"], repodata.ErrInvalid) || !errors.Is(got["the merge"], repodata.ErrInvalid) {
			t.Errorf("%s: %v; want ErrInvalid", label, got)
		}
	}
}

// R-RPM-011 and R-RPM-020 (Q-RPM-210): the kind and the identity of a document are values as they are written, each named once, and no
// document passes unread behind another. A key Quader does not read may repeat: a check for it would compare every key with every other.
// The guard's refusal and the end of the request are no fault of the file. Bytes, and one value of 64 KiB; microseconds.
func TestR_RPM_011_AModuleDocumentsIdentityIsPlainValues(t *testing.T) {
	lim := repodata.DefaultLimits()
	for label, doc := range map[string]string{
		"a name that is a mapping":              "document: modulemd\ndata: {name: {a: b}}\n",
		"a stream that is a list":               "document: modulemd\ndata: {name: a, stream: [b]}\n",
		"a kind that is a list":                 "document: [modulemd]\n",
		"an arch that is an alias":              "document: modulemd\ndata: {name: &x a, arch: *x}\n",
		"a merge key":                           "document: modulemd\nx: &x {name: a}\ndata: {<<: *x}\n",
		"a name twice":                          "document: modulemd\ndata: {name: a, name: b}\n",
		"a kind twice":                          "document: modulemd\ndocument: modulemd\n",
		"data that is a list":                   "document: modulemd\ndata: [name]\n",
		"a context past the bound of a value":   "document: modulemd\ndata: {context: " + strings.Repeat("c", lim.StringBytes+1) + "}\n",
		"a document behind a marker and spaces": "document: modulemd\n... \n---\t\ndocument: other\n",
		"UTF-16":                                "\xff\xfe" + strings.Join(strings.Split("document: modulemd\n", ""), "\x00") + "\x00",
	} {
		for who, err := range readModules(t.Context(), doc, lim) {
			if !errors.Is(err, repodata.ErrInvalid) {
				t.Errorf("%s, %s: %v; want ErrInvalid", label, who, err)
			}
		}
	}
	for label, doc := range map[string]string{
		"a document without data":                "document: modulemd\n",
		"empty data":                             "document: modulemd\ndata:\n",
		"an unterminated last line, CRLF before": "---\r\ndocument: modulemd\r\n...\r\n# a comment alone\n---\ndocument: modulemd-defaults",
		"another key twice":                      "document: modulemd\ndata: {x: 1, x: 2}\n",
	} {
		for who, err := range readModules(t.Context(), doc, lim) {
			if err != nil {
				t.Errorf("%s, %s: %v", label, who, err)
			}
		}
	}

	busy := errors.New("the replica is busy")
	for who, err := range readModules(workmem.With(t.Context(), &treeLedger{refuse: busy}), "document: modulemd\n", lim) {
		if !errors.Is(err, busy) {
			t.Errorf("the memory guard's refusal, %s: %v", who, err)
		}
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for who, err := range readModules(ended, "document: modulemd\n", lim) {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the end of the request, %s: %v", who, err)
		}
	}
}

// R-RPM-020 (Q-RPM-39, Q-RPM-210): the first document of an identity is kept, each value of it as it is written: 1.10 and 1.1 are two
// streams, 20 and "20" one; a document of an unknown kind is kept once per content. Bytes, microseconds.
func TestR_RPM_020_ModulesAreMergedByTheirWrittenIdentity(t *testing.T) {
	out, err := repodata.MergeModules(t.Context(), readers(
		"---\ndocument: modulemd\ndata: {name: a, stream: 1.10, summary: first}\n...\n---\ndocument: new-kind\nx: 1\n",
		"---\ndocument: modulemd\ndata: {name: a, stream: 1.1, summary: second}\n---\ndocument: modulemd\ndata: {name: a, stream: \"1.10\", summary: third}\n"+
			"---\ndocument: new-kind\nx: 1\n---\ndocument: new-kind\nx: 2\n",
	), repodata.DefaultLimits())
	const want = "---\ndocument: modulemd\ndata: {name: a, stream: 1.10, summary: first}\n...\n---\ndocument: new-kind\nx: 1\n...\n" +
		"---\ndocument: modulemd\ndata: {name: a, stream: 1.1, summary: second}\n...\n---\ndocument: new-kind\nx: 2\n...\n"
	if err != nil || string(out) != want {
		t.Errorf("merged (%v):\n%s\nwant:\n%s", err, out, want)
	}
	gone := errors.New("the member is gone")
	if _, err := repodata.MergeModules(t.Context(), []repodata.Document{func() (io.Reader, error) { return nil, gone }}, repodata.DefaultLimits()); !errors.Is(err, gone) {
		t.Errorf("a member that does not open: %v", err)
	}
}

// R-RPM-016 and R-RPM-009 (Q-RPM-209): a package has the values a package has. A location of 1,024 bytes, an architecture of 64 and
// an epoch of 10 digits and a version and a release of 256 read, one byte more refuses the file, as does the package with which the rows pass their sum and a package
// that names an element twice, of which a client might take the other. Kilobytes, microseconds.
func TestR_RPM_016_APackageOfPrimaryHasThePlainValuesOfAPackage(t *testing.T) {
	lim := repodata.DefaultLimits()
	with := func(old, value string) string { return strings.Replace(pkg("a", ""), old, value, 1) }
	wide := func(n int) string { return strings.Repeat("1", n) }
	for label, c := range map[string]struct {
		max  int
		make func(value string) string
	}{
		"location": {1024, func(v string) string { return with("a/a.rpm", v) }},
		"arch":     {64, func(v string) string { return with("noarch", v) }},
		"epoch":    {10, func(v string) string { return with(`epoch="0"`, `epoch="`+v+`"`) }},
		"version":  {256, func(v string) string { return with(`ver="1"`, `ver="`+v+`"`) }},
		"release":  {256, func(v string) string { return with(`rel="1"`, `rel="`+v+`"`) }},
	} {
		if _, err := readRows(t, strings.NewReader(primaryOf(c.make(wide(c.max)))), lim); err != nil {
			t.Errorf("a %s of %d bytes: %v", label, c.max, err)
		}
		if _, err := readRows(t, strings.NewReader(primaryOf(c.make(wide(c.max+1)))), lim); !errors.Is(err, repodata.ErrInvalid) {
			t.Errorf("a %s of %d bytes: %v; want ErrInvalid", label, c.max+1, err)
		}
	}
	for element, second := range map[string]string{
		"name": "<name>b</name>", "arch": "<arch>src</arch>", "version": `<version epoch="0" ver="2" rel="1"/>`,
		"checksum": `<checksum type="sha256" pkgid="YES">` + strings.Repeat("b", 64) + `</checksum>`, "size": `<size package="2"/>`,
		"location": `<location xml:base="https://mirror.test/" href="b.rpm"/>`,
	} {
		if _, err := readRows(t, strings.NewReader(primaryOf(pkg("a", second))), lim); !errors.Is(err, repodata.ErrInvalid) || !strings.Contains(err.Error(), "its "+element+" twice") {
			t.Errorf("a second %s: %v; want ErrInvalid naming it", element, err)
		}
	}
	rows, err := readRows(t, strings.NewReader(primaryOf(pkg("a", ""), pkg("b", ""))), lim)
	if err != nil || len(rows) != 2 {
		t.Fatalf("two packages: %d rows, %v", len(rows), err)
	}
	lim.KeptBytes = rows[0].KeptBytes() + rows[1].KeptBytes()
	if _, err := readRows(t, strings.NewReader(primaryOf(pkg("a", ""), pkg("b", ""))), lim); err != nil {
		t.Errorf("two packages at the bound of their sum: %v", err)
	}
	lim.KeptBytes--
	if rows, err := readRows(t, strings.NewReader(primaryOf(pkg("a", ""), pkg("b", ""))), lim); !errors.Is(err, repodata.ErrInvalid) || len(rows) != 1 {
		t.Errorf("two packages past the bound of their sum: %d rows, %v; want the first alone and ErrInvalid", len(rows), err)
	}
	// a, noarch, 0, 1, 1, sha256 and its 64 digits, a/a.rpm
	if got := rows[0].KeptBytes(); got != 256+87 {
		t.Errorf("a row of 87 bytes of text counts %d bytes, want 256 more", got)
	}
}
