package ansible

import (
	"context"
	"crypto/sha256"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

const copyActor = "11111111-1111-1111-1111-111111111111"

// copyHosts are a source and a target local repository on one twin of the data port, as two repositories of an installation.
func copyHosts() (src, dst *formattest.Host, st *ansibletest.Store) {
	st = &ansibletest.Store{}
	src = formattest.NewHost(New(), formattest.HostOptions{Data: st, Resolver: noShadow{}, Class: formats.Local})
	dst = formattest.NewHost(New(), formattest.HostOptions{Data: st, Resolver: noShadow{}, Class: formats.Local, RepoKey: "galaxy-release", RepoID: 2, FirstID: 1 << 20})
	return src, dst, st
}

// copyCollection copies acme.tools at the version from src into dst as the platform does: the archive linked into dst on the same bytes
// (a target path that holds those bytes already is unchanged, other bytes are replaced as an overwrite replaces them), then OnItemsCopied
// in dst's transaction on the caller's request, the event changed by edits.
func copyCollection(t *testing.T, src, dst *formattest.Host, st *ansibletest.Store, ver string, edits ...func(*formats.CopyEvent)) error {
	t.Helper()
	ctx := t.Context()
	sp, sv, ok := src.VersionRows("acme.tools", ver)
	if !ok {
		t.Fatalf("the source holds no version %s", ver)
	}
	path := ArtifactPath("acme", "tools", ver)
	it, _, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	body := readArchive(t, src, it)
	sum := sha256.Sum256(body)
	ci := formats.CopiedItem{Source: it.Ref, Version: sv.ID, SHA256: sum[:], Size: int64(len(body))}
	switch have, held := dst.LiveItems("")[path]; {
	case held && have == sum:
		cur, _, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: path})
		ci.Target, ci.Unchanged = cur.Ref, true
	case held:
		ci.Replaced = have[:]
		ci.Target = dst.PutItem(path, archiveMediaType, body)
	default:
		ci.Target = dst.PutItem(path, archiveMediaType, body)
	}
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Items: []formats.CopiedItem{ci}, Package: "acme.tools", Version: ver,
		TargetPackage: "acme.tools", TargetVersion: ver, SourceVersion: sv, SourcePackage: sp, Actor: copyActor, Data: st,
	}
	for _, edit := range edits {
		edit(&ev)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPost, "v3/artifacts/collections/", nil)
	if err != nil {
		t.Fatal(err)
	}
	f := src.Format().(*Format)
	return dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return f.OnItemsCopied(ctx, tx, ev)
	})
}

func readArchive(t *testing.T, h *formattest.Host, it formats.Item) []byte {
	t.Helper()
	rc, err := h.Items().Open(t.Context(), it)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_ANS_012_ACopyStoresAVersionWithItsRowsDocumentationAndSignatures: a version copied into another local repository is stored there
// as its publish stores it, from the source's rows: the version row with the collection's metadata, package.published naming the source,
// the generated documentation and the changelog, the posted signatures, the properties and a raised revision; no import task and no
// reindex. A repeated copy of the same archive changes nothing. Milliseconds, one archive of a few hundred bytes.
func TestR_ANS_012_ACopyStoresAVersionWithItsRowsDocumentationAndSignatures(t *testing.T) {
	ctx := context.Background()
	src, dst, st := copyHosts()
	if err := publishVersion("1.0.0")(src); err != nil {
		t.Fatal(err)
	}
	row, _, _ := st.Version(ctx, 1, "acme.tools", "1.0.0")
	sig := rows.PostedSignature{Fingerprint: strings.Repeat("ab", 20), Signature: "-----BEGIN PGP SIGNATURE-----"}
	row.Signatures = []rows.PostedSignature{sig}
	if err := st.PutVersion(ctx, nil, row, rowsAudit(), rows.PublishInfo{}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutArchiveTexts(ctx, nil, 1, "acme.tools", "1.0.0", rows.ArchiveTexts{
		Changelog: &rows.DocChangelog{Source: "CHANGELOG.md", Format: rows.DocFormatMarkdown, Body: "# 1.0.0"},
		Fragments: []rows.DocFragment{{Name: "conn", Attribute: "DOCUMENTATION", Doc: []byte(`{"options":[{"name":"url"}]}`)}},
	}); err != nil {
		t.Fatal(err)
	}
	published := len(st.Published)
	if err := copyCollection(t, src, dst, st, "1.0.0"); err != nil {
		t.Fatalf("the copy into an empty repository: %v", err)
	}
	got, found, _ := st.Version(ctx, 2, "acme.tools", "1.0.0")
	if !found {
		t.Fatal("the target holds no row of the copied version")
	}
	if got.SHA256 != row.SHA256 || got.RequiresAnsible != row.RequiresAnsible || !reflect.DeepEqual(got.Dependencies, row.Dependencies) ||
		string(got.CollectionInfo) != string(row.CollectionInfo) || got.ItemID == row.ItemID || got.PublishedBy != copyActor {
		t.Errorf("the target's row %+v is not the source's %+v on the target's item, published by the copy's caller", got, row)
	}
	if !reflect.DeepEqual(got.Signatures, []rows.PostedSignature{sig}) {
		t.Errorf("the target's posted signatures are %v, want the source's", got.Signatures)
	}
	// The signatures a remote source's document names are attached at the target's archive (Q-ANS-160): the port learns it.
	wantCopy := rows.SignatureCopy{
		FromRepo: 1, ToRepo: 2, Name: "acme.tools", Version: "1.0.0", ItemID: got.ItemID, Path: ArtifactPath("acme", "tools", "1.0.0"),
		SHA256: row.SHA256, By: copyActor,
	}
	if len(st.SignatureCopies) != 1 || st.SignatureCopies[0] != wantCopy {
		t.Errorf("the signature copies are %+v, want %+v", st.SignatureCopies, wantCopy)
	}
	if f, err := st.DocFragments(ctx, 2, "acme.tools", "1.0.0", nil); err != nil || len(f) != 1 || f[0].Name != "conn" {
		t.Errorf("the target's fragments are %v, %v, want the source's (R-ANS-063)", f, err)
	}
	if len(st.Published) != published+1 || st.Published[published].CopiedFrom != src.Ref().Name.String() {
		t.Errorf("package.published of the copy: %+v, want one naming %s", st.Published[published:], src.Ref().Name)
	}
	srcDocs, _, _ := st.DocSet(ctx, 1, "acme.tools", "1.0.0")
	dstDocs, found, _ := st.DocSet(ctx, 2, "acme.tools", "1.0.0")
	if !found || srcDocs.Source != rows.DocSourceGenerated || !reflect.DeepEqual(dstDocs, srcDocs) {
		t.Errorf("the target's documentation (found %v) is not the source's generated set", found)
	}
	if cl, ok, _ := st.DocChangelog(ctx, 2, "acme.tools", "1.0.0"); !ok || cl.Body != "# 1.0.0" {
		t.Errorf("the target's changelog is %+v (%v), want the source's", cl, ok)
	}
	if len(st.Reindexes) != 0 {
		t.Errorf("a copy whose source generated its documentation queued the reindex of %v", st.Reindexes)
	}
	if tasks, _ := st.Tasks(ctx, 2, rows.TaskFilter{}, "", 10); len(tasks) != 0 {
		t.Errorf("a copy recorded an import task: %+v", tasks)
	}
	if dst.RevSeq("acme.tools") < 1 {
		t.Error("the copy raised no revision of the target's collection")
	}

	if err := copyCollection(t, src, dst, st, "1.0.0"); err != nil {
		t.Fatalf("a repeated copy of the same archive: %v", err)
	}
	if len(st.Published) != published+1 {
		t.Errorf("a repeated copy of the same archive published again: %d events", len(st.Published)-published)
	}
}

// TestR_ANS_012_ACopyIsRefusedWhatAPublishOfItsArchiveIsRefused: a number the target holds a tombstone of is refused, also with the bytes
// the tombstone holds (Q-ANS-156), and a number the target stores with other bytes is refused, also as an overwrite; a version the source
// holds no row of is refused with conflict and no promise of a retry, since its publish or fill writes the row with the archive.
// Milliseconds, two archives of a few hundred bytes per case.
func TestR_ANS_012_ACopyIsRefusedWhatAPublishOfItsArchiveIsRefused(t *testing.T) {
	ctx := context.Background()
	t.Run("a tombstone in the target, the same bytes", func(t *testing.T) {
		src, dst, st := copyHosts()
		if err := publishVersion("1.0.0")(src); err != nil {
			t.Fatal(err)
		}
		if err := copyCollection(t, src, dst, st, "1.0.0"); err != nil {
			t.Fatal(err)
		}
		if err := dst.Remove(ctx, nil, "delete", ArtifactPath("acme", "tools", "1.0.0")); err != nil {
			t.Fatal(err)
		}
		if err := copyCollection(t, src, dst, st, "1.0.0"); codeOf(err) != errs.CodeAnsibleVersionTombstoned {
			t.Errorf("a copy of a tombstoned number: %v, want %s", err, errs.CodeAnsibleVersionTombstoned)
		}
	})
	t.Run("a version the source holds no row of", func(t *testing.T) {
		src, dst, st := copyHosts()
		if err := publishVersion("1.0.0")(src); err != nil {
			t.Fatal(err)
		}
		err := copyCollection(t, src, dst, st, "1.0.0", func(ev *formats.CopyEvent) { ev.Source.ID, ev.Source.Class = 9, formats.Remote })
		const want = "acme.tools 1.0.0 is not described in the source; it is not copied."
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeConflict || e.Detail != want {
			t.Errorf("a copy of a version without its row: %v, want conflict %q", err, want)
		}
	})
	t.Run("other bytes in the target", func(t *testing.T) {
		src, dst, st := copyHosts()
		if err := publishVersion("1.0.0")(src); err != nil {
			t.Fatal(err)
		}
		other := collectionSpec("1.0.0")
		other.Files["docs/extra.md"] = "# extra\n"
		if r, err := publish(dst, collectiontest.Build(other), true, ""); err != nil || r.Code != http.StatusAccepted {
			t.Fatalf("publish into the target: %v %v", err, r)
		}
		if err := copyCollection(t, src, dst, st, "1.0.0"); codeOf(err) != errs.CodeAnsibleVersionExists {
			t.Errorf("a copy of a number stored with other bytes: %v, want %s", err, errs.CodeAnsibleVersionExists)
		}
	})
}

// TestR_ANS_012_ACopyWithoutGeneratedDocumentationQueuesTheTargetsReindex: a source whose documentation its upstream wrote (a remote's)
// gives the target none of it; the target's reindex is queued, which generates it from the archive (Q-ANS-157). Milliseconds.
func TestR_ANS_012_ACopyWithoutGeneratedDocumentationQueuesTheTargetsReindex(t *testing.T) {
	ctx := context.Background()
	src, dst, st := copyHosts()
	if err := publishVersion("1.0.0")(src); err != nil {
		t.Fatal(err)
	}
	upstream := rows.DocSet{Source: rows.DocSourceUpstream, Readme: &rows.DocFile{Name: "README.md", Format: rows.DocFormatHTML, Body: "<h1>tools</h1>"}}
	if err := st.PutDocs(ctx, nil, 1, "acme.tools", "1.0.0", upstream); err != nil {
		t.Fatal(err)
	}
	if err := copyCollection(t, src, dst, st, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := st.DocSet(ctx, 2, "acme.tools", "1.0.0"); found {
		t.Error("the target took documentation its source's upstream wrote")
	}
	if !reflect.DeepEqual(st.Reindexes, []int64{2}) {
		t.Errorf("the reindexes queued are %v, want the target's (2)", st.Reindexes)
	}
}

// TestR_ANS_012_AMoveLeavesTheSourcesTombstone: a move removes the version from the source as a deletion does, its tombstone with the
// journaled event included, so neither a publish nor a restored backup brings the number back there unasked. Milliseconds.
func TestR_ANS_012_AMoveLeavesTheSourcesTombstone(t *testing.T) {
	ctx := context.Background()
	src, _, st := copyHosts()
	if err := publishVersion("1.0.0")(src); err != nil {
		t.Fatal(err)
	}
	if err := src.Remove(ctx, nil, "move", ArtifactPath("acme", "tools", "1.0.0")); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := st.Version(ctx, 1, "acme.tools", "1.0.0"); found {
		t.Error("the moved version's row stays in the source")
	}
	if _, tombstoned, _ := st.Tombstoned(ctx, 1, "acme.tools", "1.0.0"); !tombstoned {
		t.Error("a move left no tombstone in the source")
	}
}
