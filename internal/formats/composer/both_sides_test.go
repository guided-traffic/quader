package composer

import (
	"bytes"
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/composer/entry"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_COMPOSER_005_ADocumentIsNoLargerThanARemoteReads: a local renders no document larger than a remote of another Quader reads. Unit,
// no data.
func TestR_COMPOSER_005_ADocumentIsNoLargerThanARemoteReads(t *testing.T) {
	if maxDocumentBytes > MaxDocumentBytes {
		t.Errorf("a local renders a document of up to %d bytes and a remote reads up to %d", maxDocumentBytes, MaxDocumentBytes)
	}
}

// lowerEntryBound sets the bound of an entry to n bytes for the test.
func lowerEntryBound(t *testing.T, n int) {
	t.Helper()
	was := maxEntryBytes
	maxEntryBytes = n
	t.Cleanup(func() { maxEntryBytes = was })
}

// TestR_COMPOSER_010_AnEntryTooLongForADocumentIsRefusedAtTheUpload: a composer.json whose entry a document would write longer than a remote
// reads is refused with the reason and nothing is stored; one within the bound is taken. The bound is lowered to 8 KiB, 4 KiB of which are
// the room of what a document adds. Unit, a composer.json under 1 KB.
func TestR_COMPOSER_010_AnEntryTooLongForADocumentIsRefusedAtTheUpload(t *testing.T) {
	lowerEntryBound(t, 8<<10)
	h := formattest.NewHost(New(), hostOptions())
	upload := func(v string, description string) (int, string) {
		t.Helper()
		b := composertest.Archive(composertest.Spec{Name: kitPackage, Description: description})
		r, err := send(h, http.MethodPut, composertest.Path(kitPackage, v), b)
		if err != nil {
			t.Fatal(err)
		}
		return r.Code, r.Body.String()
	}
	code, body := upload("1.0.0", strings.Repeat("<", 700))
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "take six bytes each") {
		t.Errorf("an entry of 4,200 bytes of text: %d %.300s, want it refused with its reason", code, body)
	}
	if held := h.FormatData(ID).(*twin).versions; len(held) != 0 {
		t.Errorf("the refused upload stored %d versions", len(held))
	}
	if code, body := upload("1.0.1", strings.Repeat("<", 600)); code != http.StatusCreated {
		t.Errorf("an entry of 3,600 bytes of text: %d %.300s", code, body)
	}
}

// TestR_COMPOSER_015_ARemoteReadsWhatALocalRenders: the largest entry an upload admits is read by the remote of another Quader, also with
// all a document adds to it at its longest: the name, the version, the package named in its place and the archive's address. The bound is
// lowered to 8 KiB. Unit, one version, 8 KB.
func TestR_COMPOSER_015_ARemoteReadsWhatALocalRenders(t *testing.T) {
	lowerEntryBound(t, 8<<10)
	lim := untrusted.DefaultLimits()
	name := "kit/" + strings.Repeat("a", 210)
	kept := func(n int) ([]byte, error) {
		e, err := entry.Read([]byte(`{"name":"`+name+`","description":"`+strings.Repeat("<", n)+`"}`), lim)
		if err != nil {
			t.Fatal(err)
		}
		return keptMembers(e.Members)
	}
	var largest []byte
	for n := maxEntryBytes / 6; largest == nil; n-- {
		if b, err := kept(n); err == nil {
			largest = b
		}
	}
	if len(largest) < (maxEntryBytes-entryRoom)*9/10 {
		t.Fatalf("the largest entry admitted has %d bytes", len(largest))
	}
	st := newTwin()
	row := rowOf(t, "1.0.0-beta"+strings.Repeat("1", 244), string(largest), time.Unix(0, 0))
	row.Name = name
	if err := st.PutVersion(t.Context(), nil, row); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetAbandoned(t.Context(), nil, 1, name, name, &rows.Abandoned{Replacement: "kit/" + strings.Repeat("b", 210)}, ""); err != nil {
		t.Fatal(err)
	}
	f, mem := New(), newRowsMeter(t.Context())
	defer mem.Release()
	base := "https://quader.example.com/" + strings.Repeat("p", 172) + "/"
	doc, err := renderDocument(t.Context(), f.text(mem.Add), mem, st, 1, name, []string{row.Version}, base, lim)
	if err != nil {
		t.Fatal(err)
	}
	prep, err := f.Remote().PrepareFill(t.Context(), formats.RemoteContext{}, formats.Path{Path: documentPath(name, false)}, "", bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		t.Fatalf("a remote refuses the local's document of %d bytes: %v", len(doc), err)
	}
	if len(prep.Mappings) != 1 {
		t.Errorf("a remote reads %d archives of the local's document, want its one", len(prep.Mappings))
	}
}

// entryWith is the upstream's entry of kitKept without its source, and with more as its first members.
func entryWith(more string) string {
	e := kitEntry(kitKept)
	from, to := strings.Index(e, `"source":`), strings.Index(e, `"require":`)
	return "{" + more + "," + e[1:from] + e[to:]
}

// copiedOut copies the version kitKept of a remote whose upstream's entry is entry into a local, as the platform's copy does: the archive
// linked to the source's blob, then the format's hook in the copy's transaction.
func copiedOut(t *testing.T, entry string) (*formattest.Host, error) {
	t.Helper()
	ctx, f, up := t.Context(), New(), kitRemote(kitKept)
	p := documentPath(kitPackage, false)
	up.Docs[p] = bytes.Replace(up.Docs[p], []byte(kitEntry(kitKept)), []byte(entry), 1)
	so := hostOptions()
	so.Class, so.RemoteURL, so.Remote = formats.Remote, kitUpstream, up
	src := formattest.NewHost(f, so)
	do := hostOptions()
	do.Data, do.RepoKey, do.RepoID, do.FirstID = so.Data, "local", 2, 1<<20
	dst := formattest.NewHost(f, do)
	if err := storedDocuments(up)(src); err != nil {
		t.Fatal(err)
	}
	archive := kitArchive(kitKept)
	lead, err := src.Fill(ctx, formats.Path{Path: kitDist(kitKept)}, mediaZip, archive, nil)
	if err != nil {
		t.Fatal(err)
	}
	sp, sv, ok := src.VersionRows(kitPackage, kitKept)
	if !ok {
		t.Fatal("the fill stored no version")
	}
	caller, err := dst.NewRequest(ctx, http.MethodPut, archivePath(kitPackage, kitKept), nil)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	target := dst.PutItem(archivePath(kitPackage, kitKept), mediaZip, archive)
	return dst, dst.WriteCopy(ctx, caller, func(tx formats.Tx, w formats.PackageWriter) error {
		return f.OnItemsCopied(ctx, tx, formats.CopyEvent{
			Source: src.Ref(), Target: dst.Ref(), Package: kitPackage, Version: kitKept, TargetPackage: kitPackage, TargetVersion: kitKept,
			SourceVersion: sv, SourcePackage: sp, Packages: w, Data: do.Data,
			Items: []formats.CopiedItem{{Source: lead.Item, Target: target, Version: sv.ID, SHA256: sum[:], Size: int64(len(archive))}},
		})
	})
}

// TestR_COMPOSER_013_ACopyOutOfARemoteIsHeldToTheEntrysBound: a remote's version whose entry leaves a local's document no room below the
// most a remote reads of one is not copied, and nothing is stored. One of the longest entry an upload admits is copied, with the time the
// local it came from wrote into it, and read by a remote in front of the copy. The bound is lowered to 8 KiB. Unit, entries of 8 KB.
func TestR_COMPOSER_013_ACopyOutOfARemoteIsHeldToTheEntrysBound(t *testing.T) {
	lowerEntryBound(t, 8<<10)
	const stamp = `,"time":"2026-01-02T03:04:05+00:00"`
	more := func(n int) string { return `"extra":{"note":"` + strings.Repeat("a", n) + `"}` }
	kept, err := promotedEntry([]byte(entryWith(more(0))), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	longest := maxEntryBytes - entryRoom - len(kept)

	rendered := func(dst *formattest.Host) error {
		t.Helper()
		doc := served(t, dst, documentPath(kitPackage, false))
		_, err := New().Remote().PrepareFill(t.Context(), formats.RemoteContext{}, formats.Path{Path: documentPath(kitPackage, false)}, "", bytes.NewReader(doc), int64(len(doc)))
		return err
	}
	for name, extra := range map[string]string{
		"an entry just past the upload's bound": more(longest+1) + stamp,
		"an entry near the most a remote reads": more(maxEntryBytes - len(entryWith(more(0)))),
	} {
		dst, err := copiedOut(t, entryWith(extra))
		if errs.KindOf(err) != errs.Unprocessable || !strings.Contains(err.Error(), "is not copied") {
			t.Errorf("%s: the copy answers %v, want it refused with its reason", name, err)
		}
		if err == nil {
			t.Errorf("%s: a remote in front of the copy: %v", name, rendered(dst))
		}
		if _, found, _ := twinOf(dst).Version(t.Context(), nil, dst.Ref().ID, kitPackage, "1.2.0.0"); found {
			t.Errorf("%s: the refused copy stored a version", name)
		}
	}
	for name, extra := range map[string]string{"with the time a local wrote": more(longest) + stamp, "without a time": more(longest)} {
		dst, err := copiedOut(t, entryWith(extra))
		if err != nil {
			t.Fatalf("the longest entry an upload admits, %s: %v", name, err)
		}
		if err := rendered(dst); err != nil {
			t.Errorf("a remote in front of the copy, %s: %v", name, err)
		}
	}
}
