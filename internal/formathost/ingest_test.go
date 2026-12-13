package formathost

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages"
)

// lengthItems records the options of the Spool it is asked for.
type lengthItems struct {
	ItemOps
	got items.IngestOptions
}

func (l *lengthItems) Spool(_ context.Context, _ io.Reader, o items.IngestOptions) (*items.Spooled, error) {
	l.got = o
	return nil, errs.E(errs.Internal, errs.CodeInternal, "stop after the options")
}

func TestR_ARCH_014_TheDeclaredLengthOfASpooledBodyIsAnOptionNotTheRequestsLength(t *testing.T) {
	pk, err := packages.NewStore(nopRunner{})
	if err != nil {
		t.Fatal(err)
	}
	li := &lengthItems{}
	h, err := New(Options{Runner: nopRunner{}, Decider: &fakeDecider{}, Items: li, Packages: pk})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		length int64
		want   int64
	}{
		{"a length the format states", 42, 42},
		{"none stated is unknown", 0, -1},
		{"a negative length is unknown", -1, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			rq := testRequest(formats.Upload)
			rq.ContentLength = 7777 // what the request says is not what the spool is told
			defer h.Begin(rq)()
			_, _ = h.Ingest().Spool(context.Background(), rq, strings.NewReader("x"), formats.IngestOptions{Length: c.length})
			if li.got.ContentLength != c.want {
				t.Fatalf("the spool is told %d, want %d", li.got.ContentLength, c.want)
			}
		})
	}
}

func TestR_ARCH_011_ARequestDerivedFromABegunRequestSharesItsState(t *testing.T) {
	h := &Host{}
	other := testRequest(formats.Download)
	rq := testRequest(formats.Download)
	finish := h.Begin(rq)
	defer finish()
	if stateOf(other) == stateOf(rq) {
		t.Fatal("two requests share one state")
	}
	c := *rq
	if stateOf(&c) != stateOf(rq) {
		t.Fatal("a copy of a begun request has another state")
	}
	finish() // twice is harmless: the spools are gone after the first
}

// TestR_AUTHZ_016_AnItemTheRepositoryDoesNotHoldAnswersAsAHiddenOne: the read of an item the repository holds no live row for (a
// format that built the item another way than Stat) is the problem of a hidden item, code and detail, with its cause for the log.
// Unit, one read of an empty item store; microseconds.
func TestR_AUTHZ_016_AnItemTheRepositoryDoesNotHoldAnswersAsAHiddenOne(t *testing.T) {
	h, err := New(Options{Runner: nopRunner{}, Decider: &fakeDecider{}, Items: &linkItems{live: map[string]items.Item{}}, Packages: mustPackages(t)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = itemStore{h: h}.Open(context.Background(), formats.Item{Ref: formats.ItemRef{Repo: formats.RepoRef{ID: 7, Name: qr("key")}, Path: "a/b.bin"}})
	problem := func(err error) string {
		t.Helper()
		p, _ := errs.ProblemOf(err, "", "")
		b, jerr := json.Marshal(p)
		if jerr != nil {
			t.Fatal(jerr)
		}
		return string(b)
	}
	if got, hidden := problem(err), problem(authz.NotFound()); got != hidden {
		t.Errorf("a missing item answers %s, a hidden item %s", got, hidden)
	}
	if e, _ := errs.As(err); e == nil || e.Err == nil {
		t.Errorf("the 404 lost its cause: %v", err)
	}
}
