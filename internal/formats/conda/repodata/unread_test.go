package repodata_test

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// recordOf is a record of exactly size bytes as written.
func recordOf(size int) string {
	const head, tail = `{"name":"b","x":"`, `"}`
	return head + strings.Repeat("y", size-len(head)-len(tail)) + tail
}

// between is a classic index of three .conda records, the second as given.
func between(file, record string) string {
	return `{"packages.conda":{"a-1-0.conda":` + rec("a", "1") + `,"` + file + `":` + record + `,"c-1-0.conda":` + rec("c", "1") + `}}`
}

func filesOf(es []repodata.Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.File)
	}
	return out
}

// TestR_CONDA_007_ARecordThatDoesNotReadCostsOnlyItself: of three records the one that does not read is left out, and the reader hands out
// the two around it; a fault of the document, one inside a record past its bound among them, still refuses it whole, and so does a
// document none of whose records reads. Unit tier, documents of a few hundred bytes, the one of a record past its bound 256 KiB,
// milliseconds.
func TestR_CONDA_007_ARecordThatDoesNotReadCostsOnlyItself(t *testing.T) {
	const max = repodata.MaxRawRecordBytes
	both, all := []string{"a-1-0.conda", "c-1-0.conda"}, []string{"a-1-0.conda", "b-1-0.conda", "c-1-0.conda"}
	for name, c := range map[string]struct {
		file, record string
		want         []string
	}{
		"a record at its bound":             {"b-1-0.conda", recordOf(max), all},
		"a record past its bound":           {"b-1-0.conda", recordOf(max + 1), both},
		"a list":                            {"b-1-0.conda", `[1]`, both},
		"a name twice":                      {"b-1-0.conda", `{"name":"b","name":"c"}`, both},
		"a byte that is no UTF-8":           {"b-1-0.conda", "{\"name\":\"\xff\"}", both},
		"a file name longer than its bound": {strings.Repeat("b", 1<<10), rec("b", "1"), both},
	} {
		got, _, err := readAll(t, between(c.file, c.record), untrusted.Limits{})
		if err != nil || !slices.Equal(filesOf(got), c.want) {
			t.Errorf("%s: read %q, %v; want %q", name, filesOf(got), err, c.want)
		}
	}

	large := recordOf(max + 1)
	for name, c := range map[string]struct {
		doc      string
		l        untrusted.Limits
		tooLarge bool
	}{
		"the document's bound is met inside the record":      {between("b-1-0.conda", large), untrusted.Limits{StreamBytes: max}, true},
		"the document's depth is passed in a record":         {between("b-1-0.conda", `{"x":[[[1]]]}`), untrusted.Limits{JSONDepth: 3}, true},
		"the document ends inside the record":                {between("b-1-0.conda", large)[:max], untrusted.Limits{}, false},
		"a record that is no JSON":                           {between("b-1-0.conda", `{"x":tru}`), untrusted.Limits{}, false},
		"a record past its bound with two values in a row":   {between("b-1-0.conda", large[:len(large)-1]+` "x"}`), untrusted.Limits{}, false},
		"a record past its bound with a bracket for another": {between("b-1-0.conda", large[:len(large)-1]+`,"x":[}}`), untrusted.Limits{}, false},
		"no record reads":                                    {`{"packages":{"a-1-0.tar.bz2":[]},"packages.conda":{"b-1-0.conda":[]}}`, untrusted.Limits{}, false},
	} {
		_, _, err := readAll(t, c.doc, c.l)
		if c.tooLarge && !untrusted.IsTooLarge(err) || !c.tooLarge && !untrusted.IsRefused(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestR_CONDA_018_AMergeLeavesOutWhatDoesNotRead: a record of the first member that does not read is left out of the merge and counted once,
// and its file name still names its package, so the next member's files of that name stay out, as those of a record of another package do
// (Q-CONDA-77). Unit tier, two documents of a few hundred bytes, microseconds.
func TestR_CONDA_018_AMergeLeavesOutWhatDoesNotRead(t *testing.T) {
	first := &opener{doc: []byte(between("b-1-0.conda", `[]`))}
	next := &opener{doc: classic(t, "noarch", entry{"b-2-0.conda", rec("b", "2")}, entry{"d-1-0.conda", rec("d", "1")})}
	var out bytes.Buffer
	w := repodata.NewWriter(&out, "noarch")
	stats, err := repodata.Merge(context.Background(), w, []repodata.Member{{Open: first.open}, {Open: next.open}}, nil, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, _, err := readAll(t, out.String(), untrusted.Limits{})
	if want := []string{"a-1-0.conda", "c-1-0.conda", "d-1-0.conda"}; err != nil || !slices.Equal(filesOf(got), want) {
		t.Errorf("merged %q, %v; want %q", filesOf(got), err, want)
	}
	if len(stats) != 2 || stats[0].Written != 2 || stats[0].Unreadable != 1 || stats[1].Written != 1 || stats[1].Unreadable != 0 {
		t.Errorf("the counts %+v", stats)
	}

	none := &opener{doc: []byte(`{"packages.conda":{"b-1-0.conda":[]}}`)}
	if _, err := repodata.Merge(context.Background(), repodata.NewWriter(io.Discard, "noarch"), []repodata.Member{{Open: none.open}}, nil, untrusted.Limits{}); !untrusted.IsRefused(err) {
		t.Errorf("a member none of whose records reads: %v, want a refusal", err)
	}
}
