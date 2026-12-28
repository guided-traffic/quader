package repodata_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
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
		entry{"zlib-1.3-0.tar.bz2.conda", `{"build":"0.tar.bz2","name":"zlib","version":"1.3"}`}, // a file name whose build holds a dot: a .conda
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
	if want := []repodata.MergeStats{{Written: 2}, {Written: 3, Unreadable: 1}, {Written: 3, Duplicate: 1}, {}}; !slices.Equal(stats, want) {
		t.Fatalf("the members' counts %+v, want %+v", stats, want)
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

// TestR_CONDA_018_ARecordIsHeldToItsFileName: a client takes a record's name, version and build from its members, by their exact names,
// so a merge takes a record only where these say what the file name says, and subdir and fn where the record has them, and where it names no
// address of its own; another is left out and counted. A record that two readers read differently refuses the member's index: of a name used twice conda and mamba take the
// first, conda's classic solver the last [V-run]. Unit tier, documents of about 200 bytes, microseconds.
func TestR_CONDA_018_ARecordIsHeldToItsFileName(t *testing.T) {
	for _, c := range []struct {
		name, record        string
		written, unreadable int
		refused             bool
	}{
		{name: "the file name's", record: `{"name":"a","version":"1","build":"0"}`, written: 1},
		{name: "with subdir and fn", record: `{"name":"a","version":"1","build":"0","subdir":"noarch","fn":"a-1-0.conda"}`, written: 1},
		{name: "another Name beside it", record: `{"name":"a","Name":"b","version":"1","build":"0"}`, written: 1},
		{name: "Name alone", record: `{"Name":"a","version":"1","build":"0"}`, unreadable: 1},
		{name: "another name with the file name's Name", record: `{"name":"b","Name":"a","version":"1","build":"0"}`, unreadable: 1},
		{name: "another version", record: `{"name":"a","version":"9","build":"0"}`, unreadable: 1},
		{name: "no version", record: `{"name":"a","build":"0"}`, unreadable: 1},
		{name: "another build", record: `{"name":"a","version":"1","build":"9"}`, unreadable: 1},
		{name: "another subdir", record: `{"name":"a","version":"1","build":"0","subdir":"linux-64"}`, unreadable: 1},
		{name: "another fn", record: `{"name":"a","version":"1","build":"0","fn":"b-1-0.conda"}`, unreadable: 1},
		{name: "empty addresses, and a base_url, which no client reads there", record: `{"name":"a","version":"1","build":"0","url":"","urls":[],"base_url":"x"}`, written: 1},
		{name: "a url", record: `{"name":"a","version":"1","build":"0","url":"https://cdn.example.test/a-1-0.conda"}`, unreadable: 1},
		{name: "urls", record: `{"name":"a","version":"1","build":"0","urls":["https://cdn.example.test/a-1-0.conda"]}`, unreadable: 1},
		{name: "a name that is no text", record: `{"name":["a"],"version":"1","build":"0"}`, unreadable: 1},
		{name: "name twice, the last the file name's", record: `{"name":"b","name":"a","version":"1","build":"0"}`, refused: true},
		{name: "name twice, the first the file name's", record: `{"name":"a","\u006eame":"b","version":"1","build":"0"}`, refused: true},
		{name: "a byte that is no UTF-8", record: "{\"name\":\"a\",\"version\":\"1\",\"build\":\"0\",\"x\":\"\xff\"}", refused: true},
		{name: "half a surrogate pair", record: `{"name":"a","version":"1","build":"0","x":{"y":"\udc00"}}`, refused: true},
	} {
		doc := &opener{doc: []byte(`{"packages.conda":{"a-1-0.conda":` + c.record + `}}`)}
		w := repodata.NewWriter(io.Discard, "noarch")
		stats, err := repodata.Merge(context.Background(), w, []repodata.Member{{Open: doc.open}}, nil, untrusted.Limits{})
		if c.refused != untrusted.IsRefused(err) || !c.refused && err != nil || !slices.Equal(stats, []repodata.MergeStats{{Written: c.written, Unreadable: c.unreadable}}) {
			t.Errorf("%s: %+v, %v", c.name, stats, err)
		}
	}
}

// rowsOf are entries as a member's own records.
func rowsOf(entries ...entry) *repodata.Rows {
	names := map[string]bool{}
	files := map[string]condapkg.FileName{}
	for _, e := range entries {
		f, err := condapkg.ParseFileName(e.file)
		if err != nil {
			panic(err)
		}
		files[e.file], names[f.Name] = f, true
	}
	return &repodata.Rows{
		Names: maps.Keys(names),
		Read: func(_ context.Context, t condapkg.Type, keep func(condapkg.FileName) bool, add func(repodata.Entry) error) error {
			for _, e := range entries {
				if f := files[e.file]; f.Type == t && keep(f) {
					if err := add(repodata.Entry{Type: t, File: e.file, Record: []byte(e.record)}); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
}

// TestR_CONDA_018_AMembersOwnRecords: a member read from its rows gives the bytes the same member gave as a document, after a member that
// has one of its names and before one that has another; its records do not count toward the bound of one merge, and its names do. Unit
// tier, three members of a few records, microseconds.
func TestR_CONDA_018_AMembersOwnRecords(t *testing.T) {
	own := []entry{
		{"acme-1.0-0.tar.bz2", rec("acme", "1.0")},
		{"zlib-1.3-0.tar.bz2", rec("zlib", "1.3")},
		{"acme-1.1-0.conda", rec("acme", "1.1")},
		{"tool-1.0-0.conda", rec("tool", "1.0")},
		{"zlib-1.4-0.conda", rec("zlib", "1.4")},
	}
	first := &opener{doc: classic(t, "linux-64", entry{"tool-3.0-0.conda", rec("tool", "3.0")})}
	last := &opener{doc: classic(t, "linux-64", entry{"acme-9.0-0.conda", rec("acme", "9.0")}, entry{"rich-14.0-0.conda", rec("rich", "14.0")})}
	merged := func(m repodata.Member, names, records int) (string, error) {
		m.Keep = func(f condapkg.FileName) bool { return f.String() != "zlib-1.3-0.tar.bz2" }
		var out bytes.Buffer
		w := repodata.NewWriter(&out, "linux-64")
		_, err := repodata.MergeWithin(context.Background(), w, []repodata.Member{{Open: first.open}, m, {Open: last.open}}, names, records)
		return out.String(), errors.Join(err, w.Close())
	}
	doc := repodata.Member{Open: (&opener{doc: classic(t, "linux-64", own...)}).open}
	want, err := merged(doc, repodata.MaxMergedNames, repodata.MaxMergedRecords)
	if err != nil {
		t.Fatal(err)
	}
	// Two records of the other members and four names: the member's own records are not counted, its names are.
	got, err := merged(repodata.Member{Rows: rowsOf(own...)}, 4, 2)
	if err != nil || got != want {
		t.Errorf("the member's rows gave, %v\n%s\nits document\n%s", err, got, want)
	}
	if _, err := merged(doc, 4, 2); !errors.Is(err, repodata.ErrMergeTooLarge) {
		t.Errorf("a document's records passed the bound: %v", err)
	}
	if _, err := merged(repodata.Member{Rows: rowsOf(own...)}, 3, 2); !errors.Is(err, repodata.ErrMergeTooLarge) {
		t.Errorf("a name past the bound: %v", err)
	}
}
