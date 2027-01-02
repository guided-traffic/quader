package huggingface

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// portsOf binds one data port, as the composition root binds the format's.
type portsOf struct{ s Store }

func (p portsOf) FormatData(formats.ID) any { return p.s }

// The commits of the screens' fixture: main is the newest, release a branch the refs and a later model info disagree about, v1 a tag.
var (
	screenMain    = strings.Repeat("c", 40)
	screenRelease = strings.Repeat("b", 40)
	screenTag     = strings.Repeat("a", 40)
)

func pageDoc(t *testing.T, next string, entries ...Entry) []byte {
	t.Helper()
	b, err := json.Marshal(listingPage{Next: next, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// screenDocs are what a remote stores of acme/tiny: the refs of an hour ago, a model info of release a minute ago that names main's
// commit, the model info of exp (a name the refs do not list), the default branch's model info, the listing of main in two pages, and a
// model of another name whose documents share the prefix.
func screenDocs(t *testing.T) []rows.Document {
	t.Helper()
	hour, minute := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	refs := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + strings.ToUpper(screenMain) + `"},` +
		`{"name":"release","ref":"refs/heads/release","targetCommit":"` + screenRelease + `"}],` +
		`"tags":[{"name":"v1","ref":"refs/tags/v1","targetCommit":"` + screenTag + `"}],"converts":[]}`
	weights := Entry{
		Type: entryFile, OID: strings.Repeat("1", 40), Size: 134, Path: "model-00001-of-00002.safetensors",
		LFS: &LFS{OID: strings.Repeat("e", 64), Size: 4_976_698_672, PointerSize: 134},
	}
	return []rows.Document{
		{Path: RefsPath(testModel), ValidatedAt: hour, Body: []byte(refs)},
		{Path: InfoPath(testModel), ValidatedAt: hour, Body: modelInfoDoc(testModel, screenMain)},
		{Path: RevisionInfoPath(testModel, "release"), ValidatedAt: minute, Body: modelInfoDoc(testModel, screenMain)},
		{Path: RevisionInfoPath(testModel, "exp"), ValidatedAt: minute, Body: modelInfoDoc(testModel, screenTag)},
		{Path: RevisionInfoPath(testModel, screenTag), ValidatedAt: minute, Body: modelInfoDoc(testModel, screenTag)},
		{Path: ListingPath(testModel, screenMain), ValidatedAt: hour, Body: pageDoc(t, "p2",
			Entry{Type: entryFile, OID: strings.Repeat("2", 40), Size: 700, Path: "config.json"},
			Entry{Type: entryDirectory, OID: strings.Repeat("3", 40), Path: "onnx"})},
		{Path: ListingPath(testModel, screenMain), Variant: pageVariant("p2"), ValidatedAt: hour, Body: pageDoc(t, "", weights)},
		{Path: InfoPath(testModel) + "-2", ValidatedAt: minute, Body: modelInfoDoc(testModel+"-2", screenRelease)},
	}
}

func TestR_HF_014_R_UI_283_TheScreensShowTheRefsTheDeclaredSizeAndTheFilesOfACommit(t *testing.T) {
	st := &memStore{docs: screenDocs(t)}
	repo := formats.RepoRef{ID: 7, Class: formats.Remote, Format: ID}
	vs := []formats.ViewVersion{
		{ID: 1, Repo: repo, Package: testModel, Version: screenMain},
		{ID: 2, Repo: repo, Package: testModel, Version: screenRelease},
		{ID: 3, Repo: repo, Package: testModel, Version: screenTag},
	}
	a := Format{}.View()

	ref := func(name, kind string) map[string]any { return map[string]any{"name": name, "kind": kind} }
	// A summary, as the lists of packages and the search read a model's latest commit, names it by its refs and reads no listing
	// (R-UI-283).
	summary, err := a.Describe(context.Background(), portsOf{st}, vs[:1], formats.ViewSummary, nil)
	if err != nil {
		t.Fatal(err)
	}
	if md := summary[1].Metadata; !reflect.DeepEqual(md, map[string]any{"refs": []map[string]any{ref("main", refBranch), ref("release", refBranch)}}) {
		t.Errorf("the summary of main: %v", md)
	}
	got, err := a.Describe(context.Background(), portsOf{st}, vs, formats.ViewSummary|formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The newest confirmation of a name wins: release's model info of a minute ago moves it to main's commit, which the refs of an hour
	// ago name for main as well. exp is no branch or tag of the refs: a revision. The tag keeps its commit.
	want := map[formats.VersionID]map[string]any{
		1: {"refs": []map[string]any{ref("main", refBranch), ref("release", refBranch)}, "declaredSizeBytes": int64(700 + 4_976_698_672)},
		2: {"refs": []map[string]any{}},
		3: {"refs": []map[string]any{ref("v1", refTag), ref("exp", refRevision)}},
	}
	for id, md := range want {
		if !reflect.DeepEqual(got[id].Metadata, md) {
			t.Errorf("version %d: metadata %v, want %v", id, got[id].Metadata, md)
		}
	}

	facts, err := a.Describe(context.Background(), portsOf{st}, vs[:1], formats.ViewDetails|formats.ViewFacts, nil)
	if err != nil {
		t.Fatal(err)
	}
	md := facts[1].Metadata
	files := []map[string]any{
		{"path": "config.json", "sizeBytes": int64(700), "digest": strings.Repeat("2", 40), "digestKind": "git-sha1"},
		{"path": "model-00001-of-00002.safetensors", "sizeBytes": int64(4_976_698_672), "digest": strings.Repeat("e", 64), "digestKind": "sha256"},
	}
	if !reflect.DeepEqual(md["files"], files) || md["fileCount"] != 2 || md["filePrefix"] != FilePath(testModel, screenMain, "") {
		t.Errorf("the files of main: %v, %v, %v", md["files"], md["fileCount"], md["filePrefix"])
	}
}

// TestR_HF_014_APageNamesTheCurrentNameOfARenamedPackage: the metadata of a version names the name the upstream has the package under now,
// from the name the remote stored, a model's and a dataset's; none where the stored name is the package's own, does not read, is a longer
// name's or is not stored, and none in a summary. The versions of one package read it once. Unit tier, microseconds; names of a few bytes.
func TestR_HF_014_APageNamesTheCurrentNameOfARenamedPackage(t *testing.T) {
	name := func(pkg, id string) rows.Document { return rows.Document{Path: NamePath(pkg), Body: []byte(id)} }
	st := &memStore{docs: []rows.Document{
		name(formerModel, "acme/tiny"), name(formerDataset, "acme/tiny"), name("acme/same", "acme/same"), name("acme/broken", "a/b/c"), name("acme/long-name", "acme/x"),
	}}
	repo := formats.RepoRef{ID: 7, Class: formats.Remote, Format: ID}
	want := map[formats.VersionID]any{1: "acme/tiny", 2: "acme/tiny", 3: "acme/tiny", 4: nil, 5: nil, 6: nil}
	var vs []formats.ViewVersion
	for i, pkg := range []string{formerModel, formerModel, formerDataset, "acme/same", "acme/broken", "acme/long"} {
		vs = append(vs, formats.ViewVersion{ID: formats.VersionID(i + 1), Repo: repo, Package: pkg, Version: fmt.Sprintf("%040d", i)})
	}
	got, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs, formats.ViewSummary|formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	for id, to := range want {
		if got[id].Metadata["movedTo"] != to {
			t.Errorf("version %d: movedTo %v, want %v", id, got[id].Metadata["movedTo"], to)
		}
	}
	if n := st.reads[NamePath(formerModel)]; n != 1 {
		t.Errorf("the name of a package of two versions was read %d times, want once", n)
	}
	summary, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs[:1], formats.ViewSummary, nil)
	if _, named := summary[1].Metadata["movedTo"]; err != nil || named {
		t.Errorf("a summary: %v %v, want no name", summary[1].Metadata, err)
	}
}

func TestR_HF_014_AListingWithAPageMissingShowsNoSize(t *testing.T) {
	docs := screenDocs(t)
	docs = docs[:len(docs)-2] // the second page of main's listing is not stored
	st := &memStore{docs: docs}
	l, err := storedListing(context.Background(), st, 7, testModel, screenMain)
	if err != nil || l != nil {
		t.Fatalf("a listing of a missing page: %v, %v", l, err)
	}
}

func TestR_HF_014_ACommitOfManyFilesListsTheFirstByPath(t *testing.T) {
	l := &Listing{Entries: []Entry{
		{Type: entryFile, Path: "b.json", Size: 1}, {Type: entryFile, Path: "a.json", Size: 2}, {Type: entryFile, Path: "c.json", Size: 3},
	}}
	files, count := l.screenFiles(2)
	if count != 3 || len(files) != 2 || files[0]["path"] != "a.json" || files[1]["path"] != "b.json" {
		t.Errorf("files %v, count %d", files, count)
	}
}

// infoAt is a model info of commit whose lastModified is at, as the Hub writes it.
func infoAt(commit, at string) []byte {
	return []byte(`{"id":"` + testModel + `","sha":"` + commit + `","lastModified":"` + at + `"}`)
}

// TestR_HF_014_AStoredCommitRecordsTheRefItWasStoredThroughAndItsDate: the first file of a commit records, from what the remote stored
// before it, the ref whose newest document named the commit (the revision the client had just resolved) and the commit's date from a
// stored model info, the one at the commit first; a commit a client named by its hash records its date alone. Unit tier, milliseconds;
// documents of a few hundred bytes.
func TestR_HF_014_AStoredCommitRecordsTheRefItWasStoredThroughAndItsDate(t *testing.T) {
	hour, minute := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	refs := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + refusedCommit + `"}],` +
		`"tags":[{"name":"v1","ref":"refs/tags/v1","targetCommit":"` + screenRelease + `"}],"converts":[]}`
	docs := []rows.Document{
		{Path: RefsPath(testModel), ValidatedAt: hour, Body: []byte(refs)},
		{Path: InfoPath(testModel), ValidatedAt: hour, Body: infoAt(refusedCommit, "2026-12-01T10:00:00.000Z")},
		{Path: RevisionInfoPath(testModel, "quantized"), ValidatedAt: minute, Body: infoAt(refusedCommit, "2026-12-01T10:00:00.000Z")},
		{Path: RevisionInfoPath(testModel, screenTag), ValidatedAt: hour, Body: infoAt(screenTag, "2026-11-03T08:30:00.000Z")},
	}
	for _, tc := range []struct {
		commit string
		want   versionAttributes
	}{
		// main and quantized name it; quantized's model info of a minute ago is the newer confirmation, the one a client just resolved.
		{refusedCommit, versionAttributes{Kind: "commit", StoredAs: "quantized", CommittedAt: "2026-12-01T10:00:00Z"}},
		// The tag names it in the refs; no stored model info names it, so its date is not known.
		{screenRelease, versionAttributes{Kind: "commit", StoredAs: "v1"}},
		// A client named the commit by its hash: its own model info dates it, no ref named it.
		{screenTag, versionAttributes{Kind: "commit", CommittedAt: "2026-11-03T08:30:00Z"}},
	} {
		if got, err := origin(t.Context(), docs, tc.commit); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("origin of %.12s: %+v %v, want %+v", tc.commit, got, err, tc.want)
		}
	}

	// Through the fill: the first file of the commit records it on the version.
	h := remoteHost(upstream(), formattest.HostOptions{Data: &memStore{docs: docs}})
	if err := fillCommit(testModel, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), testModel)
	if err != nil || len(vs) != 1 {
		t.Fatalf("versions %v, %v", vs, err)
	}
	var got versionAttributes
	if err := json.Unmarshal(vs[0].Attributes, &got); err != nil || got.StoredAs != "quantized" || got.CommittedAt != "2026-12-01T10:00:00Z" {
		t.Errorf("the version's attributes %s: %v", vs[0].Attributes, err)
	}
}

// TestR_HF_014_ACommitNoRefNamesAnyMoreIsNamedByTheRefItWasStoredThrough: a commit whose ref moved on is named by its recorded ref as
// former; one a ref names now keeps only its current refs; each carries its recorded date. Unit tier, milliseconds.
func TestR_HF_014_ACommitNoRefNamesAnyMoreIsNamedByTheRefItWasStoredThrough(t *testing.T) {
	attr := func(storedAs, at string) []byte {
		b, err := json.Marshal(versionAttributes{Kind: "commit", StoredAs: storedAs, CommittedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	st := &memStore{docs: screenDocs(t), attrs: map[int64][]byte{
		1: attr("main", "2026-12-01T10:00:00Z"),
		2: attr("main", "2026-11-20T09:00:00Z"),
		4: attr("", "2026-11-01T07:00:00Z"),
	}}
	repo := formats.RepoRef{ID: 7, Class: formats.Remote, Format: ID}
	vs := []formats.ViewVersion{
		{ID: 1, Repo: repo, Package: testModel, Version: screenMain},
		{ID: 2, Repo: repo, Package: testModel, Version: screenRelease},
		{ID: 4, Repo: repo, Package: testModel, Version: strings.Repeat("d", 40)},
	}
	got, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs, formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := func(name, kind string) map[string]any { return map[string]any{"name": name, "kind": kind} }
	for id, want := range map[formats.VersionID]map[string]any{
		1: {"refs": []map[string]any{ref("main", refBranch), ref("release", refBranch)}, "committedAt": "2026-12-01T10:00:00Z"},
		2: {"refs": []map[string]any{ref("main", refFormer)}, "committedAt": "2026-11-20T09:00:00Z"},
		4: {"refs": []map[string]any{}, "committedAt": "2026-11-01T07:00:00Z"},
	} {
		md := got[id].Metadata
		if !reflect.DeepEqual(md["refs"], want["refs"]) || md["committedAt"] != want["committedAt"] {
			t.Errorf("version %d: refs %v, date %v; want %v", id, md["refs"], md["committedAt"], want)
		}
	}
}

// TestR_HF_049_ADatasetsConvertRefNamesItsCommit: a dataset's refs name its Parquet conversion among the converts; the screens name the
// convert's commit by the ref a client asks for, refs/convert/parquet, as a branch, which the web words as the convert (Q-HF-142), and a
// revision's info at that ref agrees; a refs document without a ref of a convert gives its name below refs/convert/. Unit tier,
// milliseconds; documents of a few hundred bytes.
func TestR_HF_049_ADatasetsConvertRefNamesItsCommit(t *testing.T) {
	const dataset = "datasets/t/tickets"
	hour, minute := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	refs := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + screenMain + `"}],"tags":[],` +
		`"converts":[{"name":"parquet","ref":"refs/convert/parquet","targetCommit":"` + screenRelease + `"},` +
		`{"name":"duckdb","targetCommit":"` + screenTag + `"}]}`
	st := &memStore{docs: []rows.Document{
		{Path: RefsPath(dataset), ValidatedAt: hour, Body: []byte(refs)},
		{Path: RevisionInfoPath(dataset, "refs/convert/parquet"), ValidatedAt: minute, Body: modelInfoDoc("t/tickets", screenRelease)},
	}}
	repo := formats.RepoRef{ID: 7, Class: formats.Remote, Format: ID}
	vs := []formats.ViewVersion{
		{ID: 1, Repo: repo, Package: dataset, Version: screenMain},
		{ID: 2, Repo: repo, Package: dataset, Version: screenRelease},
		{ID: 3, Repo: repo, Package: dataset, Version: screenTag},
	}
	got, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs, formats.ViewSummary, nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := func(name string) []map[string]any { return []map[string]any{{"name": name, "kind": refBranch}} }
	for id, want := range map[formats.VersionID][]map[string]any{1: ref("main"), 2: ref("refs/convert/parquet"), 3: ref("refs/convert/duckdb")} {
		if md := got[id].Metadata; !reflect.DeepEqual(md["refs"], want) {
			t.Errorf("version %d: refs %v, want %v", id, md["refs"], want)
		}
	}
}

// TestR_HF_014_AModelsLatestCommitIsTheOneItsDefaultBranchNames: the hook of the package view names a model's latest commit
// (Q-HF-53): the commit main names by the newest stored document that names it, then the stored commit with the newest upstream date,
// and nothing where neither is recorded, so the order of the versions stands; a local repository's model the commit its branch main
// names now (R-HF-020), read by the repository's class and id the host passes. Unit tier, in memory, milliseconds; documents of bytes.
func TestR_HF_014_AModelsLatestCommitIsTheOneItsDefaultBranchNames(t *testing.T) {
	older, newer := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	refs := func(main string) []byte {
		return []byte(`{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + main + `"},` +
			`{"name":"quantized","ref":"refs/heads/quantized","targetCommit":"` + screenTag + `"}],"tags":[],"converts":[]}`)
	}
	attr := func(at string) []byte {
		b, err := json.Marshal(versionAttributes{Kind: "commit", CommittedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// Three stored commits: screenTag (quantized, the newest upstream date), screenRelease (main once), screenMain (main now).
	attrs := map[int64][]byte{1: attr("2026-12-01T10:00:00Z"), 2: attr("2026-11-20T09:00:00Z"), 3: attr("2026-12-05T08:00:00Z")}
	commits := map[int64]string{1: screenMain, 2: screenRelease, 3: screenTag}
	for _, tc := range []struct {
		name  string
		docs  []rows.Document
		attrs map[int64][]byte
		want  []string
	}{
		{
			name:  "the default branch's commit, then the newest by date",
			docs:  []rows.Document{{Path: RefsPath(testModel), ValidatedAt: newer, Body: refs(screenMain)}},
			attrs: attrs,
			want:  []string{screenMain, screenTag},
		},
		{
			name: "a commit the branch named once is not chosen: the newest document wins",
			docs: []rows.Document{
				{Path: InfoPath(testModel), ValidatedAt: older, Body: modelInfoDoc(testModel, screenRelease)},
				{Path: RefsPath(testModel), ValidatedAt: newer, Body: refs(strings.ToUpper(screenMain))},
			},
			attrs: attrs,
			want:  []string{screenMain, screenTag},
		},
		{
			name: "the model info at revision main, newer than the refs",
			docs: []rows.Document{
				{Path: RefsPath(testModel), ValidatedAt: older, Body: refs(screenRelease)},
				{Path: RevisionInfoPath(testModel, "main"), ValidatedAt: newer, Body: modelInfoDoc(testModel, screenMain)},
			},
			attrs: attrs,
			want:  []string{screenMain, screenTag},
		},
		{
			name: "no document names the default branch: the newest commit date",
			docs: []rows.Document{
				{Path: RevisionInfoPath(testModel, "quantized"), ValidatedAt: newer, Body: modelInfoDoc(testModel, screenTag)},
			},
			attrs: attrs,
			want:  []string{screenTag},
		},
		{name: "nothing recorded: the order of the versions", want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &memStore{docs: tc.docs, attrs: tc.attrs, commits: commits}
			if tc.attrs == nil {
				st.commits = nil
			}
			repo := formats.RepoRef{ID: 7, Class: formats.Remote, Format: ID}
			got, err := Format{}.ViewLatest(context.Background(), portsOf{st}, []formats.ViewVersion{{ID: 2, Repo: repo, Package: testModel, Version: screenRelease}})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got[2], tc.want) {
				t.Errorf("named %v, want %v", got[2], tc.want)
			}
		})
	}
	if got, err := (Format{}).ViewLatest(context.Background(), portsOf{&memStore{}}, nil); err != nil || got != nil {
		t.Errorf("no package: %v, %v", got, err)
	}
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Local, Data: &memStore{}})
	if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	local := formats.RepoRef{ID: h.Ref().ID, Class: formats.Local, Format: ID}
	got, err := Format{}.ViewLatest(context.Background(), portsOf{h.FormatData(ID).(*memStore)}, []formats.ViewVersion{{ID: 2, Repo: local, Package: testModel, Version: keptCommit}})
	if err != nil || !reflect.DeepEqual(got[2], []string{refusedCommit}) {
		t.Errorf("a local model: named %v, %v; want the commit main names, %s", got[2], err, refusedCommit)
	}
	if formats.CapabilitiesOf(Format{}).ViewLatest == nil {
		t.Error("the format's capabilities lack the hook")
	}
}

// TestR_HF_037_R_UI_283_ALocalCommitIsNamedByItsNamesElseItsSummary: a local commit's metadata names it by the branches and tags that
// name it now, else by its summary and the time it was made, never by the branch it was made on once that moved (R-HF-037, R-UI-283);
// with details the size and the files of its listing, as a remote's. The host names the repository by its name alone, as it does in
// production. Unit tier, milliseconds; the twin's three files of a few dozen bytes per commit.
func TestR_HF_037_R_UI_283_ALocalCommitIsNamedByItsNamesElseItsSummary(t *testing.T) {
	h := localHost(t) // keptCommit then refusedCommit on main, the tag v1.0 on keptCommit
	st := h.FormatData(ID).(*memStore)
	repo := formats.RepoRef{Name: h.Ref().Name, Format: ID}
	_, kept, _ := h.VersionRows(testModel, keptCommit)
	_, head, _ := h.VersionRows(testModel, refusedCommit)
	st.attrs = map[int64][]byte{int64(kept.ID): []byte(`{"kind":"commit","storedAs":"main","committedAt":"2026-12-13T10:00:00Z"}`)}
	// The twin reads a card from its files; the port reads it from the version's item, a local commit's as a remote's.
	st.files = map[string][]byte{FilePath(testModel, refusedCommit, CardFile): commitFiles(refusedCommit)[1].data}
	if _, err := st.DeleteLocalRef(context.Background(), nil, h.Ref().ID, testModel, "v1.0"); err != nil {
		t.Fatal(err)
	}
	vs := []formats.ViewVersion{
		{ID: kept.ID, Repo: repo, Package: testModel, Version: keptCommit},
		{ID: head.ID, Repo: repo, Package: testModel, Version: refusedCommit},
	}
	got, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs, formats.ViewSummary, nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := func(name, kind string) map[string]any { return map[string]any{"name": name, "kind": kind} }
	want := map[formats.VersionID]map[string]any{
		kept.ID: {"refs": []map[string]any{}, "summary": "Upload " + keptCommit[:8], "committedAt": "2026-12-13T10:00:00Z"},
		head.ID: {"refs": []map[string]any{ref("main", refBranch)}, "summary": "Upload " + refusedCommit[:8]},
	}
	for id, md := range want {
		if !reflect.DeepEqual(got[id].Metadata, md) {
			t.Errorf("version %d: metadata %v, want %v", id, got[id].Metadata, md)
		}
	}
	facts, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs[1:], formats.ViewDetails|formats.ViewFacts|formats.ViewReadme, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := facts[head.ID]
	files, _ := d.Metadata["files"].([]map[string]any)
	if len(files) != 3 || d.Metadata["fileCount"] != 3 || files[1]["path"] != "config.json" || files[2]["digestKind"] != "sha256" ||
		d.Metadata["declaredSizeBytes"].(int64) == 0 || !d.HasReadme || !strings.Contains(d.Readme, "tiny "+refusedCommit[:8]) ||
		d.ContentKey != "commit "+refusedCommit || d.Incomplete {
		t.Errorf("the head's details: %v, card %v %q, content key %q, incomplete %v", d.Metadata, d.HasReadme, d.Readme, d.ContentKey, d.Incomplete)
	}
}

// TestR_HF_037_AListReadsTheSizeOfEachCommitAndNoFiles: a list with the details of a local model's commits reads the files of none and
// names of each the size its page names, which reads them. Unit tier, milliseconds; the twin's three files of a few dozen bytes per commit.
func TestR_HF_037_AListReadsTheSizeOfEachCommitAndNoFiles(t *testing.T) {
	h := localHost(t)
	st := h.FormatData(ID).(*memStore)
	var vs []formats.ViewVersion
	for _, commit := range []string{keptCommit, refusedCommit} {
		_, v, _ := h.VersionRows(testModel, commit)
		vs = append(vs, formats.ViewVersion{ID: v.ID, Repo: formats.RepoRef{Name: h.Ref().Name, Format: ID}, Package: testModel, Version: commit})
	}
	st.listed = 0
	list, err := Format{}.View().Describe(t.Context(), portsOf{st}, vs, formats.ViewSummary|formats.ViewDetails, nil)
	if err != nil || st.listed != 0 {
		t.Fatalf("%v; the files of %d commits were read, want none", err, st.listed)
	}
	for _, v := range vs {
		page, err := Format{}.View().Describe(t.Context(), portsOf{st}, []formats.ViewVersion{v}, formats.ViewDetails|formats.ViewFacts, nil)
		if err != nil {
			t.Fatal(err)
		}
		of := page[v.ID].Metadata["declaredSizeBytes"]
		if got := list[v.ID].Metadata["declaredSizeBytes"]; got != of || of == int64(0) || list[v.ID].ContentKey != page[v.ID].ContentKey {
			t.Errorf("%s: %v in the list, %v on its page", v.Version, got, of)
		}
	}
	if st.listed != len(vs) {
		t.Errorf("the pages read %d listings, want one each", st.listed)
	}
}

// TestR_ARCH_019_ACommitsOriginIsTheOneStoredAtItsCommit: the first file of a commit whose model info was replaced between the file's
// inspection and its commit records the date of the new one. In process, one file, milliseconds.
func TestR_ARCH_019_ACommitsOriginIsTheOneStoredAtItsCommit(t *testing.T) {
	info := func(at string) []rows.Document {
		return []rows.Document{{Path: RevisionInfoPath(testModel, refusedCommit), ValidatedAt: time.Now(), Body: infoAt(refusedCommit, at)}}
	}
	st := &memStore{docs: info("2026-12-01T10:00:00.000Z")}
	h := remoteHost(upstream(), formattest.HostOptions{Data: st})
	bind(h)
	f := commitFiles(refusedCommit)[0]
	p := formats.Path{Path: FilePath(testModel, refusedCommit, f.path)}
	s, _ := parseStored(p.Path)
	formattest.FillAcrossAReplacement(t, h, p, "", f.data,
		func(rc formats.RemoteContext) (*formats.Inspection, error) {
			return inspection(t.Context(), rc, s), nil
		},
		func() { st.docs = info("2026-12-02T10:00:00.000Z") })
	vs, _, err := h.Packages().Versions(t.Context(), h.Ref(), testModel)
	if err != nil || len(vs) != 1 {
		t.Fatalf("versions %v, %v", vs, err)
	}
	var got versionAttributes
	if err := json.Unmarshal(vs[0].Attributes, &got); err != nil || got.CommittedAt != "2026-12-02T10:00:00Z" {
		t.Errorf("the version's attributes %s: %v, want the new document's date", vs[0].Attributes, err)
	}
}
