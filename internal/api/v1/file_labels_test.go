package v1

import (
	"context"
	"errors"
	"testing"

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
// the namer names, a merged folder's in its member; a folder is not asked for, an entry with a name of its own carries none, and an answer
// without the namer is the listing as it is. Unit, milliseconds, no data.
func TestR_UI_283_AFolderNamesAFileAtAContentAddress(t *testing.T) {
	all, member := qname.Repo{Project: "platform", Key: "all"}, qname.Repo{Project: "platform", Key: "gems"}
	reps := func() []childRep {
		return []childRep{
			{Child: items.Child{Path: "acme-1.0-a6fa4896.gem", Kind: items.KindFile}},
			{Child: items.Child{Path: "acme-1.0.gem", Kind: items.KindFile}},
			{Child: items.Child{Path: "acme-1.0-a6fa4896.gem", Kind: items.KindFolder}},
			{Child: items.Child{Path: "acme-1.0-a6fa4896.gem", Kind: items.KindFile, ResolvedFrom: "gems", Member: member}},
			// An endpoint with exposure rules is not told the member, whose file it is all the same (R-EP-018).
			{Child: items.Child{Path: "acme-1.0-a6fa4896.gem", Kind: items.KindFile, Member: member}},
		}
	}
	calls := 0
	s := &Server{o: Options{FileNames: namerFunc(func(files []formats.FileRef) (map[formats.FileRef]string, error) {
		calls++
		if len(files) != 4 {
			t.Errorf("asked for %v, want the four files", files)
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
