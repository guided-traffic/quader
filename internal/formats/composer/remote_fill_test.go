package composer

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// spooled is a fetched file as the fill hook sees it.
type spooled struct{ b []byte }

func (s spooled) Digests() formats.Digests       { return formats.Digests{} }
func (s spooled) Size() int64                    { return int64(len(s.b)) }
func (s spooled) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s.b)), nil }
func (s spooled) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s.b), nil }

// fillRead fills the remote h with the archive b at p after the fill hook read read, and returns the archive's properties.
func fillRead(t *testing.T, h *formattest.Host, p string, b, read []byte) map[string]string {
	t.Helper()
	ins, err := New().Remote().(formats.FillInspector).InspectFill(t.Context(), h.FillContext(), formats.Path{Path: p}, spooled{read})
	if err != nil {
		t.Fatalf("the hook refuses the archive: %v", err)
	}
	c, err := h.Fill(t.Context(), formats.Path{Path: p}, mediaZip, b, ins)
	if err != nil {
		t.Fatal(err)
	}
	return h.ItemProperties(c.Item.ID)
}

// zipOf is a zip with the files, each holding its own name.
func zipOf(t *testing.T, files ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range files {
		f, err := w.Create(name)
		if err == nil {
			_, err = io.WriteString(f, name)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// kitRow is the remote's row of a version of the kit's package.
func kitRow(t *testing.T, h *formattest.Host, normalized string) rows.Version {
	t.Helper()
	row, found, err := twinOf(h).Version(t.Context(), nil, h.Ref().ID, kitPackage, normalized)
	if err != nil || !found {
		t.Fatalf("the row of %s: %v %v", normalized, found, err)
	}
	return row
}

// TestR_COMPOSER_025_AFillReadsTheArchivesReadme: a fetched zip gives its version the README its composer.json names, else README.md; one
// without a composer.json where Composer looks and one of another name have no mark, since the upstream's entry describes them, and a blank
// README is none; an archive Quader's reader refuses is stored and marked with the upload's code. Of a tar archive the entry alone is
// read, which needs none of its bytes: it is staged. In process,
// archives of a few hundred bytes, milliseconds.
func TestR_COMPOSER_025_AFillReadsTheArchivesReadme(t *testing.T) {
	member := func(v string) []composertest.Member { return []composertest.Member{{Key: "readme", Value: v}} }
	long := strings.Repeat("d/", 128) + "README.md"
	for _, c := range []struct {
		name       string
		b          []byte
		text, file string
		mark       string
	}{
		{name: "README.md", b: composertest.Archive(composertest.Spec{Name: kitPackage, Dir: "kit-core-1a2b3c", Readme: "# Kit\n"}), text: "# Kit\n", file: "README.md"},
		{name: "the named file", b: composertest.Archive(composertest.Spec{Name: kitPackage, Readme: "no", Members: member(`"src/Hello.php"`), Data: "yes"}), text: "yes", file: "src/Hello.php"},
		{name: "a named file that is not there", b: composertest.Archive(composertest.Spec{Name: kitPackage, Readme: "no", Members: member(`"` + long + `"`)})},
		{name: "blank", b: composertest.Archive(composertest.Spec{Name: kitPackage, Readme: " \n"})},
		{name: "another package's", b: composertest.Archive(composertest.Spec{Name: "kit/other", Readme: "# Kit\n"}), text: "# Kit\n", file: "README.md"},
		{name: "no composer.json where Composer looks", b: zipOf(t, "module/kit.info.yml", "docs/README.md")},
		{name: "no zip", b: []byte("not a zip"), mark: errs.CodeComposerInvalidArchive},
	} {
		t.Run(c.name, func(t *testing.T) {
			up := kitRemote(kitKept)
			h := remoteHost(up)
			if err := storedDocuments(up)(h); err != nil {
				t.Fatal(err)
			}
			props := fillRead(t, h, kitDist(kitKept), c.b, c.b)
			if r := kitRow(t, h, "1.2.0.0").Readme; string(r.Text) != c.text || r.File != c.file || props[propUnread] != c.mark {
				t.Errorf("README %q of %q, mark %q; want %q of %q, mark %q", r.Text, r.File, props[propUnread], c.text, c.file, c.mark)
			}
		})
	}
	tar := formats.Path{Path: distPath(kitPackage, false, kitKept, kitReference(kitKept), "tar")}
	if fi := New().Remote().(formats.FillInspector); !fi.InspectsFill(tar) || !fi.(formats.StagedFillInspector).InspectsStagedFill(tar) ||
		fi.(formats.StagedFillInspector).InspectsStagedFill(formats.Path{Path: kitDist(kitKept)}) || fi.InspectsFill(formats.Path{Path: documentPath(kitPackage, false)}) {
		t.Error("the hook reads no entry for a tar archive, spools one, or reads a document")
	}
}

// TestR_COMPOSER_016_ASecondReadOfAnEarlierArchiveKeepsTheRow: the job that reads a marked archive again clears the mark of a dev version's
// earlier archive and leaves the version's row, which names the later one, its README and its entry. In process, two archives of a few
// hundred bytes, milliseconds.
func TestR_COMPOSER_016_ASecondReadOfAnEarlierArchiveKeepsTheRow(t *testing.T) {
	up := kitRemote(kitKept)
	h := remoteHost(up)
	if err := storedDocuments(up)(h); err != nil {
		t.Fatal(err)
	}
	first := composertest.Archive(composertest.Spec{Name: kitPackage, Readme: "first"})
	if props := fillRead(t, h, kitDist(kitDev), first, []byte("not a zip")); props[propUnread] == "" {
		t.Fatal("the archive is not marked")
	}
	moved := strings.ReplaceAll(kitEntry(kitDev), kitReference(kitDev), kitReference("moved"))
	twinOf(h).storeDocument(h.Ref().ID, documentPath(kitPackage, true), []byte(`{"packages":{"kit/core":[`+moved+`]}}`))
	second := composertest.Archive(composertest.Spec{Name: kitPackage, Readme: "second"})
	fillRead(t, h, distPath(kitPackage, true, kitDev, kitReference("moved"), distZip), second, second)
	before := kitRow(t, h, kitDev)

	if taken, err := h.Reread(t.Context(), kitDist(kitDev), "v1.0.0 test"); err != nil || !taken {
		t.Fatalf("the second read: %v, %v", taken, err)
	}
	after := kitRow(t, h, kitDev)
	if string(after.Readme.Text) != "second" || after.SHA256 != before.SHA256 || !bytes.Equal(after.Entry, before.Entry) {
		t.Errorf("the row after the second read of the earlier archive: README %q, entry %s", after.Readme.Text, after.Entry)
	}
	if taken, err := h.Reread(t.Context(), kitDist(kitDev), "v1.0.0 test"); taken || err != nil {
		t.Errorf("the archive is marked still: %v, %v", taken, err)
	}
}

// TestR_ARCH_019_AnArchivesEntryIsTheOneStoredAtItsCommit: an archive whose document was replaced between its inspection and its commit
// is recorded with the entry of the new one, a zip and a tar archive alike. In process, two archives, milliseconds.
func TestR_ARCH_019_AnArchivesEntryIsTheOneStoredAtItsCommit(t *testing.T) {
	for _, typ := range []string{distZip, "tar"} {
		up := kitRemote(kitKept)
		p := documentPath(kitPackage, false)
		up.Docs[p] = bytes.ReplaceAll(up.Docs[p], []byte(`"type":"zip"`), []byte(`"type":"`+typ+`"`))
		h := remoteHost(up)
		if err := storedDocuments(up)(h); err != nil {
			t.Fatal(err)
		}
		at := formats.Path{Path: distPath(kitPackage, false, kitKept, kitReference(kitKept), typ)}
		formattest.FillAcrossAReplacement(t, h, at, mediaZip, kitArchive(kitKept), nil, func() {
			twinOf(h).storeDocument(h.Ref().ID, p, bytes.Replace(up.Docs[p], []byte(`"require":{`), []byte(`"description":"New.","require":{`), 1))
		})
		if row := kitRow(t, h, "1.2.0.0"); !bytes.Contains(row.Entry, []byte(`"description":"New."`)) {
			t.Errorf("%s: the entry %s, want the new document's", typ, row.Entry)
		}
	}
}
