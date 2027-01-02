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
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// TestR_UI_283_ACommitInAListIsNamedAsItsModelsPageNamesIt: the namer answers, of the commits of a list's rows, the refs that name each now,
// the default branch first and at most three; for a stored commit no ref names, the ref it was stored through as former; and its date, the
// version's or that of a stored model info that names it. A ref the upstream deleted names its commit, since the remote goes on answering
// it; a commit nothing names, one of another class of repository and a version that is no commit are absent. All of it is one read of the
// documents. Unit, milliseconds, documents of a few hundred bytes.
func TestR_UI_283_ACommitInAListIsNamedAsItsModelsPageNamesIt(t *testing.T) {
	c := func(d string) string { return strings.Repeat(d, 40) }
	current, left, running, unknown, crowded := c("1"), c("2"), c("3"), c("4"), c("5")
	const at = "2026-12-01T10:00:00.000Z"
	second := testModel + "-2"
	branch := func(name, commit string) string {
		return `{"name":"` + name + `","ref":"refs/heads/` + name + `","targetCommit":"` + commit + `"}`
	}
	early, late := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	attrs, err := json.Marshal(versionAttributes{Kind: "commit", StoredAs: defaultBranch, CommittedAt: "2026-11-20T09:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	st := &memStore{
		docs: []rows.Document{
			{Path: InfoPath(testModel), ValidatedAt: late, Body: infoAt(current, at)},
			{Path: RevisionInfoPath(testModel, "v1"), ValidatedAt: early, GoneAt: late, Body: infoAt(running, at)},
			{Path: RevisionInfoPath(testModel, unknown), ValidatedAt: late, Body: infoAt(unknown, at)},
			{Path: RefsPath(second), ValidatedAt: late, Body: []byte(`{"branches":[` + strings.Join([]string{
				branch("dev", crowded), branch("beta", crowded), branch("main", crowded), branch("next", crowded),
			}, ",") + `],"tags":[` + branch("v2", crowded) + `],"converts":[]}`)},
		},
		commits: map[int64]string{7: left}, attrs: map[int64][]byte{7: attrs},
	}
	of := func(model string, versions ...string) (out []formats.NameVersion) {
		for _, v := range versions {
			out = append(out, formats.NameVersion{Name: model, Version: v})
		}
		return out
	}
	asked := append(of(testModel, current, left, running, unknown, c("6"), "main", current), of(second, crowded)...)
	remote := formats.RepoRef{ID: 4, Class: formats.Remote, Format: ID}
	got, err := New().VersionNames(context.Background(), portsOf{st}, remote, asked)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ref := func(name, kind string) formats.VersionRef { return formats.VersionRef{Name: name, Kind: kind} }
	want := map[formats.NameVersion]formats.VersionName{
		{Name: testModel, Version: current}: {Refs: []formats.VersionRef{ref("main", refBranch)}, CommittedAt: day},
		{Name: testModel, Version: left}:    {Refs: []formats.VersionRef{ref("main", refFormer)}, CommittedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)},
		{Name: testModel, Version: running}: {Refs: []formats.VersionRef{ref("v1", refRevision)}, CommittedAt: day},
		{Name: testModel, Version: unknown}: {CommittedAt: day},
		{Name: second, Version: crowded}:    {Refs: []formats.VersionRef{ref("main", refBranch), ref("beta", refBranch), ref("dev", refBranch)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("named\n%v\nwant\n%v", got, want)
	}
	if st.nameReads != 1 {
		t.Errorf("the documents were read %d times for one list", st.nameReads)
	}
	if got, err := New().VersionNames(context.Background(), portsOf{st}, formats.RepoRef{ID: 4, Class: formats.Virtual, Format: ID}, asked); err != nil || len(got) != 0 {
		t.Errorf("a virtual repository: %v, %v", got, err)
	}
}

// TestR_UI_283_ALocalCommitIsNamedByItsBranchesAndTags: a commit of a local repository is named by the branches and tags on it, the default
// branch first and at most three, and by its time; one no name names has its time alone, and an unknown one is absent. Unit, milliseconds.
func TestR_UI_283_ALocalCommitIsNamedByItsBranchesAndTags(t *testing.T) {
	st := &memStore{}
	named, bare := strings.Repeat("a", 40), strings.Repeat("b", 40)
	ctx := context.Background()
	for v, c := range map[int64]string{1: named, 2: bare} {
		if err := st.PutLocalCommit(ctx, nil, rows.NewLocalCommit{RepoID: 4, Package: testModel, Commit: c, VersionID: v}); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []rows.LocalRef{{Name: "beta", Kind: refBranch}, {Name: "main", Kind: refBranch}, {Name: "v1.0", Kind: refTag}, {Name: "v1.1", Kind: refTag}} {
		r.VersionID, r.Commit = 1, named
		if err := st.SetLocalRef(ctx, nil, 4, testModel, r); err != nil {
			t.Fatal(err)
		}
	}
	name := func(c string) formats.NameVersion { return formats.NameVersion{Name: testModel, Version: c} }
	got, err := New().VersionNames(ctx, portsOf{st}, formats.RepoRef{ID: 4, Class: formats.Local, Format: ID},
		[]formats.NameVersion{name(named), name(bare), name(strings.Repeat("c", 40)), name("main")})
	if err != nil || len(got) != 2 {
		t.Fatalf("named %v, %v, want the two commits", got, err)
	}
	want := []formats.VersionRef{{Name: "main", Kind: refBranch}, {Name: "beta", Kind: refBranch}, {Name: "v1.0", Kind: refTag}}
	if n := got[name(named)]; !reflect.DeepEqual(n.Refs, want) || n.CommittedAt.IsZero() {
		t.Errorf("the named commit = %+v, want %v and a time", n, want)
	}
	if n := got[name(bare)]; len(n.Refs) != 0 || n.CommittedAt.IsZero() {
		t.Errorf("the commit without a name = %+v, want a time alone", n)
	}
}

// TestR_UI_283_ACommitOfAModelPastTheBoundsIsNamedByItsVersion: what one call reads is bounded. A model with a document larger than the
// bound of one, or whose documents are more than what is left of the call's, is named from what its stored commits recorded alone, a
// commit without that is absent, and the models beside it are named by their refs. Unit, milliseconds, 9 MiB of white space in memory.
func TestR_UI_283_ACommitOfAModelPastTheBoundsIsNamedByItsVersion(t *testing.T) {
	commit := strings.Repeat("a", 40)
	attrs, err := json.Marshal(versionAttributes{Kind: "commit", StoredAs: "v1", CommittedAt: "2026-11-20T09:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	small := infoAt(commit, "2026-12-01T10:00:00.000Z")
	large := append(append([]byte{}, small...), []byte(strings.Repeat(" ", rows.MaxNameDocument))...)
	half := append(append([]byte{}, small...), []byte(strings.Repeat(" ", rows.MaxNameDocument/2))...)
	docs := []rows.Document{
		{Path: InfoPath("acme/large"), Body: large},
		{Path: InfoPath("acme/small"), Body: small},
	}
	for i := range rows.MaxNameBytes/len(half) + 1 {
		docs = append(docs, rows.Document{Path: RevisionInfoPath("acme/many", fmt.Sprintf("r%d", i)), Body: half})
	}
	st := &memStore{docs: docs, commits: map[int64]string{7: commit}, attrs: map[int64][]byte{7: attrs}}
	name := func(model string) formats.NameVersion { return formats.NameVersion{Name: model, Version: commit} }
	remote := formats.RepoRef{ID: 4, Class: formats.Remote, Format: ID}
	of := []formats.NameVersion{name("acme/large"), name("acme/many"), name("acme/small")}
	got, err := New().VersionNames(context.Background(), portsOf{st}, remote, of)
	if err != nil {
		t.Fatal(err)
	}
	for model, want := range map[string]formats.VersionRef{
		"acme/large": {Name: "v1", Kind: refFormer}, "acme/many": {Name: "v1", Kind: refFormer}, "acme/small": {Name: "main", Kind: refBranch},
	} {
		if n := got[name(model)]; len(n.Refs) != 1 || n.Refs[0] != want || n.CommittedAt.IsZero() {
			t.Errorf("%s is named %+v, want %+v and a date", model, n, want)
		}
	}
	st.commits = nil
	if got, err := New().VersionNames(context.Background(), portsOf{st}, remote, of); err != nil || len(got) != 1 {
		t.Errorf("without a stored commit: %v, %v; want the small model's alone", got, err)
	}
}
