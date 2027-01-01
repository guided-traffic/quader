package v1

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// namerFunc is a FileNamer of a test.
type namerFunc func([]formats.FileRef) (map[formats.FileRef]string, error)

func (f namerFunc) FileNames(_ context.Context, files []formats.FileRef) (map[formats.FileRef]string, error) {
	return f(files)
}

// TestR_UI_283_AFolderNamesAFileAtAContentAddress: the member label stands on the entry whose whole path, in the repository that holds it,
// the namer names, a merged folder's in its member; an entry with a name of its own carries none, and an answer without the namer is the
// listing as it is. Unit, milliseconds, no data.
func TestR_UI_283_AFolderNamesAFileAtAContentAddress(t *testing.T) {
	all, member := qname.Repo{Project: "platform", Key: "all"}, qname.Repo{Project: "platform", Key: "gems"}
	reps := func() []childRep {
		return []childRep{
			{Child: items.Child{Path: "acme-1.0-a6fa4896.gem", Kind: items.KindFile}},
			{Child: items.Child{Path: "acme-1.0.gem", Kind: items.KindFile}},
			{Child: items.Child{Path: "specs", Kind: items.KindFolder}},
			{Child: items.Child{Path: "acme-1.0-a6fa4896.gem", Kind: items.KindFile, ResolvedFrom: "gems", Member: member}},
			// An endpoint with exposure rules is not told the member, whose file it is all the same (R-EP-018).
			{Child: items.Child{Path: "acme-1.0-a6fa4896.gem", Kind: items.KindFile, Member: member}},
		}
	}
	calls := 0
	s := &Server{o: Options{FileNames: namerFunc(func(files []formats.FileRef) (map[formats.FileRef]string, error) {
		calls++
		if len(files) != 5 {
			t.Errorf("asked for %v, want the five entries", files)
		}
		return map[formats.FileRef]string{
			{Repo: all, Path: "gems/acme-1.0-a6fa4896.gem"}:    "arm64-darwin, Ruby 4.0",
			{Repo: member, Path: "gems/acme-1.0-a6fa4896.gem"}: "java",
		}, nil
	})}}
	got := reps()
	if err := s.childrenLabels(context.Background(), all, "gems", got); err != nil || calls != 1 {
		t.Fatalf("error %v after %d reads, want one read", err, calls)
	}
	for i, want := range []string{"arm64-darwin, Ruby 4.0", "", "", "java", "java"} {
		if l := derefStr(got[i].Label); l != want {
			t.Errorf("entry %d has the label %q, want %q", i, l, want)
		}
	}
	if err := (&Server{}).childrenLabels(context.Background(), all, "gems", reps()); err != nil {
		t.Errorf("without a namer: %v", err)
	}
	s.o.FileNames = namerFunc(func([]formats.FileRef) (map[formats.FileRef]string, error) { return nil, errors.New("no database") })
	if err := s.childrenLabels(context.Background(), all, "gems", reps()); err == nil {
		t.Error("a read that failed is answered as a listing without labels")
	}
}

// timerFunc is a FolderTimer of a test.
type timerFunc func([]items.FolderRef) (map[items.FolderRef]time.Time, error)

func (f timerFunc) FolderTimes(_ context.Context, folders []items.FolderRef) (map[items.FolderRef]time.Time, error) {
	return f(folders)
}

// TestR_UI_283_AFolderNamedByAHashCarriesWhatNamesIt: an entry of a listing and each folder on an item's path carry the words and the
// time of a folder whose name is a hash; a file's own name is not among its path's, a folder of a name of its own is absent, and an item
// without such a folder carries no member. Unit, milliseconds, no data.
func TestR_UI_283_AFolderNamedByAHashCarriesWhatNamesIt(t *testing.T) {
	repo := qname.Repo{Project: "platform", Key: "conan"}
	at := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	const rev, pkg = "acme/1.0/_/_/a1", "acme/1.0/_/_/a1/package/c3"
	words := "Linux · x86_64"
	asked := 0
	s := &Server{o: Options{
		FileNames: namerFunc(func([]formats.FileRef) (map[formats.FileRef]string, error) {
			return map[formats.FileRef]string{{Repo: repo, Path: pkg}: words}, nil
		}),
		FolderTimes: timerFunc(func(folders []items.FolderRef) (map[items.FolderRef]time.Time, error) {
			asked = len(folders)
			return map[items.FolderRef]time.Time{{Repo: repo, Path: rev}: at}, nil
		}),
	}}
	reps := []childRep{{Child: items.Child{Path: "a1", Kind: items.KindFolder}}, {Child: items.Child{Path: "b2", Kind: items.KindFolder}}, {Child: items.Child{Path: "a1", Kind: items.KindFile}}}
	if err := s.childrenLabels(context.Background(), repo, "acme/1.0/_/_", reps); err != nil || asked != 2 ||
		reps[0].RevisedAt == nil || !reps[0].RevisedAt.Equal(at) || reps[1].RevisedAt != nil || reps[2].RevisedAt != nil {
		t.Fatalf("entries = %+v after asking for %d folders, %v", reps, asked, err)
	}

	want := []pathNameRep{{Path: rev, RevisedAt: &at}, {Path: pkg, Label: &words}}
	got, err := s.pathNames(context.Background(), items.Item{Repository: repo, Path: pkg, Kind: items.KindFolder})
	if err != nil || !reflect.DeepEqual(got, want) || asked != 7 {
		t.Errorf("a folder's path = %+v, %v after asking for %d folders", got, err, asked)
	}
	got, err = s.pathNames(context.Background(), items.Item{Repository: repo, Path: pkg + "/conan_package.tgz", Kind: items.KindFile})
	if err != nil || !reflect.DeepEqual(got, want) || asked != 7 {
		t.Errorf("a file's path = %+v, %v after asking for %d folders", got, err, asked)
	}
	for _, it := range []items.Item{{Repository: repo, Kind: items.KindFolder}, {Repository: repo, Path: "notes.txt", Kind: items.KindFile}, {Repository: repo, Path: "acme/1.0", Kind: items.KindFolder}} {
		if got, err := s.pathNames(context.Background(), it); err != nil || got != nil {
			t.Errorf("%q = %+v, %v; want no member", it.Path, got, err)
		}
	}
	s.o.FolderTimes = timerFunc(func([]items.FolderRef) (map[items.FolderRef]time.Time, error) { return nil, errors.New("no database") })
	if err := s.childrenLabels(context.Background(), repo, "", reps); err == nil {
		t.Error("a read that failed is answered as a listing without times")
	}
	if _, err := s.pathNames(context.Background(), items.Item{Repository: repo, Path: rev, Kind: items.KindFolder}); err == nil {
		t.Error("a read that failed is answered as an item without its folders' names")
	}
}
