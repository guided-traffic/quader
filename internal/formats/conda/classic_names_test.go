package conda

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// countingStore counts the documents it opens, by path.
type countingStore struct {
	*twin
	opened map[string]int
}

func (s *countingStore) OpenDocument(ctx context.Context, d rows.StoredDocument) (io.ReadCloser, error) {
	s.opened[d.Path]++
	return s.twin.OpenDocument(ctx, d)
}

// classicIndexOf is a plain classic index with these members under packages.conda, each "<file>":<record>.
func classicIndexOf(members ...string) []byte {
	return []byte(`{"packages":{},"packages.conda":{` + strings.Join(members, ",") + `}}`)
}

// TestR_CONDA_016_AClassicIndexIsReadOnceForEveryName: the names of a remote's stored classic index are read once for all questions, those
// of a record that does not read among them; another document at the same path and the other form are readings of their own (R-CONDA-016,
// Q-CONDA-28080). Milliseconds, documents of under a kilobyte.
func TestR_CONDA_016_AClassicIndexIsReadOnceForEveryName(t *testing.T) {
	const repo, plain, packed = int64(7), noarch + "/" + FileRepodata, noarch + "/" + FileRepodataZst
	st := &countingStore{twin: newTwin(), opened: map[string]int{}}
	h := &portHost{st: st}
	ask := func(what string, want map[string]bool) {
		t.Helper()
		for name, listed := range want {
			served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), h, formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: name}))
			if err != nil || !known || served != listed {
				t.Errorf("%s, %s: served %v, known %v, %v; want served %v and known", what, name, served, known, err, listed)
			}
		}
	}
	st.storeDocument(repo, plain, classicIndexOf(`"acme-tool-1.0-0.conda":{"name":"acme-tool"}`, `"acme-tool-1.1-0.conda":{}`,
		`"acme-odd-2.0-h1_0.conda":7`, `"no package file":{}`))
	ask("the plain index", map[string]bool{"acme-tool": true, "acme-odd": true, "acme-none": false, "no package file": false})
	if n := st.opened[plain]; n != 1 {
		t.Errorf("the plain index was opened %d times for four names, want once", n)
	}

	st.docs[repo] = nil
	st.storeDocument(repo, plain, classicIndexOf(`"acme-new-1.0-0.conda":{}`))
	ask("another document at the path", map[string]bool{"acme-new": true, "acme-tool": false})
	z, err := repodata.Compress(classicIndexOf(`"acme-packed-1.0-0.conda":{}`))
	if err != nil {
		t.Fatal(err)
	}
	st.storeDocument(repo, packed, z)
	ask("the packed index beside it", map[string]bool{"acme-packed": true, "acme-new": false})
	if st.opened[plain] != 2 || st.opened[packed] != 1 {
		t.Errorf("opened %v, want each of the three documents once", st.opened)
	}
}

// TestR_CONDA_016_AClassicIndexThatEndsInTheMiddleAnswersWhatItLists: a document cut short names the packages before its end and is the
// upstream's failure for every other name, at the first question and at the next, which reads nothing again (R-CONDA-016). Milliseconds, a
// document of under a kilobyte.
func TestR_CONDA_016_AClassicIndexThatEndsInTheMiddleAnswersWhatItLists(t *testing.T) {
	const repo, path = int64(7), noarch + "/" + FileRepodata
	st := &countingStore{twin: newTwin(), opened: map[string]int{}}
	whole := classicIndexOf(`"acme-first-1.0-0.conda":{}`, `"acme-last-1.0-0.conda":{}`)
	st.storeDocument(repo, path, whole[:strings.Index(string(whole), "acme-last")])
	h := &portHost{st: st}
	for _, question := range []string{"the first question", "the second"} {
		for _, name := range []string{"acme-first", "acme-last"} {
			served, _, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), h, formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: name}))
			e, _ := errs.As(err)
			if listed := name == "acme-first"; served != listed || (e == nil) != listed || e != nil && e.Kind != errs.UpstreamFailed {
				t.Errorf("%s, %s: served %v, %v; want the first served and the upstream's failure for the last", question, name, served, err)
			}
		}
	}
	if n := st.opened[path]; n != 1 {
		t.Errorf("the document was opened %d times, want once", n)
	}
}

// TestR_CONDA_016_TheNamesOfAClassicIndexWeighTheirBytes: the kept names of a classic index weigh what they hold, each name once, and their
// read charges the memory guard and gives it back; a guard without room ends the read with its refusal, and nothing is kept. An index of
// more names than the bound keeps none, and each name is found by a scan (Q-CONDA-28080). Milliseconds, documents of under a kilobyte.
func TestR_CONDA_016_TheNamesOfAClassicIndexWeighTheirBytes(t *testing.T) {
	const repo = int64(7)
	tw := newTwin()
	tw.storeDocument(repo, noarch+"/"+FileRepodata, classicIndexOf(`"acme-1.0-0.conda":{}`, `"acme-1.1-0.conda":{}`, `"acme-tool-1.0-0.conda":{}`))
	d := tw.docs[repo][0].StoredDocument
	names := map[string]bool{"acme": true, "acme-tool": true, "acme-none": false}
	for _, c := range []struct {
		name string
		max  int
		want int64
	}{
		{"as many names as the bound", 2, readingBytes + 2*listedNameBytes + int64(len("acme"+"acme-tool"))},
		{"more names than the bound", 1, readingBytes},
	} {
		var readings formattest.Readings
		var work formattest.WorkLedger
		for name, listed := range names {
			if got, err := documentNames(work.In(t.Context()), &readings, tw, d, name, c.max); err != nil || got != listed {
				t.Errorf("%s, %s: listed %v, %v; want %v", c.name, name, got, err, listed)
			}
		}
		if n, bytes := readings.Held(readingClassicNames); n != 1 || bytes != c.want {
			t.Errorf("%s: %d readings of %d bytes, want one of %d", c.name, n, bytes, c.want)
		}
		if work.Charged < classicNameCharge || work.Held != 0 {
			t.Errorf("%s: %d bytes charged, %d not given back", c.name, work.Charged, work.Held)
		}
	}

	var readings formattest.Readings
	full := formattest.WorkLedger{Refuse: true}
	_, err := documentNames(full.In(t.Context()), &readings, tw, d, "acme", 2)
	if n, _ := readings.Held(readingClassicNames); errs.KindOf(err) != errs.Unavailable || n != 0 {
		t.Errorf("without room: %v, %d readings kept; want the guard's refusal and none", err, n)
	}
}
