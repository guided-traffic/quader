package formattest

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// SearchedUpstream is the kit's fake upstream (CatalogueUpstream) at base with the repository's documents, whose search at address answers
// a list of n entries, entry with the number of each in the place of its %d, and after them one that is of another shape: more than the
// format asked for. before and after are the answer around the list.
func SearchedUpstream(t *testing.T, base string, documents map[string][]byte, address, before, entry string, n int, after string) discover.Upstream {
	t.Helper()
	var body strings.Builder
	body.WriteString(before + "[")
	for i := range n {
		body.WriteString(strings.ReplaceAll(entry, "%d", strconv.Itoa(i)) + ",")
	}
	body.WriteString(`[{}]]` + after)
	u, _, err := CatalogueUpstream(CatalogueCase{Base: base, Documents: documents, Answers: map[string]CannedAnswer{address: {Body: []byte(body.String())}}})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// CheckSearchAnswer holds the catalogue search of a format that asks its upstream to the reading of the answer (Q-NUGET-66300): of an
// upstream that answers more hits than were asked for it takes the number asked for, want by name, and refuses nothing; what it reads is
// charged and given back with its answer, and a replica without room ends it with server_busy, whichever charge meets that.
func CheckSearchAnswer(t *testing.T, search func(ctx context.Context) (discover.SearchPage, error), want ...string) discover.SearchPage {
	t.Helper()
	var l WorkLedger
	page, err := search(l.In(t.Context()))
	if err != nil {
		t.Fatalf("a search whose upstream answers more hits than asked for: %v", err)
	}
	names := make([]string, len(page.Hits))
	for i, h := range page.Hits {
		names[i] = h.Name
	}
	if !slices.Equal(names, want) {
		t.Errorf("the search answers %q, want the hits asked for, %q", names, want)
	}
	if l.Charged == 0 || l.Held != 0 {
		t.Errorf("the search charged %d bytes and left %d, want a charge and none left", l.Charged, l.Held)
	}
	for grants := range l.Asked {
		r := WorkLedger{Refuse: true, Grants: grants}
		_, err := search(r.In(t.Context()))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || r.Held != 0 {
			t.Errorf("the search without room after %d charges: %v, %d bytes left, want server_busy and none", grants, err, r.Held)
		}
	}
	return page
}
