package huggingface

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// tooLargePort is a data port whose stored refs exceed the bounds of the read.
type tooLargePort struct{ Store }

func (tooLargePort) RefDocuments(context.Context, int64, rows.RefsQuery, func(string, string) bool) ([]rows.Document, error) {
	return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "too many stored documents")
}

// TestR_HF_004_ACleanupRuleKeepsEveryCommitARefNames: a cleanup rule keeps every commit of a remote's model that a branch, a tag or a
// named revision resolves to in the stored documents, each name at the commit its newest document names (Q-HF-82): main moved by the
// default branch's model info the remote read after the refs protects its new commit, not its old one; the tag v1, gone from the refs the
// remote read again, protects its last commit through its held model info; the model info of a commit, another model's documents and a
// listing protect nothing. A class without stored refs protects nothing, and a read past its bounds fails instead of protecting nothing
// (storage.md R-STOR-038). Unit, milliseconds, eight documents of a few hundred bytes.
func TestR_HF_004_ACleanupRuleKeepsEveryCommitARefNames(t *testing.T) {
	c := func(d string) string { return strings.Repeat(d, 40) }
	oldMain, newMain, release, tag, exp, pinned, other := c("1"), c("2"), c("3"), c("4"), c("5"), c("6"), c("7")
	hour, minute := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	refs := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + oldMain + `"},` +
		`{"name":"release","ref":"refs/heads/release","targetCommit":"` + release + `"}],"tags":[],"converts":[]}`
	st := &memStore{docs: []rows.Document{
		{Path: RefsPath(testModel), ValidatedAt: hour, Body: []byte(refs)},
		{Path: ModelInfoPath(testModel), ValidatedAt: minute, Body: modelInfoDoc(testModel, newMain)},
		{Path: RevisionInfoPath(testModel, "v1"), ValidatedAt: hour.Add(-time.Hour), Body: modelInfoDoc(testModel, tag)},
		{Path: RevisionInfoPath(testModel, "exp"), ValidatedAt: minute, Body: modelInfoDoc(testModel, exp)},
		{Path: RevisionInfoPath(testModel, pinned), ValidatedAt: minute, Body: modelInfoDoc(testModel, pinned)},
		{Path: ListingPath(testModel, pinned), ValidatedAt: minute, Body: listingDoc(commitFiles(pinned))},
		{Path: ModelInfoPath(testModel + "-2"), ValidatedAt: minute, Body: modelInfoDoc(testModel+"-2", other)},
		{Path: RevisionInfoPath(testModel+"-2", "main"), ValidatedAt: minute, Body: modelInfoDoc(testModel+"-2", other)},
	}}
	remote := formats.RepoRef{ID: 4, Class: formats.Remote}
	got, err := New().CleanupProtected(context.Background(), portsOf{st}, remote, testModel)
	if err != nil {
		t.Fatal(err)
	}
	ref := func(name string) []formats.Protection {
		return []formats.Protection{{Kind: formats.ProtectedRef, Detail: name}}
	}
	want := map[string][]formats.Protection{newMain: ref("main"), release: ref("release"), tag: ref("v1"), exp: ref("exp")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("protected %v, want %v", got, want)
	}
	if got, err := New().CleanupProtected(context.Background(), portsOf{st}, formats.RepoRef{ID: 4, Class: formats.Local}, testModel); err != nil || len(got) != 0 {
		t.Errorf("the class local: %v, %v", got, err)
	}
	if got, err := New().CleanupProtected(context.Background(), portsOf{st}, remote, "acme/absent"); err != nil || len(got) != 0 {
		t.Errorf("a model the remote holds no document of: %v, %v", got, err)
	}
	if got, err := New().CleanupProtected(context.Background(), portsOf{tooLargePort{st}}, remote, testModel); errs.KindOf(err) != errs.TooLarge {
		t.Errorf("a read past its bounds: %v, %v, want the error", got, err)
	}
}
