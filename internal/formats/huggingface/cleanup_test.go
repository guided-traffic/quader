package huggingface

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// tooLargePort is a data port whose stored refs exceed the bounds of the read.
type tooLargePort struct{ Store }

func (tooLargePort) RefDocuments(context.Context, int64, []rows.RefsQuery, func(string, string, string) bool) (map[string][]rows.Document, error) {
	return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "too many stored documents")
}

// TestR_HF_004_ACleanupRuleKeepsEveryCommitARefNames: a cleanup rule keeps every commit of a remote's model that a branch, a tag or a
// named revision resolves to in the stored documents, each name at the commit its newest document names (Q-HF-82): main moved by the
// default branch's model info the remote read after the refs protects its new commit, not its old one; the tag v1, which the refs do not
// list yet, protects its commit through the model info read after them; the model info of a commit, another model's documents and a
// listing protect nothing. The models of a page are read at once and answer as each alone (formattest.CheckCleanupProtector, storage.md
// Q-STOR-829). A class without stored refs protects nothing, and a read past its bounds fails instead of protecting nothing (storage.md
// R-STOR-038). Unit, milliseconds, eight documents of a few hundred bytes.
func TestR_HF_004_ACleanupRuleKeepsEveryCommitARefNames(t *testing.T) {
	c := func(d string) string { return strings.Repeat(d, 40) }
	oldMain, newMain, release, tag, exp, pinned, other := c("1"), c("2"), c("3"), c("4"), c("5"), c("6"), c("7")
	hour, minute := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	refs := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + oldMain + `"},` +
		`{"name":"release","ref":"refs/heads/release","targetCommit":"` + release + `"}],"tags":[],"converts":[]}`
	st := &memStore{docs: []rows.Document{
		{Path: RefsPath(testModel), ValidatedAt: hour, Body: []byte(refs)},
		{Path: InfoPath(testModel), ValidatedAt: minute, Body: modelInfoDoc(testModel, newMain)},
		{Path: RevisionInfoPath(testModel, "v1"), ValidatedAt: hour.Add(time.Second), Body: modelInfoDoc(testModel, tag)},
		{Path: RevisionInfoPath(testModel, "exp"), ValidatedAt: minute, Body: modelInfoDoc(testModel, exp)},
		{Path: RevisionInfoPath(testModel, pinned), ValidatedAt: minute, Body: modelInfoDoc(testModel, pinned)},
		{Path: ListingPath(testModel, pinned), ValidatedAt: minute, Body: listingDoc(commitFiles(pinned))},
		{Path: InfoPath(testModel + "-2"), ValidatedAt: minute, Body: modelInfoDoc(testModel+"-2", other)},
		{Path: RevisionInfoPath(testModel+"-2", "main"), ValidatedAt: minute, Body: modelInfoDoc(testModel+"-2", other)},
	}}
	remote := formats.RepoRef{ID: 4, Class: formats.Remote}
	got := formattest.CheckCleanupProtector(t, New(), portsOf{st}, remote, []string{testModel, testModel + "-2", "acme/absent"})
	ref := func(name string) []formats.Protection {
		return []formats.Protection{{Kind: formats.ProtectedRef, Detail: name}}
	}
	want := map[string]map[string][]formats.Protection{
		testModel:        {newMain: ref("main"), release: ref("release"), tag: ref("v1"), exp: ref("exp")},
		testModel + "-2": {other: ref("main")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("protected %v, want %v", got, want)
	}
	if got, err := New().CleanupProtected(context.Background(), portsOf{st}, formats.RepoRef{ID: 4, Class: formats.Local}, []string{testModel}); err != nil || len(got) != 0 {
		t.Errorf("the class local: %v, %v", got, err)
	}
	if got, err := New().CleanupProtected(context.Background(), portsOf{tooLargePort{st}}, remote, []string{testModel}); errs.KindOf(err) != errs.TooLarge {
		t.Errorf("a read past its bounds: %v, %v, want the error", got, err)
	}
}

// TestR_HF_004_ANameTheUpstreamDeletedKeepsNoCommit: a branch or a tag protects its last commit from a cleanup rule until the remote
// learned that the upstream deleted it (Q-HF-15490): the refs, read after the name's own model info, no longer list it, or the upstream
// answered that the revision exists no longer while another document of the model was confirmed after that. A name of a model of which
// nothing is confirmed any more, main, a pull request's ref the refs do not list, an abbreviated commit, and a name read again after
// the deletion keep theirs. Unit, milliseconds, documents of a few hundred bytes.
func TestR_HF_004_ANameTheUpstreamDeletedKeepsNoCommit(t *testing.T) {
	c := func(d string) string { return strings.Repeat(d, 40) }
	main, named := c("1"), c("2")
	at := func(minutes int) time.Time {
		return time.Date(2026, 12, 1, 12, minutes, 0, 0, time.UTC)
	}
	refs := func(minute int, names ...string) rows.Document {
		body := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + main + `"}`
		for _, n := range names {
			body += `,{"name":"` + n + `","ref":"refs/heads/` + n + `","targetCommit":"` + named + `"}`
		}
		return rows.Document{Path: RefsPath(testModel), ValidatedAt: at(minute), Body: []byte(body + `],"tags":[],"converts":[]}`)}
	}
	info := func(minute int) rows.Document {
		return rows.Document{Path: InfoPath(testModel), ValidatedAt: at(minute), Body: modelInfoDoc(testModel, main)}
	}
	revision := func(name string, minute int) rows.Document {
		return rows.Document{Path: RevisionInfoPath(testModel, name), ValidatedAt: at(minute), Body: modelInfoDoc(testModel, named)}
	}
	gone := func(d rows.Document, minute int) rows.Document {
		d.GoneAt = at(minute)
		return d
	}
	broken := refs(9)
	broken.Body = []byte(`{"branches":`)
	for _, tc := range []struct {
		name string
		docs []rows.Document
		want string // the name that protects the commit, "" for none
	}{
		{"the refs read later do not list it", []rows.Document{revision("v1", 1), refs(2)}, ""},
		{"the refs read before it do not list it", []rows.Document{revision("v1", 2), refs(1)}, "v1"},
		{"the refs read later list it", []rows.Document{revision("v1", 1), refs(2, "v1")}, "v1"},
		{"refs that do not parse say nothing", []rows.Document{revision("v1", 1), broken}, "v1"},
		{"the upstream answers it no longer, main confirmed since", []rows.Document{gone(revision("v1", 1), 2), info(3)}, ""},
		{"the same, still in the refs read before", []rows.Document{refs(1, "v1"), gone(revision("v1", 1), 2), info(3)}, ""},
		{"the same, in the refs read again", []rows.Document{gone(revision("v1", 1), 2), refs(3, "v1")}, "v1"},
		{"the upstream answers it no longer, nothing confirmed since", []rows.Document{info(1), gone(revision("v1", 1), 2)}, "v1"},
		{"the upstream answers nothing of the model any longer", []rows.Document{gone(info(1), 3), gone(refs(1, "v1"), 3), gone(revision("v1", 1), 2)}, "v1"},
		{"a pull request's ref, which the refs do not list", []rows.Document{revision("refs/pr/1", 1), refs(2)}, "refs/pr/1"},
		{"an abbreviated commit, which the refs do not list", []rows.Document{revision("2222222", 1), refs(2)}, "2222222"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := New().CleanupProtected(context.Background(), portsOf{&memStore{docs: tc.docs}}, formats.RepoRef{ID: 4, Class: formats.Remote}, []string{testModel})
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, p := range got[testModel][named] {
				names = append(names, p.Detail)
			}
			if s := strings.Join(names, " "); s != tc.want {
				t.Errorf("the commit is protected by %q, want %q", s, tc.want)
			}
		})
	}
	t.Run("main stays protected when refs read later list no main", func(t *testing.T) {
		other := refs(2)
		other.Body = []byte(`{"branches":[{"name":"trunk","ref":"refs/heads/trunk","targetCommit":"` + named + `"}],"tags":[],"converts":[]}`)
		got, err := New().CleanupProtected(context.Background(), portsOf{&memStore{docs: []rows.Document{info(1), other}}}, formats.RepoRef{ID: 4, Class: formats.Remote}, []string{testModel})
		if err != nil || len(got[testModel][main]) != 1 {
			t.Errorf("main's commit: %v, %v", got, err)
		}
	})
}

// TestR_HF_014_ACommitLeavesTheListsWithItsLastCachedFile: a commit a remote stored stays listed while one of its files is cached, led by
// the first of them, and leaves with the last; the next fetch lists it again. Unit, three files of a few dozen bytes.
func TestR_HF_014_ACommitLeavesTheListsWithItsLastCachedFile(t *testing.T) {
	h := formattest.NewHost(New(), formattest.HostOptions{Data: &memStore{}, Class: formats.Remote, RemoteURL: hubURL, Remote: upstream()})
	fill := fillCommit(testModel, keptCommit)
	if err := fill(h); err != nil {
		t.Fatal(err)
	}
	remove := func(paths ...string) {
		t.Helper()
		for i, p := range paths {
			paths[i] = FilePath(testModel, keptCommit, p)
		}
		if err := h.Remove(t.Context(), nil, "delete", paths...); err != nil {
			t.Fatal(err)
		}
	}
	remove("config.json")
	left := h.StoredVersions()
	if len(left) != 1 || left[0].Version != keptCommit || left[0].LeadPath != FilePath(testModel, keptCommit, "README.md") {
		t.Fatalf("with two files cached the remote lists %+v, want the commit led by its first file", left)
	}
	rev := h.RevSeq(testModel)
	remove("README.md", "model.gguf")
	if left := h.StoredVersions(); len(left) != 0 || h.RevSeq(testModel) <= rev {
		t.Fatalf("without a cached file the remote lists %+v at the revision %d after %d", left, h.RevSeq(testModel), rev)
	}
	if err := fill(h); err != nil {
		t.Fatal(err)
	}
	if left := h.StoredVersions(); len(left) != 1 {
		t.Errorf("fetched again the remote lists %+v, want the commit", left)
	}
}
