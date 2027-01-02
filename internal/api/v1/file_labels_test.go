package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// namerFunc is a FileNamer of a test.
type namerFunc func([]formats.FileRef) (map[formats.FileRef]string, error)

func (f namerFunc) FileNames(_ context.Context, files []formats.FileRef, _ formats.Shown) (map[formats.FileRef]string, error) {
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
	if err := s.childrenLabels(context.Background(), files.Caller{}, all, "gems", got); err != nil || calls != 1 {
		t.Fatalf("error %v after %d reads, want one read", err, calls)
	}
	for i, want := range []string{"arm64-darwin, Ruby 4.0", "", "", "java", "java"} {
		if l := derefStr(got[i].Label); l != want {
			t.Errorf("entry %d has the label %q, want %q", i, l, want)
		}
	}
	if err := (&Server{}).childrenLabels(context.Background(), files.Caller{}, all, "gems", reps()); err != nil {
		t.Errorf("without a namer: %v", err)
	}
	s.o.FileNames = namerFunc(func([]formats.FileRef) (map[formats.FileRef]string, error) { return nil, errors.New("no database") })
	if err := s.childrenLabels(context.Background(), files.Caller{}, all, "gems", reps()); err == nil {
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
	if err := s.childrenLabels(context.Background(), files.Caller{}, repo, "acme/1.0/_/_", reps); err != nil || asked != 2 ||
		reps[0].RevisedAt == nil || !reps[0].RevisedAt.Equal(at) || reps[1].RevisedAt != nil || reps[2].RevisedAt != nil {
		t.Fatalf("entries = %+v after asking for %d folders, %v", reps, asked, err)
	}

	want := []pathNameRep{{Path: rev, folderName: folderName{RevisedAt: &at}}, {Path: pkg, Label: &words}}
	got, err := s.pathNames(context.Background(), files.Caller{}, repo, items.Item{Repository: repo, Path: pkg, Kind: items.KindFolder})
	if err != nil || !reflect.DeepEqual(got, want) || asked != 7 {
		t.Errorf("a folder's path = %+v, %v after asking for %d folders", got, err, asked)
	}
	got, err = s.pathNames(context.Background(), files.Caller{}, repo, items.Item{Repository: repo, Path: pkg + "/conan_package.tgz", Kind: items.KindFile})
	if err != nil || !reflect.DeepEqual(got, want) || asked != 7 {
		t.Errorf("a file's path = %+v, %v after asking for %d folders", got, err, asked)
	}
	for _, it := range []items.Item{{Repository: repo, Kind: items.KindFolder}, {Repository: repo, Path: "notes.txt", Kind: items.KindFile}, {Repository: repo, Path: "acme/1.0", Kind: items.KindFolder}} {
		if got, err := s.pathNames(context.Background(), files.Caller{}, repo, it); err != nil || got != nil {
			t.Errorf("%q = %+v, %v; want no member", it.Path, got, err)
		}
	}
	s.o.FolderTimes = timerFunc(func([]items.FolderRef) (map[items.FolderRef]time.Time, error) { return nil, errors.New("no database") })
	if err := s.childrenLabels(context.Background(), files.Caller{}, repo, "", reps); err == nil {
		t.Error("a read that failed is answered as a listing without times")
	}
	if _, err := s.pathNames(context.Background(), files.Caller{}, repo, items.Item{Repository: repo, Path: rev, Kind: items.KindFolder}); err == nil {
		t.Error("a read that failed is answered as an item without its folders' names")
	}
}

// versionerFunc is a FolderVersioner of a test.
type versionerFunc func([]formats.FileRef) (map[formats.FileRef]formats.VersionName, error)

func (f versionerFunc) FolderVersions(_ context.Context, folders []formats.FileRef, _ formats.Shown) (map[formats.FileRef]formats.VersionName, error) {
	return f(folders)
}

// TestR_UI_283_ACommitsFolderCarriesItsRefsAndTime: an entry of a listing and a folder on an item's path that a commit names carry the
// branches and tags on it and its time; a file is not asked for, and a read that failed leaves the folders unnamed and the answer whole.
// Unit, milliseconds, no data.
func TestR_UI_283_ACommitsFolderCarriesItsRefsAndTime(t *testing.T) {
	repo := qname.Repo{Project: "platform", Key: "models"}
	at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	const commit = "models/acme/tiny/c1"
	var fail error
	asked := 0
	s := &Server{o: Options{FolderVersions: versionerFunc(func(folders []formats.FileRef) (map[formats.FileRef]formats.VersionName, error) {
		asked = len(folders)
		return map[formats.FileRef]formats.VersionName{{Repo: repo, Path: commit}: {
			Refs: []formats.VersionRef{{Name: "main", Kind: "branch"}, {Name: "v1.0", Kind: "tag"}}, CommittedAt: at,
		}}, fail
	})}}
	reps := func() []childRep {
		return []childRep{{Child: items.Child{Path: "c1", Kind: items.KindFolder}}, {Child: items.Child{Path: "c2", Kind: items.KindFolder}}, {Child: items.Child{Path: "c1", Kind: items.KindFile}}}
	}
	got := reps()
	if err := s.childrenLabels(context.Background(), files.Caller{}, repo, "models/acme/tiny", got); err != nil || asked != 2 {
		t.Fatalf("%v after asking for %d folders", err, asked)
	}
	b, err := json.Marshal(got[0])
	var doc struct {
		Refs        []gen.PackageVersionRef
		CommittedAt time.Time
	}
	if err != nil || json.Unmarshal(b, &doc) != nil || len(doc.Refs) != 2 || doc.Refs[0].Name != "main" || !doc.CommittedAt.Equal(at) {
		t.Errorf("the commit's folder is answered %s, %v", b, err)
	}
	if got[1].folderName != (folderName{}) || got[2].folderName != (folderName{}) {
		t.Errorf("the entries beside it = %+v", got[1:])
	}
	names, err := s.pathNames(context.Background(), files.Caller{}, repo, items.Item{Repository: repo, Path: commit + "/config.json", Kind: items.KindFile})
	if err != nil || len(names) != 1 || names[0].Path != commit || names[0].Refs == nil || names[0].CommittedAt == nil {
		t.Errorf("the path of a file below it = %+v, %v", names, err)
	}
	fail = errors.New("no database")
	got = reps()
	if err := s.childrenLabels(context.Background(), files.Caller{}, repo, "models/acme/tiny", got); err != nil || got[0].folderName != (folderName{}) {
		t.Errorf("a read of the names that failed: %+v, %v; want the listing without them", got[0], err)
	}
}

// askingNamer hands a test the decision a FileNamer is given.
type askingNamer struct{ ask func(formats.Shown) }

func (n askingNamer) FileNames(_ context.Context, _ []formats.FileRef, shown formats.Shown) (map[formats.FileRef]string, error) {
	n.ask(shown)
	return nil, nil
}

// TestR_UI_283_ANameIsHeldToTheCallersOwnDecision: what names a row by another file is handed the decision of the files service for the
// caller, in the repository the row was read from and on its road. An item read through the virtual repository shows a file its member
// serves through it, and none of a repository the answer did not read from; on an endpoint whose rules are on the virtual repository alone the
// same file is shown on that road and not in a request on the member. Without the files service nothing is shown. Unit, milliseconds, no payload.
func TestR_UI_283_ANameIsHeldToTheCallersOwnDecision(t *testing.T) {
	s := memberServer(t, newFakeSigStore(), 3)
	local, far := qname.Repo{Project: "web", Key: "npm-local"}, qname.Repo{Project: "web", Key: "npmjs"}
	of := []formats.FileRef{{Repo: local, Path: memberFile}, {Repo: far, Path: memberFile}}
	for _, rules := range []bool{false, true} {
		asked := 0
		s.o.FileNames = askingNamer{func(shown formats.Shown) {
			asked++
			if shown == nil {
				t.Fatal("the namer is handed no decision, which is every file")
			}
			got, err := shown(t.Context(), of)
			if err != nil || !slices.Equal(got, []bool{true, false}) {
				t.Errorf("rules %v: shown %v, %v, want the member's file alone", rules, got, err)
			}
		}}
		w := onEndpoint(t, rules, func(w http.ResponseWriter, r *http.Request) {
			s.GetItem(w, r, "web", "npm-all", gen.GetItemParams{Path: ptr(memberFile)})
		})
		if w.Code != http.StatusOK || asked == 0 {
			t.Errorf("rules %v: the item %d %s after %d questions", rules, w.Code, w.Body, asked)
		}
		onEndpoint(t, rules, func(_ http.ResponseWriter, r *http.Request) {
			c, err := s.filesCaller(r, local)
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.shownTo(c, []road{{repo: local}})(r.Context(), of[:1])
			if err != nil || !slices.Equal(got, []bool{!rules}) {
				t.Errorf("rules %v: on the member itself shown %v, %v", rules, got, err)
			}
			if got, err := (&Server{}).shownTo(c, []road{{repo: local}})(r.Context(), of[:1]); err != nil || got[0] {
				t.Errorf("without the files service: shown %v, %v", got, err)
			}
		})
	}
}
