package conda

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/observability"
)

// TestR_CONDA_014_ARecordThatDoesNotReadCostsOnlyItself: a stored classic index of three files, the second record no object (Q-CONDA-36220).
// The fill takes it, the gate holds the other two files to their records and has none for the second, and the read says once in the log
// what it left out; the name of the second is still one the remote serves, for the shadowing check and for a virtual repository's choice.
// An index none of whose records reads is not stored, and a stored one answers 502. Unit tier, indexes of about 300 bytes,
// milliseconds.
func TestR_CONDA_014_ARecordThatDoesNotReadCostsOnlyItself(t *testing.T) {
	const good, bad, last = "acme-a-1-0.conda", "acme-bad-1-0.conda", "acme-c-1-0.conda"
	doc := strings.Replace(classicOf(good, bad, last), `"`+bad+`":{"sha256":"`+sumOf(bad)+`","size":12}`, `"`+bad+`":[]`, 1)
	if !strings.Contains(doc, `"`+bad+`":[]`) {
		t.Fatal(doc)
	}
	if err := checkClassic(t.Context(), strings.NewReader(doc), false); err != nil {
		t.Errorf("the fill: %v, want the index stored as it came", err)
	}

	var log bytes.Buffer
	ctx := observability.ContextWithLogger(t.Context(), slog.New(slog.NewTextHandler(&log, nil)))
	f, h := New(), newClassicHost(doc)
	for file, want := range map[string]string{good: sumOf(good), bad: "", last: sumOf(last)} {
		if sum, _, err := h.gate(ctx, f, file); err != nil || sum != want {
			t.Errorf("%s: %q, %v; want %q", file, sum, err, want)
		}
	}
	if s := log.String(); strings.Count(s, "level=WARN") != 1 || !strings.Contains(s, "records=1") || !strings.Contains(s, "path=noarch/repodata.json") ||
		!strings.Contains(s, bad) {
		t.Errorf("the log of three requests: %q, want one line that counts the record", s)
	}

	tw := newTwin()
	tw.storeDocument(7, noarch+"/"+FileRepodata, []byte(doc))
	served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), &portHost{st: tw}, formats.NameQuery{Remote: formats.RepoRef{ID: 7}, Name: "acme-bad"}))
	if err != nil || !known || !served {
		t.Errorf("the shadowing check of the name: served %v, known %v, %v; want served", served, known, err)
	}
	docs, err := tw.RemoteIndexes(t.Context(), 7)
	if err != nil || len(docs) != 1 {
		t.Fatal(docs, err)
	}
	var names []string
	held := vheld{how: heldClassic, classic: storedDocument(tw, docs[0])}
	if err := classicNames(t.Context(), held, noarch, nil, func(n string) error { names = append(names, n); return nil }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme-a", "acme-bad", "acme-c"}; !slices.Equal(names, want) {
		t.Errorf("the names of a choice %q, want %q", names, want)
	}

	none := `{"packages.conda":{"` + bad + `":[]}}`
	for what, err := range map[string]error{
		"the fill": checkClassic(t.Context(), strings.NewReader(none), false),
		"the gate": func() error { _, _, err := newClassicHost(none).gate(t.Context(), New(), good); return err }(),
	} {
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || !strings.Contains(e.Detail, "none of the 1 records") {
			t.Errorf("%s of an index none of whose records reads: %v, want a 502", what, err)
		}
	}
}
