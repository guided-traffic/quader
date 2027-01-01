package proxy

import (
	"context"
	"testing"
	"time"
)

// invalidAfter is an invalidation (R-REPO-045) that covers every metadata entry validated before it.
type invalidAfter struct{ at time.Time }

func (i invalidAfter) MetadataValid(_ int64, _ string, validatedAt time.Time) bool {
	return !validatedAt.Before(i.at)
}

func (invalidAfter) NegativeValid(int64, string, time.Time) bool { return true }

// R-REPO-027, Q-REPO-625: a screen's read renews a remote's page only when it is stored and not current. PageState says which: a page
// within its period is current; one past it, one an invalidation covers and one whose object is damaged are stored and not current; a
// page the upstream deleted is current until an invalidation is newer than its mark (R-REPO-029, Q-REPO-206360); a negative entry, an
// artifact's entry and no entry are no stored page; a page asked at another address of the repository is stored and not current, also where
// that address deleted it, and current where this one answered that it is deleted (Q-REPO-206370). DocumentStates says of the same entries which an invalidation covers, never one that is
// only old (R-REPO-048). Microseconds, no data.
func TestR_REPO_027_ThePageStateSaysWhetherAScreenRenewsThePage(t *testing.T) {
	validated := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	page := func(change func(*entry)) entry {
		en := entry{Kind: entryMetadata, ValidatedAt: validated, TTL: time.Minute, ContentStatus: "ok"}
		if change != nil {
			change(&en)
		}
		return en
	}
	for _, c := range []struct {
		name            string
		en              entry
		found           bool
		invalidated     bool
		stored, current bool
		voided          bool
	}{
		{name: "stored and within its period", en: page(nil), found: true, stored: true, current: true},
		{name: "past its period", en: page(func(e *entry) { e.TTL = 0 }), found: true, stored: true},
		{name: "invalidated", en: page(nil), found: true, invalidated: true, stored: true, voided: true},
		{name: "past its period and invalidated", en: page(func(e *entry) { e.TTL = 0 }), found: true, invalidated: true, stored: true, voided: true},
		{name: "gone upstream, then invalidated", en: page(func(e *entry) { e.GoneAt = validated }), found: true, invalidated: true, stored: true, voided: true},
		{name: "invalidated, then gone upstream", en: page(func(e *entry) { e.GoneAt = validated.Add(2 * time.Second) }), found: true, invalidated: true, stored: true, current: true},
		{name: "of another address", en: page(func(e *entry) { e.asked(Remote{}, "https://old.example/", "") }), found: true, stored: true},
		{name: "of another address, gone there", en: page(func(e *entry) {
			e.GoneAt = validated
			e.asked(Remote{}, "https://old.example/", "https://old.example/")
		}), found: true, stored: true},
		{name: "of another address, deleted at this one", en: page(func(e *entry) { e.GoneAt = validated; e.asked(Remote{}, "https://old.example/", "") }), found: true, stored: true, current: true},
		{name: "its object damaged", en: page(func(e *entry) { e.ContentStatus = "missing" }), found: true, stored: true},
		{name: "gone upstream, past its period", en: page(func(e *entry) { e.TTL, e.GoneAt = 0, validated }), found: true, stored: true, current: true},
		{name: "a negative entry", en: page(func(e *entry) { e.Kind = "negative" }), found: true},
		{name: "an artifact's entry", en: page(func(e *entry) { e.Kind = "artifact" }), found: true},
		{name: "not stored", found: false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := &Engine{}
			if c.invalidated {
				e.o.Invalid = invalidAfter{at: validated.Add(time.Second)}
			}
			stored, current := e.pageState(Remote{id: 7}, "simple/six", c.en, c.found)
			if stored != c.stored || current != c.current {
				t.Fatalf("stored, current = %v, %v; want %v, %v", stored, current, c.stored, c.current)
			}
			if c.found {
				want := DocumentState{Stored: c.stored, Current: c.current, Voided: c.voided, Age: time.Hour}
				if st := e.documentState(Remote{id: 7}, "simple/six", c.en, time.Hour); st != want {
					t.Errorf("the state of the document %+v, want %+v", st, want)
				}
			}
			if c.stored {
				if d := e.viewedDocument(Request{Remote: Remote{id: 7}, Path: "simple/six", Mode: CacheView}, time.Time{}, c.en); d.Outdated == c.current {
					t.Errorf("answered from storage alone it is outdated %t, want %t", d.Outdated, !c.current)
				}
			}
		})
	}
	// Through the store: a page no entry holds is not stored, and the read asks nobody.
	e := &Engine{o: Options{Runner: nothingStored{}}}
	stored, current, err := e.PageState(context.Background(), Remote{id: 7}, "simple/six", "")
	if err != nil || stored || current {
		t.Fatalf("PageState of a page the store does not hold = %v, %v, %v; want false, false, nil", stored, current, err)
	}
}

// TestR_REPO_029_AnotherAddressesMarkLiftsNoBound (Q-REPO-206370): a document the upstream deleted is served past cache.maxStaleSeconds;
// the mark of another address of the repository says nothing of the one it has now, and the bound holds. Microseconds, no data.
func TestR_REPO_029_AnotherAddressesMarkLiftsNoBound(t *testing.T) {
	var rem Remote
	rem.Settings.URL, rem.Settings.Cache.MaxStaleSeconds = "https://new.example/", 60
	for at, want := range map[string]bool{"https://new.example/": true, "https://old.example/": false} {
		en := entry{Kind: entryMetadata, TTL: -time.Hour, GoneAt: time.Unix(1, 0)}
		en.asked(rem, "https://old.example/", at)
		if got := (&Engine{}).mayServeStale(rem, en); got != want {
			t.Errorf("marked at %s: may serve stale %t, want %t", at, got, want)
		}
	}
}
