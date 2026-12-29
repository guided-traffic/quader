package pypi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// The twin's part of the version's facts (Store.PutVersionFacts, VersionAttributes, CoreMetadata): it records what the hook wrote and
// reads nothing back; viewTwin answers the reads of the view.

// factsCall is one PutVersionFacts the hook made.
type factsCall struct {
	version        int64
	requiresPython string
	requiresDist   []string
}

// factsWritten holds the calls by twin.
var factsWritten sync.Map

func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, version int64, requiresPython string, requiresDist []string) error {
	calls, _ := factsWritten.LoadOrStore(t, &[]factsCall{})
	t.mu.Lock()
	defer t.mu.Unlock()
	*calls.(*[]factsCall) = append(*calls.(*[]factsCall), factsCall{version, requiresPython, requiresDist})
	return nil
}

func (t *twin) factsCalls() []factsCall {
	calls, ok := factsWritten.Load(t)
	if !ok {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(*calls.(*[]factsCall))
}

func (t *twin) VersionAttributes(context.Context, []int64) (map[int64][]byte, error) {
	return map[int64][]byte{}, nil
}

func (t *twin) CoreMetadata(context.Context, int64) ([]byte, bool, error) { return nil, false, nil }

func (t *twin) VersionFiles(context.Context, []int64) (map[int64]rows.VersionFiles, error) {
	return map[int64]rows.VersionFiles{}, nil
}

// viewTwin is the twin with the stored attributes and core metadata of versions: a version in meta holds a file its core metadata is read
// from, one absent from it none (a remote's wheel whose .metadata no client fetched).
type viewTwin struct {
	*twin
	attrs map[int64][]byte
	meta  map[int64][]byte
}

func (v viewTwin) VersionAttributes(_ context.Context, ids []int64) (map[int64][]byte, error) {
	out := map[int64][]byte{}
	for _, id := range ids {
		if a, ok := v.attrs[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}

func (v viewTwin) CoreMetadata(_ context.Context, id int64) ([]byte, bool, error) {
	m, ok := v.meta[id]
	return m, ok, nil
}

func (v viewTwin) VersionFiles(_ context.Context, ids []int64) (map[int64]rows.VersionFiles, error) {
	out := map[int64]rows.VersionFiles{}
	for _, id := range ids {
		if _, ok := v.meta[id]; ok {
			out[id] = rows.VersionFiles{Wheel: true, Readable: true}
		}
	}
	return out, nil
}

// ports hands the view its data port.
type ports struct{ st Store }

func (p ports) FormatData(formats.ID) any { return p.st }

// richMeta is a core metadata file of about 700 bytes with every field the view reads, and a Markdown description in the body.
const richMeta = `Metadata-Version: 2.4
Name: Acme.Tools
Version: 2.0.0
Summary: Tools for the Acme project
Keywords: acme,tools, cli
Home-page: https://acme.example/
Author: Ada Lovelace
Maintainer: Grace Hopper
License-Expression: MIT OR Apache-2.0
Project-URL: Source, https://git.example/acme/tools
Project-URL: Documentation, https://docs.acme.example/
Project-URL: Homepage, https://acme.example/
Requires-Python: >=3.9,<4
Requires-Dist: requests (>=2.8.1,<3)
Requires-Dist: rich[jupyter]>=13; extra == "pretty"
Requires-Dist: acme-core @ https://files.acme.example/acme_core-1.0-py3-none-any.whl
Provides-Extra: pretty
Description-Content-Type: text/markdown; charset=UTF-8; variant=GFM

# Acme Tools

Run ` + "`acme`" + `.
`

// richWheel is a wheel of Acme.Tools 2.0.0 that carries richMeta.
func richWheel(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, e := range [][2]string{{"acme_tools/__init__.py", "\n"}, {"acme_tools-2.0.0.dist-info/METADATA", richMeta}} {
		w, err := zw.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, e[1])
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestR_PYPI_021_AVersionIsDescribedByItsFirstFilesCoreMetadata: the upload of a wheel records its facts as the version's attributes
// and writes its runtime and dependencies; the view reads the summary and the keywords for a list, the license, Requires-Python, the
// dependencies with their extras and markers as written, the project links and the README's media type for the version's page, and the
// README from the stored core metadata. A version without attributes is not described. A wheel of about 900 bytes, milliseconds.
func TestR_PYPI_021_AVersionIsDescribedByItsFirstFilesCoreMetadata(t *testing.T) {
	h := newHost()
	if err := uploadFile("Acme.Tools", "2.0.0", "acme_tools-2.0.0-py3-none-any.whl", richWheel(t))(h); err != nil {
		t.Fatal(err)
	}
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), "acme-tools")
	if err != nil || len(vs) != 1 {
		t.Fatalf("versions: %v %v", vs, err)
	}
	v := vs[0]
	deps := []string{
		"requests (>=2.8.1,<3)", `rich[jupyter]>=13; extra == "pretty"`, "acme-core @ https://files.acme.example/acme_core-1.0-py3-none-any.whl",
	}
	calls := twinOf(h).factsCalls()
	if len(calls) != 1 || calls[0].version != int64(v.ID) || calls[0].requiresPython != ">=3.9,<4" || !slices.Equal(calls[0].requiresDist, deps) {
		t.Fatalf("the facts written: %+v", calls)
	}
	if strings.Contains(string(v.Attributes), "Acme Tools\n") {
		t.Fatalf("the attributes carry the README: %s", v.Attributes)
	}

	st := viewTwin{twin: twinOf(h), attrs: map[int64][]byte{int64(v.ID): v.Attributes}, meta: map[int64][]byte{int64(v.ID): []byte(richMeta)}}
	view := New().View()
	ask := []formats.ViewVersion{{ID: v.ID, Repo: h.Ref(), Package: "acme-tools", Version: v.Version}, {ID: v.ID + 1000, Package: "gone"}}
	list, err := view.Describe(context.Background(), ports{st}, ask, formats.ViewSummary, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := list[v.ID]; d.Description != "Tools for the Acme project" || !slices.Equal(d.Keywords, []string{"acme", "tools", "cli"}) ||
		d.Metadata != nil || d.Readme != "" || len(list) != 1 {
		t.Fatalf("the summary: %+v", list)
	}

	page, err := view.Describe(context.Background(), ports{st}, ask[:1], formats.ViewSummary|formats.ViewDetails|formats.ViewReadme, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := page[v.ID]
	if !slices.Equal(d.Licenses, []string{"MIT OR Apache-2.0"}) || !d.HasReadme || d.Readme != "# Acme Tools\n\nRun `acme`." || d.ReadmeText {
		t.Fatalf("the page: %+v", d)
	}
	want := map[string]any{
		"requiresPython": ">=3.9,<4", "author": "Ada Lovelace", "maintainer": "Grace Hopper", "readmeContentType": "text/markdown",
		"dependencies": deps, "extras": []string{"pretty"},
		"projectUrls": []map[string]string{
			{"label": "Homepage", "url": "https://acme.example/"},
			{"label": "Source", "url": "https://git.example/acme/tools"},
			{"label": "Documentation", "url": "https://docs.acme.example/"},
		},
	}
	if !reflect.DeepEqual(d.Metadata, want) {
		t.Fatalf("the metadata:\n%#v\nwant\n%#v", d.Metadata, want)
	}
}

// TestR_PYPI_021_AReadmeOfAnotherMarkupIsShownAsText: a description of Markdown is rendered, one of reStructuredText, of plain text or of
// no named type (text/x-rst, the core metadata's default) is shown as written (ViewData.ReadmeText). Strings, microseconds.
func TestR_PYPI_021_AReadmeOfAnotherMarkupIsShownAsText(t *testing.T) {
	for ct, want := range map[string]bool{
		"text/markdown": true, "text/markdown; charset=UTF-8; variant=GFM": true, "Text/Markdown ": true,
		"text/x-rst": false, "text/plain": false, "text/plain; charset=UTF-8": false, "": false,
	} {
		if got := markdown(ct); got != want {
			t.Errorf("markdown(%q) = %v, want %v", ct, got, want)
		}
	}
}

// TestR_PYPI_021_AReadmeIsAnnouncedOnlyWhereAStoredFileHoldsIt: a remote's version is described from its wheel's METADATA when the
// wheel is fetched, but its page reads the README from a stored file: the wheel's .metadata once a client fetched it, or a tar.gz source
// distribution. Without one the version's page announces no README and reads none; with one it announces and reads it. The other
// details are the same either way. The attributes of a core metadata file of about 700 bytes, milliseconds.
func TestR_PYPI_021_AReadmeIsAnnouncedOnlyWhereAStoredFileHoldsIt(t *testing.T) {
	m, err := dist.ParseMetadata([]byte(richMeta))
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := json.Marshal(attributesOf(m))
	if err != nil {
		t.Fatal(err)
	}
	const id = formats.VersionID(7)
	ask := []formats.ViewVersion{{ID: id, Package: "acme-tools", Version: "2.0.0"}}
	for _, c := range []struct {
		name   string
		meta   map[int64][]byte
		readme string
	}{
		{"the wheel alone, its .metadata not fetched", nil, ""},
		{"the wheel and its stored .metadata", map[int64][]byte{int64(id): []byte(richMeta)}, "# Acme Tools\n\nRun `acme`."},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := viewTwin{twin: newTwin(), attrs: map[int64][]byte{int64(id): attrs}, meta: c.meta}
			view := New().View()
			page, err := view.Describe(context.Background(), ports{st}, ask, formats.ViewSummary|formats.ViewDetails|formats.ViewFacts, nil)
			if err != nil {
				t.Fatal(err)
			}
			d := page[id]
			if d.HasReadme != (c.readme != "") || d.Readme != "" || d.Metadata["readmeContentType"] != "text/markdown" ||
				d.Metadata["requiresPython"] != ">=3.9,<4" {
				t.Fatalf("the page: %+v", d)
			}
			readme, err := view.Describe(context.Background(), ports{st}, ask, formats.ViewDetails|formats.ViewReadme, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := readme[id]; got.Readme != c.readme || got.HasReadme != (c.readme != "") {
				t.Fatalf("the README: %+v", got)
			}
		})
	}
}
