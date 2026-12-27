package deb

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

// until is a parsed release with the Valid-Until, the zero time for none.
func until(at time.Time) *release.Release { return &release.Release{ValidUntil: at} }

// R-DEB-025: a member release past its Valid-Until is not merged; an unexpired one hands its Valid-Until on. A member that accepts releases
// past their Valid-Until is merged and hands none on, whether the date has passed or not (Q-DEB-23061).
func TestR_DEB_025_AdmitReleaseHoldsAMemberReleaseToItsValidUntil(t *testing.T) {
	now := *at("2026-11-09T12:00:00Z")
	m := VirtualMember{Key: "debian", Name: "debian", URL: "https://deb.example/debian/"}
	rel := rows.Release{ReleaseDate: at("2026-11-09T10:00:00Z")}

	_, _, err := admitRelease(m, rel, until(*at("2026-11-09T11:00:00Z")), false, virtualInputs{}, now)
	var me *memberError
	if !errors.As(err, &me) || me.reason != ReasonMemberExpired || me.member != "debian" {
		t.Fatalf("an expired release: %v", err)
	}
	_, carried, err := admitRelease(m, rel, until(*at("2026-11-12T00:00:00Z")), false, virtualInputs{}, now)
	if err != nil || carried == nil || !carried.Equal(*at("2026-11-12T00:00:00Z")) {
		t.Fatalf("an unexpired release: %v %v", carried, err)
	}
	_, carried, err = admitRelease(m, rel, until(time.Time{}), false, virtualInputs{}, now)
	if err != nil || carried != nil {
		t.Fatalf("a release without Valid-Until: %v %v", carried, err)
	}
	for _, day := range []string{"2026-11-09T11:00:00Z", "2026-11-12T00:00:00Z"} {
		if rec, carried, err := admitRelease(m, rel, until(*at(day)), true, virtualInputs{}, now); err != nil || carried != nil || rec.Date == "" {
			t.Fatalf("accepted past its Valid-Until %s: %v %v %+v", day, carried, err, rec)
		}
	}
}

// R-DEB-025, Q-DEB-43: a release older than the Date the last build recorded for the same upstream is a rollback; the record counts for
// the upstream it came from only, and a member without a record (new, or one that left and came back) has no floor.
func TestAdmitReleaseRefusesARollbackOfTheRecordedDate(t *testing.T) {
	now := *at("2026-11-09T12:00:00Z")
	m := VirtualMember{Key: "debian", Name: "debian", URL: "https://deb.example/debian/"}
	older := rows.Release{ReleaseDate: at("2026-11-09T08:00:00Z")}
	prev := virtualInputs{Members: map[string]memberRecord{"debian": {Identity: m.URL, Date: "2026-11-09T09:00:00Z"}}}

	_, _, err := admitRelease(m, older, until(time.Time{}), false, prev, now)
	var me *memberError
	if !errors.As(err, &me) || me.reason != ReasonMemberRollback {
		t.Fatalf("an older Date: %v", err)
	}
	same := rows.Release{ReleaseDate: at("2026-11-09T09:00:00Z")}
	if rec, _, err := admitRelease(m, same, until(time.Time{}), false, prev, now); err != nil || rec.Date != "2026-11-09T09:00:00Z" || rec.Identity != m.URL {
		t.Fatalf("the same Date: %+v %v", rec, err)
	}
	other := m
	other.URL = "https://mirror.example/debian/"
	if _, _, err := admitRelease(other, older, until(time.Time{}), false, prev, now); err != nil {
		t.Fatalf("another upstream shares no floor with the record: %v", err)
	}
	if _, _, err := admitRelease(m, older, until(time.Time{}), false, virtualInputs{}, now); err != nil {
		t.Fatalf("no record, no floor: %v", err)
	}
}

// H-727, R-DEB-014: the index state reads, from the inputs a virtual suite's last build recorded, the Date of each remote member's merged
// release; a local member's record has none, and inputs that are absent or do not read give none.
func TestR_DEB_014_TheIndexStateReadsTheDateOfEachRemoteMembersMergedRelease(t *testing.T) {
	inputs := []byte(`{"fingerprint":"v1","members":{"debian":{"date":"2026-11-19T08:00:00Z","identity":"https://deb.example/debian/"},` +
		`"deb-local":{"generation":4},"broken":{"date":"yesterday"}}}`)
	got := mergedDates(inputs)
	if len(got) != 1 || !got["debian"].Equal(*at("2026-11-19T08:00:00Z")) {
		t.Fatalf("mergedDates = %v", got)
	}
	for _, none := range [][]byte{nil, []byte(`null`), []byte(`{`), []byte(`{"members":{"deb-local":{"generation":1}}}`)} {
		if got := mergedDates(none); got != nil {
			t.Errorf("mergedDates(%s) = %v, want none", none, got)
		}
	}
}

// H-727, R-DEB-014, R-DEB-025: a build records each member under its full name, so a remote of the own project and a repository of the
// project upstream of one key (debian, upstream/debian) keep a record each: the index state reads both release dates, and the next build
// holds each to its own Date, not to the other's.
func TestR_DEB_014_TwoMembersOfOneKeyKeepARecordEach(t *testing.T) {
	now := *at("2026-11-20T12:00:00Z")
	own := VirtualMember{ID: 1, Key: "debian", Name: "debian", Class: "remote", URL: "https://deb.example/debian/"}
	central := VirtualMember{ID: 2, Key: "debian", Name: "upstream/debian", Class: "remote", URL: "https://deb.example/debian/"}
	var curr virtualInputs
	for _, c := range []struct {
		m    VirtualMember
		date string
		sum  byte
	}{{own, "2026-11-19T08:00:00Z", 1}, {central, "2026-11-05T08:00:00Z", 2}} {
		rec, _, err := admitRelease(c.m, rows.Release{ReleaseDate: at(c.date), SHA256: [32]byte{c.sum}}, until(time.Time{}), false, virtualInputs{}, now)
		if err != nil {
			t.Fatal(err)
		}
		curr.put(c.m, rec)
	}
	raw, err := json.Marshal(curr)
	if err != nil {
		t.Fatal(err)
	}
	got := mergedDates(raw)
	if len(got) != 2 || !got["debian"].Equal(*at("2026-11-19T08:00:00Z")) || !got["upstream/debian"].Equal(*at("2026-11-05T08:00:00Z")) {
		t.Fatalf("mergedDates = %v, want debian and upstream/debian with their own dates", got)
	}

	var prev virtualInputs
	if err := json.Unmarshal(raw, &prev); err != nil {
		t.Fatal(err)
	}
	if _, _, err := admitRelease(central, rows.Release{ReleaseDate: at("2026-11-06T08:00:00Z")}, until(time.Time{}), false, prev, now); err != nil {
		t.Errorf("upstream/debian's newer release is held to debian's Date: %v", err)
	}
	var me *memberError
	_, _, err = admitRelease(own, rows.Release{ReleaseDate: at("2026-11-10T08:00:00Z")}, until(time.Time{}), false, prev, now)
	if !errors.As(err, &me) || me.reason != ReasonMemberRollback || me.member != "debian" {
		t.Errorf("debian's older release: %v, want a rollback of debian", err)
	}
	vr := VirtualRepo{Fingerprint: "v1", Members: []VirtualMember{own, central}}
	swapped := virtualInputs{Members: map[string]memberRecord{"debian": prev.Members["upstream/debian"], "upstream/debian": prev.Members["debian"]}}
	if fingerprintOf(vr, "stable", prev.Members, nil, nil) == fingerprintOf(vr, "stable", swapped.Members, nil, nil) {
		t.Error("the fingerprint does not tell which of the two members merged which release")
	}
}

// TestR_DEB_036_ARulesChangeChangesTheSuitesFingerprint: a remote member's delivery rules are an input of the merge, so a new revision of
// them rebuilds the suite, and a member without rules leaves the fingerprint as it was (R-DEB-036, R-CUR-003).
func TestR_DEB_036_ARulesChangeChangesTheSuitesFingerprint(t *testing.T) {
	set := func(rev int64) *rules.Set {
		s, err := rules.Compile(rc.AllExceptBlocked, rev, []rules.Rule{{Kind: rc.KindVersion, Name: "hello", Version: "2.0", Effect: rc.Block}}, nil, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	vr := func(s *rules.Set) VirtualRepo {
		return VirtualRepo{Fingerprint: "v1", Members: []VirtualMember{{Key: "debian", Name: "debian", Class: "remote", Delivery: s}}}
	}
	plain := fingerprintOf(vr(nil), "stable", nil, nil, nil)
	if plain != fingerprintOf(VirtualRepo{Fingerprint: "v1"}, "stable", nil, nil, nil) {
		t.Error("a member without rules changes the fingerprint")
	}
	one, two := fingerprintOf(vr(set(1)), "stable", nil, nil, nil), fingerprintOf(vr(set(2)), "stable", nil, nil, nil)
	if one == plain || one == two {
		t.Errorf("fingerprints without rules, revision 1 and revision 2: %s %s %s, want three different ones", plain, one, two)
	}
}

// TestR_DEB_025_AHeldFileThatLeavesTheCacheChangesTheSuitesFingerprint: the files a remote member holds after its upstream dropped them are
// an input of the merge, so one that leaves the cache rebuilds the suite and drops its paragraph (Q-REPO-494).
func TestR_DEB_025_AHeldFileThatLeavesTheCacheChangesTheSuitesFingerprint(t *testing.T) {
	vr := VirtualRepo{Fingerprint: "v1", Members: []VirtualMember{{Key: "debian", Name: "debian", Class: "remote"}}}
	of := func(held ...rows.HeldFile) string {
		rec := memberRecord{Identity: "https://deb.upstream.test", Release: "r1", Held: held}
		return fingerprintOf(vr, "stable", map[string]memberRecord{"debian": rec}, nil, nil)
	}
	a := rows.HeldFile{Path: "pool/main/h/hello/hello_1.0_amd64.deb", SHA256: "aa"}
	b := rows.HeldFile{Path: "pool/main/h/hello/hello_1.1_amd64.deb", SHA256: "bb"}
	if none, both, one := of(), of(a, b), of(a); none == both || both == one || one == none {
		t.Errorf("fingerprints holding none, both and one file: %s %s %s, want three different ones", none, both, one)
	}
	if got := sortedHeld([]rows.HeldFile{b, a, b}); len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("sortedHeld = %+v, want a then b once each", got)
	}
}
