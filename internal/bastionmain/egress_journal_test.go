package bastionmain

import (
	"context"
	"encoding/json"
	"net/netip"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_BAS_017_ARemovalOfNetworksIsJournaled: bastion.updated is transactional with an optional journal entry, which a change of the
// networks carries only when it removed some; the replay handler of the domain bastion refuses a malformed entry before it touches
// the database, and the event yields no feed entry. The replay against PostgreSQL is test/integration/bastionreg's. Microseconds.
func TestR_BAS_017_ARemovalOfNetworksIsJournaled(t *testing.T) {
	upd, ok := audit.Lookup(audit.EventBastionUpdated)
	if !ok || upd.Mode != audit.Transactional || upd.Journal != audit.JournalRevocation || upd.Entry != audit.EntryOptional {
		t.Fatalf("%+v", upd)
	}
	p := func(s ...string) []netip.Prefix {
		out := make([]netip.Prefix, len(s))
		for i, v := range s {
			out[i] = netip.MustParsePrefix(v)
		}
		return out
	}
	const id = "0192f1c4-0000-7000-8000-000000000001"
	if e := egressEntry(id, "partners", p("198.51.100.16/28"), p("198.51.100.16/28", "203.0.113.0/28")); e != nil {
		t.Fatalf("an addition is journaled: %s", e)
	}
	var got struct {
		PrincipalID string   `json:"principalId"`
		Name        string   `json:"name"`
		Removed     []string `json:"removed"`
	}
	e := egressEntry(id, "partners", p("198.51.100.16/28", "2001:db8:4::/64", "203.0.113.0/28"), p("203.0.113.0/28"))
	if err := json.Unmarshal(e, &got); err != nil || got.PrincipalID != id || got.Name != "partners" ||
		len(got.Removed) != 2 || got.Removed[0] != "198.51.100.16/28" || got.Removed[1] != "2001:db8:4::/64" {
		t.Fatalf("the entry of a removal: %s", e)
	}

	h, ok := journal.HandlerFor(audit.EventBastionUpdated)
	if !ok || h.Domain != "bastion" {
		t.Fatalf("%+v %v", h, ok)
	}
	for _, bad := range []string{
		`{"name":"partners","removed":["198.51.100.16/28"]}`,
		`{"principalId":"` + id + `","removed":[]}`,
		`{"principalId":"` + id + `","removed":["10.1.2.3/8"]}`,
		`{"principalId":"` + id + `","removed":["not a network"]}`,
	} {
		res, err := h.Apply(context.Background(), nil, journal.Env{}, journal.Object{Event: audit.EventBastionUpdated, Entry: []byte(bad)})
		if err != nil || res.Outcome != journal.Skipped {
			t.Errorf("%s: %+v %v", bad, res, err)
		}
	}
	if reason, listed := NoFeedEntry()[audit.EventBastionUpdated]; !listed || reason == "" {
		t.Fatal("bastion.updated is not classified for the feed")
	}
}
