package repodata_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// opener serves a member's classic index and counts how often it was opened.
type opener struct {
	doc    []byte
	opened int
}

func (o *opener) open(context.Context) (io.ReadCloser, error) {
	o.opened++
	return io.NopCloser(bytes.NewReader(o.doc)), nil
}

func rec(name, version string) string {
	return `{"build":"0","name":"` + name + `","version":"` + version + `"}`
}

// TestR_CONDA_018_TheMergeOfMembersByName: the built classic index of linux-64 over three members of a few records. Each name comes
// whole from one member: the first that has it in linux-64 or in noarch, unless another member claims it; a member's rules keep a
// record out and a name none of whose records it keeps is not its own; a file name is written once; a record whose file name is no
// conda file name is left out. Each member's index is opened twice and never held. Unit tier, three documents under 1 KB, milliseconds.
func TestR_CONDA_018_TheMergeOfMembersByName(t *testing.T) {
	local := &opener{doc: classic(t, "linux-64",
		entry{"acme-1.0-0.tar.bz2", rec("acme", "1.0")},
		entry{"acme-1.0-0.conda", rec("acme", "1.0")},
	)}
	forge := &opener{doc: classic(t, "linux-64",
		entry{"numpy-2.3.5-0.tar.bz2", rec("numpy", "2.3.5")},
		entry{"acme-9.0-0.conda", rec("acme", "9.0")}, // the local has acme: never from here
		entry{"numpy-2.3.5-0.conda", rec("numpy", "2.3.5")},
		entry{"rich-14.0-0.conda", rec("rich", "14.0")}, // the local's noarch has rich: never from here
		entry{"tool-1.0-0.conda", rec("tool", "1.0")},   // the third member claims tool
		entry{"blocked-1.0-0.conda", rec("blocked", "1.0")},
		entry{"Not_A_File.conda", rec("x", "1")},
		entry{"zlib-1.3-0.tar.bz2.conda", rec("zlib", "1.3")}, // a file name whose build holds a dot: a .conda
	)}
	bio := &opener{doc: classic(t, "linux-64",
		entry{"numpy-1.0-0.conda", rec("numpy", "1.0")}, // the second member has numpy
		entry{"tool-2.0-0.conda", rec("tool", "2.0")},
		entry{"blocked-0.9-0.conda", rec("blocked", "0.9")}, // the second member's rules keep blocked out whole
		entry{"samtools-1.22-0.conda", rec("samtools", "1.22")},
		entry{"samtools-1.22-0.conda", rec("samtools", "1.22")}, // the same file name twice in one member
	)}
	members := []repodata.Member{
		{Open: local.open, Noarch: map[string]bool{"rich": true}},
		{Open: forge.open, Keep: func(f condapkg.FileName) bool { return f.Name != "blocked" }},
		{Open: bio.open},
		{}, // a member without this subdir
	}
	claimed := func(name string) (int, bool) { return 2, name == "tool" }
	var out bytes.Buffer
	w := repodata.NewWriter(&out, "linux-64")
	stats, err := repodata.Merge(context.Background(), w, members, claimed, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, info, err := readAll(t, out.String(), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range got {
		files = append(files, e.File)
	}
	want := []string{
		"acme-1.0-0.tar.bz2", "numpy-2.3.5-0.tar.bz2", // the .tar.bz2 records of every member first, in members' order
		"acme-1.0-0.conda", "numpy-2.3.5-0.conda", "zlib-1.3-0.tar.bz2.conda", "tool-2.0-0.conda", "blocked-0.9-0.conda", "samtools-1.22-0.conda",
	}
	if !slices.Equal(files, want) || info.Subdir != "linux-64" {
		t.Fatalf("merged\n%v\nwant\n%v", files, want)
	}
	if stats.Written != len(want) || stats.Unreadable != 1 || stats.Duplicate != 1 {
		t.Fatalf("stats %+v", stats)
	}
	if local.opened != 2 || forge.opened != 2 || bio.opened != 2 {
		t.Fatalf("opened %d, %d, %d times, want twice each", local.opened, forge.opened, bio.opened)
	}

	t.Run("a member's refusal or a cancel ends the merge", func(t *testing.T) {
		bad := &opener{doc: []byte(`{"packages":[]}`)}
		_, err := repodata.Merge(context.Background(), repodata.NewWriter(io.Discard, "noarch"), []repodata.Member{{Open: bad.open}}, nil, untrusted.Limits{})
		if !untrusted.IsRefused(err) {
			t.Fatalf("a member's bad index: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err = repodata.Merge(ctx, repodata.NewWriter(io.Discard, "noarch"), []repodata.Member{{Open: local.open}}, nil, untrusted.Limits{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("a cancelled merge: %v", err)
		}
	})
}
