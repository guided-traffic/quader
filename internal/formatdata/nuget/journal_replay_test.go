package nuget

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

func TestR_NUGET_033_TheHandlersAreRegistered(t *testing.T) {
	for _, ev := range []string{audit.EventPackagePublished, audit.EventPackageDeleted, audit.EventPackageMetadataChanged} {
		if h, ok := journal.HandlerFor(ev); !ok || h.Domain != "nuget" {
			t.Errorf("%s: handler = %+v, %v", ev, h, ok)
		}
	}
}

// The entry of a change of a version's listing or deprecation is replayed only when it holds what the change could have written: another
// change, a deprecation NuGet does not know or an incomplete version is skipped before the replay reads the database.
func TestR_NUGET_033_AnEntryOfNoChangeOfAVersionIsSkipped(t *testing.T) {
	entry := func(members string) json.RawMessage {
		return json.RawMessage(`{"repository":7,"id":"acme.widgets","version":"1.2.3","sha512":"` + strings.Repeat("ab", 64) + `"` + members + `}`)
	}
	deprecate := func(d string) json.RawMessage { return entry(`,"change":"deprecate","deprecation":` + d) }
	for name, raw := range map[string]json.RawMessage{
		"no change":           entry(``),
		"another change":      entry(`,"change":"yank"`),
		"no digest":           json.RawMessage(`{"repository":7,"id":"acme.widgets","version":"1.2.3","change":"unlist"}`),
		"not an object":       json.RawMessage(`[1]`),
		"no deprecation":      entry(`,"change":"deprecate"`),
		"no reason":           deprecate(`{"message":"x"}`),
		"an unknown reason":   deprecate(`{"reasons":["Old"]}`),
		"too many reasons":    deprecate(`{"reasons":["Other","Other","Other","Other"]}`),
		"a long message":      deprecate(`{"reasons":["Other"],"message":"` + strings.Repeat("ä", maxMessage+1) + `"}`),
		"no alternate's name": deprecate(`{"reasons":["Other"],"alternatePackage":{"range":"*"}}`),
		"no range":            deprecate(`{"reasons":["Other"],"alternatePackage":{"id":"Acme.New","range":"[2,1]"}}`),
	} {
		res, err := replayMetadata(context.Background(), nil, journal.Env{Now: time.Now()},
			journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000001", At: time.Now(), Event: audit.EventPackageMetadataChanged, Entry: raw})
		if err != nil || res.Outcome != journal.Skipped {
			t.Errorf("%s: result %+v, error %v", name, res, err)
		}
	}
	for _, raw := range []json.RawMessage{
		entry(`,"change":"unlist"`), entry(`,"change":"relist"`), entry(`,"change":"undeprecate"`), deprecate(`{"reasons":["Legacy","CriticalBugs"]}`),
		deprecate(`{"reasons":["Other"],"message":"` + strings.Repeat("ä", maxMessage) + `","alternatePackage":{"id":"Acme.New","range":"[1.0.0,2.0.0)"}}`),
	} {
		if _, _, why := decodeMetadata(raw); why != "" {
			t.Errorf("%.300s: %s", raw, why)
		}
	}
}

// An entry that is not complete names nothing; the replay skips it before it reads the database.
func TestR_NUGET_033_AnIncompleteEntryIsSkipped(t *testing.T) {
	sum := strings.Repeat("ab", 64)
	good := map[string]any{"repository": 7, "id": "acme.widgets", "version": "1.2.3", "sha512": sum}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for kk, vv := range good {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	for name, entry := range map[string]any{
		"no repository": with("repository", 0),
		"no id":         with("id", ""),
		"long id":       with("id", strings.Repeat("a", maxEntryText+1)),
		"no version":    with("version", ""),
		"no sum":        with("sha512", ""),
		"short sum":     with("sha512", sum[:126]),
		"upper sum":     with("sha512", strings.ToUpper(sum)),
		"not hex":       with("sha512", strings.Repeat("zz", 64)),
		"not an object": []int{1},
		"wrong type":    with("repository", "seven"),
	} {
		for _, ev := range []string{audit.EventPackagePublished, audit.EventPackageDeleted} {
			t.Run(name+" "+ev, func(t *testing.T) {
				raw, err := json.Marshal(entry)
				if err != nil {
					t.Fatal(err)
				}
				res, err := replayPackage(context.Background(), nil, journal.Env{Now: time.Now()},
					journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000001", At: time.Now(), Event: ev, Entry: raw})
				if err != nil || res.Outcome != journal.Skipped {
					t.Fatalf("result %+v, error %v", res, err)
				}
			})
		}
	}
}

// numberEntry is an entry about one number as the decision sees it.
type numberEntry struct {
	published bool
	sum       []byte
}

// take is what the database holds of the number after the replay took one entry.
func (n numberState) take(e numberEntry) (numberState, bool) {
	st, warn := numberStep(e.published, n, e.sum)
	switch st {
	case stepReserve:
		n.Kind, n.Sha512 = kindReserved, e.sum
	case stepRemove:
		n.Kind, n.Sha512 = kindRemoved, e.sum
	case stepPromote:
		n.Kind = kindRemoved
	}
	return n, warn
}

// entrySets are all sequences of at most three of the four entries that name the digest a or b.
func entrySets(a, b []byte) [][]numberEntry {
	pool := []numberEntry{{true, a}, {true, b}, {false, a}, {false, b}}
	sets := [][]numberEntry{nil}
	for _, x := range pool {
		sets = append(sets, []numberEntry{x})
		for _, y := range pool {
			sets = append(sets, []numberEntry{x, y})
			for _, z := range pool {
				sets = append(sets, []numberEntry{x, y, z})
			}
		}
	}
	return sets
}

// The end state of a number that the restored database does not hold must not depend on the order of the entries about it,
// because that order comes from times the writer of an entry chooses (R-NUGET-033).
func TestR_NUGET_033_TheEndStateOfANumberDoesNotDependOnTheOrderOfItsEntries(t *testing.T) {
	a, b := []byte{0xaa}, []byte{0xbb}
	same := func(x, y numberState) bool {
		return x.Kind == y.Kind && (x.Kind != kindReserved || bytes.Equal(x.Sha512, y.Sha512))
	}
	starts := map[string]numberState{
		"none": {}, "reserved(A)": {Kind: kindReserved, Sha512: a}, "reserved(B)": {Kind: kindReserved, Sha512: b}, "removed(A)": {Kind: kindRemoved, Sha512: a},
	}
	for name, start := range starts {
		for _, es := range entrySets(a, b) {
			want := numberState{Kind: kindRemoved}
			switch {
			case len(es) == 0:
				want = start
			case start.Kind == kindNone || start.Kind == kindReserved:
				d := es[0].sum
				if start.Kind == kindReserved {
					d = start.Sha512
				}
				all := true
				for _, e := range es {
					all = all && e.published && bytes.Equal(e.sum, d)
				}
				if all {
					want = numberState{Kind: kindReserved, Sha512: d}
				}
			}
			for _, p := range permutations(es) {
				s := start
				for _, e := range p {
					before := s
					var warn bool
					s, warn = s.take(e)
					wantWarn := before.Kind == kindReserved && s.Kind == kindRemoved && !bytes.Equal(before.Sha512, e.sum)
					if warn != wantWarn {
						t.Errorf("%s %v: warning %v, want %v: it belongs to a reservation turned into a removal by an entry of other bytes", name, p, warn, wantWarn)
					}
				}
				if !same(s, want) {
					t.Fatalf("%s %v: end state %+v, want %+v", name, p, s, want)
				}
			}
		}
	}
}

// A number whose version the restored database holds follows the platform's journal alone: no entry about the number changes it, neither
// while the version is live, nor after the platform's entry took it into the trash can, nor once the restore's brought it back, wherever
// the entries about the number stand among the platform's (Q-NUGET-259). So an entry of other bytes, forged or not, takes no number from a
// version the backup holds, and one that frees or refuses it changes nothing.
func TestR_NUGET_033_NoEntryAboutANumberChangesOneWhoseVersionTheDatabaseHolds(t *testing.T) {
	a, b := []byte{0xaa}, []byte{0xbb}
	live, trashed := numberState{Stored: a}, numberState{Kind: kindRemoved, Sha512: a}
	for name, held := range map[string]numberState{"live": live, "in the trash can": trashed} {
		for _, es := range entrySets(a, b) {
			for i, e := range es {
				if n, warn := held.take(e); warn || n.Kind != held.Kind || !bytes.Equal(n.Stored, held.Stored) || !bytes.Equal(n.Sha512, held.Sha512) {
					t.Errorf("%s, entry %d of %v: %+v (warning %v), want it unchanged", name, i, es, n, warn)
				}
			}
		}
	}
}

func permutations[T any](xs []T) [][]T {
	if len(xs) <= 1 {
		return [][]T{append([]T(nil), xs...)}
	}
	var out [][]T
	for i := range xs {
		rest := append(append([]T(nil), xs[:i]...), xs[i+1:]...)
		for _, p := range permutations(rest) {
			out = append(out, append([]T{xs[i]}, p...))
		}
	}
	return out
}
