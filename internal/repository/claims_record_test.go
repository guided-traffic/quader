package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// recorded keeps the events and counts the notifications of a change, in place of the audit log and the change log.
type recorded struct {
	events   []audit.Event
	notified int
}

func (r *recorded) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	r.events = append(r.events, ev)
	return nil
}

func (r *recorded) Record(context.Context, audit.Event) {}

func (r *recorded) Notify(meta.Tx, string, int, any) error { r.notified++; return nil }

// longestList is the length of the longest array of a JSON document, at any depth.
func longestList(t *testing.T, raw []byte) int {
	t.Helper()
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(v any) int
	walk = func(v any) int {
		n := 0
		switch x := v.(type) {
		case map[string]any:
			for _, e := range x {
				n = max(n, walk(e))
			}
		case []any:
			n = len(x)
			for _, e := range x {
				n = max(n, walk(e))
			}
		}
		return n
	}
	return walk(doc)
}

// TestR_REPO_023_AChangeOfEveryClaimIsRecordedWithinTheBoundsOfAnEvent: the full list of the longest patterns replaced by another, with
// every automatic claim removed, is recorded in events that each keep to the bounds, and is told to the other replicas once. Unit tier,
// strings in memory.
func TestR_REPO_023_AChangeOfEveryClaimIsRecordedWithinTheBoundsOfAnEvent(t *testing.T) {
	long := func(kind string, i int) string {
		p := fmt.Sprintf("%s-%04d-", kind, i)
		return p + strings.Repeat("n", MaxClaimPatternLength-len(p))
	}
	ch := claimsRecord{source: SourceManual, version: 7}
	for i := range MaxClaims {
		ch.added = append(ch.added, claimChange{Pattern: long("new", i), Scope: ScopeMembers})
		ch.removed = append(ch.removed, long("old", i))
	}
	ch.journaled = ch.added
	for i := range MaxAutoClaims {
		ch.removed = append(ch.removed, fmt.Sprintf("auto-%05d", i))
	}
	rec := &recorded{}
	if err := recordClaims(t.Context(), nil, rec, rec, Caller{}, Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "npm"}}, ch); err != nil {
		t.Fatal(err)
	}
	if rec.notified != 1 {
		t.Errorf("%d notifications, want one a write", rec.notified)
	}
	named := map[string]int{}
	for i, ev := range rec.events {
		var d claimsEventDetails
		if err := json.Unmarshal(ev.Details, &d); err != nil || d.ClaimsVersion != 7 || d.Part != i+1 || d.Parts != len(rec.events) {
			t.Errorf("event %d of %d: %v, version %d, part %d of %d", i+1, len(rec.events), err, d.ClaimsVersion, d.Part, d.Parts)
		}
		for _, a := range d.Added {
			named[a.Pattern]++
		}
		for _, p := range d.Removed {
			named[p]++
		}
		for name, doc := range map[string][]byte{"details": ev.Details, "journal entry": ev.Journal} {
			if n := longestList(t, doc); n > 1000 || len(doc) > 1<<19 {
				t.Errorf("event %d of %d: the %s has %d bytes and a list of %d, want at most %d and 1000", i+1, len(rec.events), name, len(doc), n, 1<<19)
			}
		}
	}
	if want := 2*MaxClaims + MaxAutoClaims; len(named) != want || slices.Max(slices.Collect(maps.Values(named))) != 1 {
		t.Errorf("the events name %d claims, want each of the %d once", len(named), want)
	}
}

// aChange is a write of ten claims: five added (one a reservation, one narrowed and so in no journal entry), a kept one that becomes a
// reservation, one that stops being one, one whose owners change, and two removed, one of them a reservation.
func aChange() claimsRecord {
	owner := func(name string, n int) ClaimOwner {
		return ClaimOwner{Owner: "group:" + name, Display: name, PrincipalID: fmt.Sprintf("0198a000-0000-7000-8000-%012d", n)}
	}
	web, app, ops := owner("web", 1), owner("app", 2), owner("ops", 3)
	ch := claimsRecord{source: SourceManual, version: 4, removed: []string{"gone-a", "gone-b"}, reservations: reservationDiff{
		reserved: []string{"new-c", "kept-a"}, unreserved: []string{"kept-b"}, gone: []string{"gone-b"},
		ownersAdded:   []ownerChange{{"new-c", []ClaimOwner{web, app}}, {"kept-a", []ClaimOwner{ops}}, {"kept-c", []ClaimOwner{web}}},
		ownersRemoved: []ownerChange{{"kept-c", []ClaimOwner{app, ops}}},
	}}
	for _, p := range []string{"new-a", "new-b", "new-c", "new-d", "narrowed"} {
		ch.added = append(ch.added, claimChange{Pattern: p, Scope: ScopeMembers})
	}
	ch.journaled = ch.added[:4]
	return ch
}

// joinedParts is the lists of the parts one after the other, as one part, without its place.
func joinedParts(parts []claimsPart) claimsPart {
	out := newClaimsPart(Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "npm"}}, claimsRecord{source: SourceManual, version: parts[0].details.ClaimsVersion})
	for _, p := range parts {
		out.details.Added = append(out.details.Added, p.details.Added...)
		out.details.Removed = append(out.details.Removed, p.details.Removed...)
		if v, all := p.details.Reservations, out.details.Reservations; v != nil {
			all.Reserved, all.Unreserved = append(all.Reserved, v.Reserved...), append(all.Unreserved, v.Unreserved...)
			all.OwnersAdded, all.OwnersRemoved = append(all.OwnersAdded, v.OwnersAdded...), append(all.OwnersRemoved, v.OwnersRemoved...)
		}
		out.entry.Added = append(out.entry.Added, p.entry.Added...)
		out.entry.Reserved = append(out.entry.Reserved, p.entry.Reserved...)
		out.entry.OwnersRemoved = append(out.entry.OwnersRemoved, p.entry.OwnersRemoved...)
	}
	out.close(1, 1)
	return out
}

// TestR_REPO_023_AChangeIsCutBetweenItsClaims: the parts of a change hold together what the uncut event holds, each within the bounds
// and each with an entry the replay reads alone; a claim that is added as a reservation stands with its owners in the entry that adds
// it (R-REPO-061). A change that fits is one event that names no part. Unit tier, ten claims under lowered bounds.
func TestR_REPO_023_AChangeIsCutBetweenItsClaims(t *testing.T) {
	r, ch := Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "npm"}}, aChange()
	whole, err := cutClaims(eventBounds, r, ch)
	if err != nil || len(whole) != 1 {
		t.Fatalf("%d events, %v; want one", len(whole), err)
	}
	if raw, _ := json.Marshal(whole[0].details); strings.Contains(string(raw), `"part`) {
		t.Errorf("a change of one event names a part: %s", raw)
	}
	if got := whole[0].details.Reservations.Unreserved; !slices.Equal(got, []string{"gone-b", "kept-b"}) {
		t.Errorf("unreserved %v, want them sorted", got)
	}
	for name, b := range map[string]recordBounds{"by its items": {2, 1 << 20}, "by its bytes": {1000, 500}, "claim by claim": {1, 1}} {
		parts, err := cutClaims(b, r, ch)
		if err != nil || len(parts) < 2 {
			t.Fatalf("%s: %d parts, %v", name, len(parts), err)
		}
		if got := joinedParts(parts); !reflect.DeepEqual(got, whole[0]) {
			t.Errorf("%s: the parts hold %+v, want %+v", name, got, whole[0])
		}
		for i, p := range parts {
			details, entry := mustJSON(t, p.details), mustJSON(t, p.entry)
			if b.bytes > 1 && (len(details) > b.bytes || len(entry) > b.bytes) || longestList(t, details) > max(b.items, 2) || longestList(t, entry) > max(b.items, 2) {
				t.Errorf("%s, part %d passes the bounds: %s %s", name, i+1, details, entry)
			}
			if p.details.Part != i+1 || p.details.Parts != len(parts) || p.details.ClaimsVersion != 4 {
				t.Errorf("%s, part %d: %s", name, i+1, details)
			}
			if _, _, why := readClaims(journal.Object{Entry: entry}); why != "" {
				t.Errorf("%s: the entry of part %d does not read: %s", name, i+1, why)
			}
			adds := slices.ContainsFunc(p.entry.Added, func(c claimChange) bool { return c.Pattern == "new-c" })
			if reserves := slices.ContainsFunc(p.entry.Reserved, func(o journalOwners) bool { return o.Pattern == "new-c" }); adds != reserves {
				t.Errorf("%s: part %d adds new-c: %v, reserves it: %v", name, i+1, adds, reserves)
			}
		}
	}
	if none, err := cutClaims(eventBounds, r, claimsRecord{source: SourceManual}); err != nil || len(none) != 1 || len(mustJSON(t, none[0].details)) == 0 {
		t.Errorf("a change without a claim: %d events, %v; want one", len(none), err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestR_REPO_023_TheLargestClaimFitsAnEvent: one claim, the unit of the cut, passes the bounds of an event in neither document, with the
// longest pattern, the most owners given and taken and the longest identity an owner has, all of characters JSON writes at their longest.
func TestR_REPO_023_TheLargestClaimFitsAnEvent(t *testing.T) {
	for _, c := range []string{`"`, "<"} {
		owners := func(kind string) []ClaimOwner {
			out := make([]ClaimOwner, MaxReservationOwners)
			for i := range out {
				id := strings.Repeat(c, claims.MaxIDBytes-4) + kind + strconv.Itoa(100+i)
				out[i] = ClaimOwner{Owner: "ci:" + strings.Repeat("i", 64) + ":repo:" + id, Display: id, CIIssuerID: "0198a000-0000-7000-8000-00000000000c", CIRepositoryID: id}
			}
			return out
		}
		p := strings.Repeat(c, MaxClaimPatternLength)
		for name, d := range map[string]reservationDiff{
			"a new reservation": {reserved: []string{p}, ownersAdded: []ownerChange{{p, owners("a")}}},
			"every owner of a reservation changed": {
				ownersAdded: []ownerChange{{p, owners("a")}}, ownersRemoved: []ownerChange{{p, owners("b")}},
			},
		} {
			added := []claimChange{{Pattern: p, Scope: ScopeGlobal}}
			rec := &recorded{}
			err := recordClaims(t.Context(), nil, rec, rec, Caller{}, Repository{ID: "7"}, claimsRecord{source: SourceManual, added: added, journaled: added, reservations: d})
			if err != nil || len(rec.events) != 1 {
				t.Fatalf("%s: %d events, %v", name, len(rec.events), err)
			}
			if details, entry := len(rec.events[0].Details), len(rec.events[0].Journal); max(details, entry) > eventBounds.bytes {
				t.Errorf("%s of %s: details of %d bytes and an entry of %d, want at most %d", name, c, details, entry, eventBounds.bytes)
			}
			if _, _, why := readClaims(journal.Object{Entry: rec.events[0].Journal}); why != "" {
				t.Errorf("%s of %s: the replay does not read its entry: %s", name, c, why)
			}
		}
	}
}

// TestR_REPO_023_TheListsOfAWriteAreCountedBeforeTheyAreParsed: a list with too many entries is refused as a whole, whatever its entries
// are, and a pattern stands once in a list.
func TestR_REPO_023_TheListsOfAWriteAreCountedBeforeTheyAreParsed(t *testing.T) {
	bad := func(n int) ClaimInput { // no entry parses
		in := ClaimInput{}
		for range n {
			in.Claims = append(in.Claims, ClaimEntry{Pattern: "a*b"})
		}
		return in
	}
	for name, tc := range map[string]struct {
		in   ClaimInput
		auto map[string]bool
		want []errs.FieldError
	}{
		"more claims than a repository holds": {bad(MaxClaims + 1), nil, []errs.FieldError{errs.AtMost("/claims", MaxClaims, errs.UnitEntries)}},
		"more removals than there are automatic claims": {
			ClaimInput{RemoveAuto: []string{"a", "a*b", "c"}},
			map[string]bool{"a": true, "c": true},
			[]errs.FieldError{errs.AtMost("/removeAuto", 2, errs.UnitEntries)},
		},
		"a removal listed twice": {
			ClaimInput{RemoveAuto: []string{"a", "a"}},
			map[string]bool{"a": true, "b": true},
			[]errs.FieldError{errs.Duplicate("/removeAuto/1", "the pattern is listed twice")},
		},
		"a removal after a refused one keeps its place": {
			ClaimInput{RemoveAuto: []string{"a", "a", "x"}},
			map[string]bool{"a": true, "b": true, "c": true},
			[]errs.FieldError{
				errs.Duplicate("/removeAuto/1", "the pattern is listed twice"),
				errs.InvalidValue("/removeAuto/2", errs.ReasonUnknown, "the repository has no automatic claim with this pattern"),
			},
		},
		"every automatic claim": {ClaimInput{RemoveAuto: []string{"b", "a"}}, map[string]bool{"a": true, "b": true}, nil},
	} {
		v := &validation{}
		validateClaimWrite(v, parseClaimInput(npmCatalog(), "npmlike", tc.in, len(tc.auto), v), tc.auto)
		if !reflect.DeepEqual(v.fields, tc.want) {
			t.Errorf("%s: %+v, want %+v", name, v.fields, tc.want)
		}
	}
}
