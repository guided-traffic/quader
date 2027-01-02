package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// guardStub answers every question late after took, and records until when each round may ask.
type guardStub struct {
	took time.Duration
	ends []time.Time
}

func (g *guardStub) ShadowAnswers(_ context.Context, _ Caller, cands []ShadowCandidate, end time.Time) (map[ShadowKey]ShadowAnswer, error) {
	time.Sleep(g.took)
	g.ends = append(g.ends, end)
	out := map[ShadowKey]ShadowAnswer{}
	for _, c := range cands {
		for _, r := range c.Remotes {
			out[c.Key(r)] = ShadowLate
		}
	}
	return out, nil
}

// TestR_REPO_048_OneBoundForTheAskingOfAConfigurationChange: the rounds of one change share one bound, 10 s from its first question and
// at most half of what the request has left (Q-REPO-45760). On a test clock: no real wait, no data.
func TestR_REPO_048_OneBoundForTheAskingOfAConfigurationChange(t *testing.T) {
	for _, c := range []struct {
		name string
		left time.Duration // what the request has left at the first question; 0 is a request nothing cuts
		want time.Duration
	}{{"no bound of the request", 0, 10 * time.Second}, {"a request with 25 s left", 25 * time.Second, 10 * time.Second}, {"a request with 8 s left", 8 * time.Second, 4 * time.Second}} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g, start := &guardStub{took: 3 * time.Second}, time.Now()
				s := &Service{requestCut: func(context.Context) (time.Time, bool) { return start.Add(c.left), c.left > 0 }}
				s.BindShadowGuard(g)
				runs := 0
				err := s.WithShadowing(t.Context(), Caller{}, func(caller Caller) error {
					if runs++; caller.shadowLast {
						return nil
					}
					return &shadowAsk{parts: []shadowPart{{cands: []ShadowCandidate{{Name: "acme-app"}}}}}
				})
				if err != nil || runs != maxShadowRounds {
					t.Fatalf("%v after %d runs", err, runs)
				}
				if want := []time.Time{start.Add(c.want), start.Add(c.want)}; !slices.Equal(g.ends, want) {
					t.Errorf("the rounds may ask until %v, want %v", g.ends, want)
				}
			})
		})
	}
}

// TestR_REPO_048_AChangeThatComparesTheRoutingRunsAgainUnderTheLock: a run that compares the routing without the lock of virtual membership
// is followed by one that takes it first; that is no round of the asking and asks nobody, the rounds after it keep the lock, and a write
// that never takes it ends (Q-REPO-166360). No database, no data.
func TestR_REPO_048_AChangeThatComparesTheRoutingRunsAgainUnderTheLock(t *testing.T) {
	g := &guardStub{}
	s := &Service{}
	s.BindShadowGuard(g)
	t.Run("the change that asks has all its rounds under the lock", func(t *testing.T) {
		var serial []bool
		err := s.WithShadowing(t.Context(), Caller{}, func(c Caller) error {
			serial = append(serial, c.serial)
			switch {
			case !c.serial:
				return fmt.Errorf("the transaction: %w", shadowSerial{})
			case c.shadowLast:
				return nil
			}
			return &shadowAsk{parts: []shadowPart{{cands: []ShadowCandidate{{Name: "acme-app"}}}}}
		})
		want := append([]bool{false}, slices.Repeat([]bool{true}, maxShadowRounds)...)
		if err != nil || !slices.Equal(serial, want) || len(g.ends) != maxShadowRounds-1 {
			t.Errorf("%v, runs under the lock %v, want %v; the remote members were asked %d times", err, serial, want, len(g.ends))
		}
	})
	t.Run("a write that does not take the lock ends", func(t *testing.T) {
		g.ends = nil
		runs := 0
		err := s.WithShadowing(t.Context(), Caller{}, func(Caller) error { runs++; return shadowSerial{} })
		if !errors.Is(err, shadowSerial{}) || runs != 2 || len(g.ends) != 0 {
			t.Errorf("%v after %d runs, %d questions: want the error after the second run", err, runs, len(g.ends))
		}
		if _, ok := errs.As(err); ok {
			t.Error("the error is an answer, which an Idempotency-Key would store")
		}
	})
}

// TestR_REPO_048_TheRefusalCountsTheNamesNoRemoteAnsweredInTime: a late name is an unchecked one, uncheckedLate counts them, and the
// answer says that a remote member did not answer in time only where one did not (Q-REPO-45760). Microseconds, no data.
func TestR_REPO_048_TheRefusalCountsTheNamesNoRemoteAnsweredInTime(t *testing.T) {
	v, a, b := qname.Repo{Project: "it", Key: "all"}, Repository{ID: "1", rid: 1}, Repository{ID: "2", rid: 2}
	refusal := func(answers map[string][2]ShadowAnswer) *errs.Error {
		var cands []ShadowCandidate
		got := map[ShadowKey]ShadowAnswer{}
		for n, as := range answers {
			cd := ShadowCandidate{Virtual: Repository{Name: v}, Name: n, Remotes: []Repository{a, b}}
			cands = append(cands, cd)
			got[cd.Key(a)], got[cd.Key(b)] = as[0], as[1]
		}
		shadowed, unchecked, why := shadowLists(shadowFindings(cands, got))
		e, _ := errs.As(shadowingUnconfirmed(shadowScope{}, nil, shadowed, unchecked, why, "token"))
		return e
	}
	const sentence = "did not answer in time"
	e := refusal(map[string][2]ShadowAnswer{
		"late": {ShadowLate, ShadowNotServed}, "both": {ShadowUnchecked, ShadowLate}, "unasked": {ShadowUnchecked, ShadowNotServed},
		"served": {ShadowServed, ShadowLate}, "clear": {ShadowNotServed, ShadowNotServed},
	})
	if got, _ := e.Extensions["unchecked"].([]string); !slices.Equal(got, []string{"both", "late", "unasked"}) || e.Extensions["uncheckedLate"] != 2 {
		t.Errorf("unchecked %v, late %v; want both, late and unasked, 2 of them late", got, e.Extensions["uncheckedLate"])
	}
	if got, _ := e.Extensions["shadowed"].([]string); !slices.Equal(got, []string{"served"}) || !strings.Contains(e.Detail, sentence) {
		t.Errorf("shadowed %v, detail %q", got, e.Detail)
	}
	mixed := refusal(map[string][2]ShadowAnswer{"late": {ShadowLate, ShadowNotServed}, "unread": {ShadowNotServed, ShadowUnread}})
	if mixed.Extensions["uncheckedLate"] != 1 || !strings.Contains(mixed.Detail, sentence) || !strings.Contains(mixed.Detail, "did not get to all of the names") {
		t.Errorf("late %v, detail %q; want one of the two late and both reasons", mixed.Extensions["uncheckedLate"], mixed.Detail)
	}
	if e = refusal(map[string][2]ShadowAnswer{"unasked": {ShadowUnchecked, ShadowNotServed}}); e.Extensions["uncheckedLate"] != 0 || strings.Contains(e.Detail, sentence) {
		t.Errorf("late %v, detail %q; want none and no word of it", e.Extensions["uncheckedLate"], e.Detail)
	}
}

// TestR_REPO_048_TheRefusalSaysWhyANameIsUnchecked: each reason has a sentence of its own, given only where a name has it: a remote member
// that did not answer in time, with another try; one that failed, which another try does not help, and one that gave no usable answer in
// time, each counted (Q-REPO-153600); a name Quader did not get to in time, which counts as no late one and is offered no other
// try; settings to store first, which uncheckedUnsaved counts, 0 included (Q-REPO-45760, Q-REPO-8370). Another address of a remote member
// says it once, in the sentence of the change (Q-REPO-8380). Microseconds, no data.
func TestR_REPO_048_TheRefusalSaysWhyANameIsUnchecked(t *testing.T) {
	v, r := qname.Repo{Project: "it", Key: "all"}, Repository{ID: "1", rid: 1}
	sentences := map[ShadowAnswer]string{
		ShadowLate: "did not answer in time for some of the names that are not checked; the change sent again in a moment",
		ShadowFailed: "A remote member refused the request, or its answer could not be used, for some of the names that are not checked; " +
			"sending the change again does not help, the connection test of the remote members says why.",
		ShadowUnsettled: "A remote member gave no usable answer in time for some of the names that are not checked.",
		ShadowUnread:    "Quader did not get to all of the names in the time a change has for them",
		ShadowUnsaved:   "Store those settings first, a new remote repository by creating it alone, then send the rest of the change again",
	}
	counted := map[ShadowAnswer]string{
		ShadowLate: "uncheckedLate", ShadowFailed: "uncheckedFailed", ShadowUnsettled: "uncheckedUnsettled", ShadowUnsaved: "uncheckedUnsaved",
	}
	for _, answer := range []ShadowAnswer{ShadowUnchecked, ShadowLate, ShadowUnread, ShadowUnsaved, ShadowFailed, ShadowUnsettled} {
		cd := ShadowCandidate{Virtual: Repository{Name: v}, Name: "acme-app", Remotes: []Repository{r}}
		shadowed, unchecked, why := shadowLists(shadowFindings([]ShadowCandidate{cd}, map[ShadowKey]ShadowAnswer{cd.Key(r): answer}))
		e, _ := errs.As(shadowingUnconfirmed(shadowScope{}, nil, shadowed, unchecked, why, "token"))
		if answer == ShadowUnsaved {
			address, _ := errs.As(shadowingUnconfirmed(shadowScope{changed: []int64{rowRemote}, cause: causeAddress}, shadowRows(nil), shadowed, unchecked, why, "token"))
			if address.Extensions["uncheckedUnsaved"] != 1 || strings.Contains(address.Detail, sentences[ShadowUnsaved]) ||
				strings.Count(address.Detail, "The change gives it/upstream another upstream address.") != 1 || strings.Count(address.Detail, "stored settings alone") != 1 {
				t.Errorf("another address: %v unsaved, detail %q; want 1 and its own sentence alone", address.Extensions["uncheckedUnsaved"], address.Detail)
			}
		}
		if len(shadowed) != 0 || !slices.Equal(unchecked, []string{"acme-app"}) {
			t.Errorf("answer %d: shadowed %v, unchecked %v; want acme-app unchecked", answer, shadowed, unchecked)
		}
		for of, extension := range counted {
			want := 0
			if of == answer {
				want = 1
			}
			if e.Extensions[extension] != want {
				t.Errorf("answer %d: %s is %v, want %d", answer, extension, e.Extensions[extension], want)
			}
		}
		for of, sentence := range sentences {
			if strings.Contains(e.Detail, sentence) != (of == answer) {
				t.Errorf("answer %d: the detail is %q, want the sentence of answer %d: %v", answer, e.Detail, of, of == answer)
			}
		}
	}
}

// TestR_REPO_048_ARemoteMemberIsAskedAsItIsStored: the upstream of a remote member is asked with the row that is stored, switched on, and
// not at all where the change moves its section remote, its format's settings or a credential, where it stores the member first, or where the
// member is stored disabled and the change does not enable it, which alone leaves its names unchecked without settings to store first
// (Q-REPO-8370). Microseconds, no data.
func TestR_REPO_048_ARemoteMemberIsAskedAsItIsStored(t *testing.T) {
	const url, settings = `{"url":"https://upstream.example.org/","authMode":"none"}`, `{"directories":["v3.25/main/x86_64"]}`
	row := func(version int64, disabled, remote, apk, more string) Repository {
		t.Helper()
		r, err := Build(7, version, qname.Repo{Project: "it", Key: "apk-remote"}, Remote, "apk",
			[]byte(`{"disabled":`+disabled+`,"remote":`+remote+`,"apk":`+apk+more+`}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	off, on := row(3, "true", url, settings, ""), row(3, "false", url, settings, "")
	for what, c := range map[string]struct {
		stored, after Repository
		kept, enables bool
		unasked       ShadowAnswer // 0: asked
	}{
		"switched on alone":                           {off, row(4, "false", url, settings, ""), true, true, 0},
		"switched on with a setting no request reads": {off, row(4, "false", url, settings, `,"description":"Alpine"`), true, true, 0},
		"a remote the change does not touch":          {on, on, true, false, 0},
		"a remote disabled beside the change":         {off, on, true, false, ShadowUnchecked},
		"the same settings written in another order":  {off, row(4, "false", `{"authMode":"none","url":"https://upstream.example.org/"}`, settings, ""), true, true, 0},
		"switched on with another address":            {off, row(4, "false", `{"url":"https://elsewhere.example.org/","authMode":"none"}`, settings, ""), true, true, ShadowUnsaved},
		"switched on with another header": {off, row(4, "false", `{"url":"https://upstream.example.org/","authMode":"none",`+
			`"headers":[{"name":"X-Team","value":"a","sensitive":false}]}`, settings, ""), true, true, ShadowUnsaved},
		"switched on with another proxy": {off, row(4, "false", `{"url":"https://upstream.example.org/","authMode":"none",`+
			`"outboundProxy":{"mode":"named","name":"egress"}}`, settings, ""), true, true, ShadowUnsaved},
		"the change of a description alone":             {on, row(4, "false", url, settings, `,"description":"Alpine"`), true, false, 0},
		"switched on with other settings of its format": {off, row(4, "false", url, `{}`, ""), true, true, ShadowUnsaved},
		"a credential replaced, or a member not stored": {off, row(4, "false", url, settings, ""), false, true, ShadowUnsaved},
	} {
		got := askedAsStored(c.stored, c.after, c.kept, c.enables)
		if (got.Row == nil) != (c.unasked != 0) || got.Unasked != c.unasked {
			t.Errorf("%s: asked %v, else answered %d; want %d", what, got.Row != nil, got.Unasked, c.unasked)
		}
		if row := got.Row; row != nil && (row.Disabled || row.Version != 3 || string(row.Config) != string(c.stored.Config)) {
			t.Errorf("%s: asked as version %d, disabled %v, with %s; want the stored row switched on", what, row.Version, row.Disabled, row.Config)
		}
	}
	if !off.Disabled {
		t.Error("the stored row itself was switched on")
	}
}

// TestR_REPO_048_EachEntryOfABatchSaysHowItsRemoteMemberIsAsked: where one entry of a batch enables a remote member and a later one gives it
// a credential, the candidates of the first are asked with the stored row and those of the second not at all (Q-REPO-8370), and the
// member's fill is allowed once, in its stored version. Microseconds, no data.
func TestR_REPO_048_EachEntryOfABatchSaysHowItsRemoteMemberIsAsked(t *testing.T) {
	const config = `"remote":{"url":"https://upstream.example.org/","authMode":"none"}}`
	row := func(version int64, disabled string) Repository {
		t.Helper()
		r, err := Build(7, version, qname.Repo{Project: "it", Key: "up"}, Remote, "npm", []byte(`{"disabled":`+disabled+`,`+config), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	part := func(version int64, secret bool) shadowPart {
		return shadowPart{
			cands: []ShadowCandidate{{Name: "acme-app", Remotes: []Repository{row(version, "false")}}, {Name: "acme-db", Remotes: []Repository{row(version, "false")}}},
			// The marks of the transaction as each entry's check read them.
			enabled: map[int64]bool{7: true}, secrets: map[int64]bool{7: secret},
		}
	}
	ask := &shadowAsk{parts: []shadowPart{part(4, false), part(5, true), part(4, false)}}
	up := row(3, "true")
	fills := ask.askedAs(&snapshot{byName: map[qname.Repo]Repository{up.Name: up}, keys: map[int64]qname.Repo{7: up.Name}})
	if len(fills) != 1 || fills[7] != 3 {
		t.Errorf("fills %v, want the remote in version 3", fills)
	}
	for i, cd := range ask.cands() {
		as, second := cd.StoredAs(cd.Remotes[0]), cd.Remotes[0].Version == 5
		if second != (as.Row == nil) || second != (as.Unasked == ShadowUnsaved) || as.Row != nil && as.Row.Version != 3 {
			t.Errorf("candidate %d, %s of version %d: %+v", i, cd.Name, cd.Remotes[0].Version, as)
		}
	}
}

// createdTx is a transaction in which the write created the remotes of these IDs.
type createdTx struct {
	meta.Tx
	ids []int64
}

func (tx createdTx) Value(key any) any {
	if k, ok := key.(createdKey); ok && slices.Contains(tx.ids, k.rid) {
		return true
	}
	return nil
}

// TestR_REPO_048_ARemoteTheWriteCreatedIsUnsaved: a remote member the write itself created has its answer from the start, in every run and
// under whatever ID, and the answers of the runs before stay as they are (Q-REPO-8370). Microseconds, no data.
func TestR_REPO_048_ARemoteTheWriteCreatedIsUnsaved(t *testing.T) {
	stored, created := Repository{ID: "2", rid: 2, Version: 3}, Repository{ID: "9", rid: 9, Version: 1}
	cd := ShadowCandidate{Name: "acme-app", Remotes: []Repository{stored, created}}
	before := map[ShadowKey]ShadowAnswer{cd.Key(stored): ShadowNotServed}
	got := withCreated(createdTx{ids: []int64{9}}, []ShadowCandidate{cd}, before)
	if len(got) != 2 || got[cd.Key(stored)] != ShadowNotServed || got[cd.Key(created)] != ShadowUnsaved || len(before) != 1 {
		t.Errorf("answers %v, those before %v", got, before)
	}
	if open := unanswered([]ShadowCandidate{cd}, withCreated(createdTx{ids: []int64{9}}, []ShadowCandidate{cd}, nil)); len(open) != 1 {
		t.Errorf("%d candidates are asked about, want the one with the stored member", len(open))
	}
	if got := withCreated(createdTx{}, []ShadowCandidate{cd}, nil); got != nil {
		t.Errorf("a write that created nothing has the answers %v", got)
	}
}

// TestR_REPO_048_ACredentialValueOfAChangeCountsAsChanged: a remote member for which the write carries a credential value, whatever field
// it is for, is not asked by the shadowing check; the marker that keeps a stored value and a reference alone do not count
// (Q-REPO-8370). Microseconds, no data.
func TestR_REPO_048_ACredentialValueOfAChangeCountsAsChanged(t *testing.T) {
	header := HeaderField("X-Api-Key")
	kept := []pendingSecret{{field: fieldRemotePassword, op: secretKeep}, {field: header, op: secretKeep}, {field: FieldSourcesS3Secret, op: secretKeep}}
	reference := pendingSecret{field: fieldRemotePassword, op: secretReference, ref: SecretRef{File: "example.org/password"}}
	for what, pending := range map[string][]pendingSecret{
		"no credential":                nil,
		"a kept marker":                kept[:1],
		"kept markers alone":           kept,
		"a reference":                  {reference},
		"a reference beside kept ones": {reference, kept[1], kept[2]},
	} {
		if carriesCredentialValue(pending) {
			t.Errorf("%s counts as a credential value", what)
		}
	}
	for i, field := range []string{fieldRemotePassword, header, FieldSourcesS3Secret} {
		value := pendingSecret{field: field, op: secretSeal, value: "sent"}
		beside := slices.Clone(kept)
		beside[i] = value
		if !carriesCredentialValue([]pendingSecret{value}) || !carriesCredentialValue(beside) {
			t.Errorf("a value for %s, alone or beside kept ones, does not count", field)
		}
	}
}

// The repositories of shadowRows: outer lists inner, a virtual repository over a local and a remote member, and a remote member of its own.
const (
	rowLocal, rowRemote, rowOther, rowInner, rowOuter int64 = 1, 2, 3, 10, 11
)

// shadowRows is a snapshot of those repositories with the virtual repositories of off switched off and the pin rules of inner.
func shadowRows(off []int64, pins ...relPin) *snapshot {
	sr := snapshotRows{projects: map[string]string{"": "it"}, rels: map[int64]*virtualRel{
		rowInner: {members: []relRef{{rowLocal, "team-local"}, {rowRemote, "upstream"}}, pins: pins},
		rowOuter: {members: []relRef{{rowInner, "inner"}, {rowOther, "other"}}},
	}}
	add := func(id int64, key string, class Class) {
		cfg := "{}"
		if slices.Contains(off, id) {
			cfg = `{"disabled":true}`
		}
		sr.rows = append(sr.rows, q.Repository{ID: id, Key: key, Format: "npmlike", Class: string(class), Config: []byte(cfg), Lifecycle: string(Active), ConfigVersion: 7})
	}
	add(rowLocal, "team-local", Local)
	add(rowRemote, "upstream", Remote)
	add(rowOther, "other", Remote)
	add(rowInner, "inner", Virtual)
	add(rowOuter, "outer", Virtual)
	snap, _ := buildSnapshot(sr, npmCatalog(), slog.New(slog.DiscardHandler))
	return snap
}

// R-REPO-048, Q-REPO-8390: a virtual repository that was disabled before a change had no routing then, so switching it on asks about the
// names its local members hold as its creation with those members does; one that was on asks nothing where nothing else changed. The
// candidates are those of shadowCandidates itself, over a database that answers the names each local repository holds.
func TestR_REPO_048_AVirtualRepositorySwitchedOnIsAskedAsOneCreated(t *testing.T) {
	on := []int64{}
	pinned := relPin{patterns: []string{"left-pad"}, members: []relRef{{rowLocal, "team-local"}}}
	claimed := []q.ListNamespaceClaimsRow{{RepoID: rowLocal, Format: "npmlike", Pattern: "left-pad", Source: SourceManual, Scope: ScopeMembers}}
	const inner, outer = "inner: upstream", "outer: upstream other"
	for _, c := range []struct {
		name          string
		before, after *snapshot
		claims        []q.ListNamespaceClaimsRow
		want          []string
	}{
		{"created", nil, shadowRows([]int64{rowOuter}), nil, []string{inner}},
		{"switched on", shadowRows([]int64{rowInner, rowOuter}), shadowRows([]int64{rowOuter}), nil, []string{inner}},
		{"on before and after", shadowRows(on), shadowRows(on), nil, nil},
		{"a nested one switched on asks for itself and for the one above it", shadowRows([]int64{rowInner}), shadowRows(on), nil, []string{inner, outer}},
		{"switched on, a claim of the local member covers the name", shadowRows([]int64{rowInner, rowOuter}), shadowRows([]int64{rowOuter}), claimed, []string{inner}},
		{"switched on, a pin rule names the local member alone", shadowRows([]int64{rowInner, rowOuter}, pinned), shadowRows([]int64{rowOuter}, pinned), nil, nil},
	} {
		t.Run("R-REPO-048 "+c.name, func(t *testing.T) {
			if got := leftPadAsked(t, &shadowBase{before: c.before}, c.after, c.claims, rowInner); !slices.Equal(got, c.want) {
				t.Fatalf("asked %q, want %q", got, c.want)
			}
		})
	}
}

// TestR_REPO_048_ANameHeldOnlyAsCopiesIsNoCandidateForARemote: a virtual repository gets a remote member beside a local one that holds
// left-pad as copies of an upstream's versions alone and acme-ui as its own: the change asks the remote about acme-ui. In a format that
// declares no fixed versions, for a priority member in front of a remote that is none, and where the local member claims the name, which
// leaves the remote out, it asks about both; a claim of another member that decided the name stays a finding of its own (Q-REPO-233980). An in-memory snapshot; microseconds, no data.
func TestR_REPO_048_ANameHeldOnlyAsCopiesIsNoCandidateForARemote(t *testing.T) {
	entry := scopedEntry("npmlike")
	entry.VersionsFixed = true
	fixed := catalog.NewRegistry()
	fixed.Register(entry)
	claims := buildClaimIndex([]q.ListNamespaceClaimsRow{{RepoID: rowClaimant, Format: "npmlike", Pattern: "left-pad", Source: SourceManual, Scope: ScopeMembers}}, slog.New(slog.DiscardHandler))
	none := buildClaimIndex(nil, slog.New(slog.DiscardHandler))
	own := buildClaimIndex([]q.ListNamespaceClaimsRow{{RepoID: rowLocal, Format: "npmlike", Pattern: "left-pad", Source: SourceManual, Scope: ScopeMembers}}, slog.New(slog.DiscardHandler))
	both := []string{"acme-ui: upstream", "left-pad: upstream"}
	for _, c := range []struct {
		name   string
		cat    *catalog.Registry
		first  []int64
		claims *claimIndex
		want   []string
	}{
		{"a remote member is added", fixed, nil, none, []string{"acme-ui: upstream"}},
		{"a remote member is added in a format that declares nothing", npmCatalog(), nil, none, both},
		{"a remote member is added beside a priority member", fixed, []int64{rowLocal}, none, both},
		{"a remote member is added that the local member's own claim leaves out", fixed, nil, own, both},
	} {
		t.Run("R-REPO-048 "+c.name, func(t *testing.T) {
			if got := heldAsked(t, c.cat, &shadowBase{}, firstMembers(shadowRows([]int64{rowOuter}), c.first...), c.claims, rowInner); !slices.Equal(got, c.want) {
				t.Errorf("asked %q, want %q", got, c.want)
			}
		})
	}
	t.Run("R-REPO-048 a claim that decided the name ends", func(t *testing.T) {
		snap := claimantRows()
		if got, want := heldAsked(t, fixed, &shadowBase{before: snap, claims: claims}, snap, none, rowInner), []string{"left-pad:  after docs-local"}; !slices.Equal(got, want) {
			t.Errorf("asked %q, want %q", got, want)
		}
	})
}

// TestR_REPO_048_AMemberSwitchedToPriorityAsksForTheNamesItNewlyHides: the switch of priorityMember is a change the check compares, and it
// asks for a name the local member holds only as copies where the copies hide the remote's other versions from then on. acme-ui, published
// in the local member, was decided then. In-memory snapshots; microseconds, no data.
func TestR_REPO_048_AMemberSwitchedToPriorityAsksForTheNamesItNewlyHides(t *testing.T) {
	entry := scopedEntry("npmlike")
	entry.VersionsFixed = true
	fixed := catalog.NewRegistry()
	fixed.Register(entry)
	none := buildClaimIndex(nil, slog.New(slog.DiscardHandler))
	own := buildClaimIndex([]q.ListNamespaceClaimsRow{{RepoID: rowLocal, Format: "npmlike", Pattern: "left-pad", Source: SourceManual, Scope: ScopeMembers}}, slog.New(slog.DiscardHandler))
	members := func(ids ...int64) *snapshot { return firstMembers(shadowRows([]int64{rowOuter}), ids...) }
	newly := []string{"left-pad: upstream"}
	for _, c := range []struct {
		name          string
		changed       int64
		class         Class
		before, after *snapshot
		cat           *catalog.Registry
		claims        *claimIndex
		want          []string
	}{
		{"the local member becomes one", rowLocal, Local, members(), members(rowLocal), fixed, none, newly},
		{"the remote member stops being one beside a local one", rowRemote, Remote, members(rowLocal, rowRemote), members(rowLocal), fixed, none, newly},
		{"the local member becomes one beside a remote one", rowLocal, Local, members(rowRemote), members(rowLocal, rowRemote), fixed, none, nil},
		{"the local member stops being one", rowLocal, Local, members(rowLocal), members(), fixed, none, nil},
		{"the remote member becomes one", rowRemote, Remote, members(rowLocal), members(rowLocal, rowRemote), fixed, none, nil},
		{"the local member becomes one in a format that declares nothing", rowLocal, Local, members(), members(rowLocal), npmCatalog(), none, nil},
		{"the local member becomes one and its claim left the remote out before", rowLocal, Local, members(), members(rowLocal), fixed, own, nil},
	} {
		t.Run("R-REPO-048 "+c.name, func(t *testing.T) {
			if !shadowRelevant(Caller{}, c.class, []string{"priorityMember"}, true) {
				t.Error("the switch is not compared")
			}
			if got := heldAsked(t, c.cat, &shadowBase{before: c.before}, c.after, c.claims, c.changed); !slices.Equal(got, c.want) {
				t.Errorf("asked %q, want %q", got, c.want)
			}
		})
	}
	if shadowRelevant(Caller{}, Local, []string{"priorityMember"}, false) {
		t.Error("the switch of a repository in no virtual repository is compared")
	}
}

// rowClaimant is a second local member, which claimantRows adds.
const rowClaimant int64 = 4

// claimantRows is a snapshot of one virtual repository over two local members and a remote one.
func claimantRows() *snapshot {
	sr := snapshotRows{projects: map[string]string{"": "it"}, rels: map[int64]*virtualRel{
		rowInner: {members: []relRef{{rowLocal, "team-local"}, {rowClaimant, "docs-local"}, {rowRemote, "upstream"}}},
	}}
	for _, r := range []struct {
		id    int64
		key   string
		class Class
	}{{rowLocal, "team-local", Local}, {rowClaimant, "docs-local", Local}, {rowRemote, "upstream", Remote}, {rowInner, "inner", Virtual}} {
		sr.rows = append(sr.rows, q.Repository{ID: r.id, Key: r.key, Format: "npmlike", Class: string(r.class), Config: []byte("{}"), Lifecycle: string(Active), ConfigVersion: 7})
	}
	snap, _ := buildSnapshot(sr, npmCatalog(), slog.New(slog.DiscardHandler))
	return snap
}

// firstMembers is the snapshot in which exactly the repositories of the ids are priority members.
func firstMembers(snap *snapshot, ids ...int64) *snapshot {
	for i := range snap.list {
		if v := snap.list[i].virt; v != nil {
			for j := range v.members {
				v.members[j].PriorityMember = slices.Contains(ids, v.members[j].rid)
			}
		}
	}
	return snap
}

// heldAsked runs shadowCandidates for a change of the repository changed, where each local repository holds acme-ui as its own and
// left-pad as copies alone: each name of team-local asked about, with the remote members and the repositories whose claim decided it.
func heldAsked(t *testing.T, cat *catalog.Registry, base *shadowBase, after *snapshot, idx *claimIndex, changed int64) []string {
	t.Helper()
	held := q.New(heldNames{names: []string{"acme-ui", "left-pad"}, copied: []string{"left-pad"}})
	cands, err := (&Service{cat: cat}).shadowCandidates(t.Context(), held, base, after, idx, shadowScope{changed: []int64{changed}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, cd := range cands {
		if cd.Local.rid != rowLocal {
			continue
		}
		keys := make([]string, len(cd.Remotes))
		for i, r := range cd.Remotes {
			keys[i] = r.Name.Key
		}
		said := cd.Name + ": " + strings.Join(keys, " ")
		for _, c := range cd.ClaimedBy {
			said += " after " + c.Key
		}
		got = append(got, said)
	}
	return got
}

// leftPadAsked runs shadowCandidates for a change of the repository changed, where each local repository holds left-pad: each virtual
// repository it asks for, with the remote members.
func leftPadAsked(t *testing.T, base *shadowBase, after *snapshot, claims []q.ListNamespaceClaimsRow, changed int64) []string {
	t.Helper()
	s := &Service{cat: npmCatalog()}
	idx := buildClaimIndex(claims, slog.New(slog.DiscardHandler))
	cands, err := s.shadowCandidates(t.Context(), q.New(heldNames{names: []string{"left-pad"}}), base, after, idx, shadowScope{changed: []int64{changed}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, cd := range cands {
		keys := make([]string, len(cd.Remotes))
		for i, r := range cd.Remotes {
			keys[i] = r.Name.Key
		}
		got = append(got, cd.Virtual.Name.Key+": "+strings.Join(keys, " "))
	}
	return got
}

// R-REPO-048, Q-REPO-8380: remote.url alone is another address of a remote, and such a change asks about every name a local member serves in
// front of the remote in an active virtual repository, although the remote stood behind it before.
func TestR_REPO_048_AnotherAddressOfARemoteMemberAsksForTheNamesInFrontOfIt(t *testing.T) {
	doc := func(class Class, remote string) *Document {
		return &Document{Class: class, Remote: json.RawMessage(remote)}
	}
	const stored = `{"url":"https://upstream.example.org/npm/","authMode":"none","connectTimeoutMs":4000}`
	for _, c := range []struct {
		name    string
		class   Class
		cur, nd string
		want    bool
	}{
		{"another host", Remote, stored, `{"url":"https://elsewhere.example.org/npm/","authMode":"none"}`, true},
		{"another path on the same origin", Remote, stored, `{"url":"https://upstream.example.org/other/","authMode":"none"}`, true},
		{"http in place of https", Remote, stored, `{"url":"http://upstream.example.org/npm/","authMode":"none"}`, true},
		{
			"the same address with another timeout, a header and a further host", Remote, stored,
			`{"url":"https://upstream.example.org/npm/","authMode":"none","connectTimeoutMs":9000,"headers":[{"name":"X-Team","value":"a","sensitive":false}],"extraHosts":[{"pattern":"cdn.example.org"}]}`, false,
		},
		{"a stored section that does not load", Remote, `{"url":7}`, stored, true},
		{"a local repository", Local, "", "", false},
	} {
		if got := anotherAddress(doc(c.class, c.cur), doc(c.class, c.nd)); got != c.want {
			t.Errorf("%s: another address %v, want %v", c.name, got, c.want)
		}
	}

	claim := func(scope string) []q.ListNamespaceClaimsRow {
		return []q.ListNamespaceClaimsRow{{RepoID: rowLocal, Format: "npmlike", Pattern: "left-pad", Source: SourceManual, Scope: scope}}
	}
	pinned := relPin{patterns: []string{"left-pad"}, members: []relRef{{rowLocal, "team-local"}}}
	on := shadowRows(nil)
	both := []string{"inner: upstream", "outer: upstream"}
	for _, c := range []struct {
		name          string
		before, after *snapshot
		apart         int64
		claims        []q.ListNamespaceClaimsRow
		want          []string
	}{
		{"another address", on, on, rowRemote, nil, both},
		{"the same address", on, on, 0, nil, nil},
		{"the remote is disabled after the change", on, shadowRows([]int64{rowRemote}), rowRemote, nil, nil},
		{"the virtual repositories are disabled", shadowRows([]int64{rowInner, rowOuter}), shadowRows([]int64{rowInner, rowOuter}), rowRemote, nil, nil},
		{"a claim of the local member decides the name, as at the enabling of the remote", on, on, rowRemote, claim(ScopeMembers), both},
		{"a global claim keeps the name to the local member", on, on, rowRemote, claim(ScopeGlobal), nil},
		{"a pin rule names the local member alone", shadowRows(nil, pinned), shadowRows(nil, pinned), rowRemote, nil, nil},
	} {
		t.Run("R-REPO-048 "+c.name, func(t *testing.T) {
			if got := leftPadAsked(t, &shadowBase{before: c.before, apart: c.apart}, c.after, c.claims, rowRemote); !slices.Equal(got, c.want) {
				t.Fatalf("asked %q, want %q", got, c.want)
			}
		})
	}
}

// R-REPO-048, Q-REPO-8380: an answer decides only a candidate whose remote member holds the version it was asked under. One with another
// version is asked again, and in the last run its name is unchecked without a reason of its own. The answers of a service without a guard
// are found by the same key.
func TestR_REPO_048_AnAnswerCountsForTheRemoteAsItWasAsked(t *testing.T) {
	cand := func(version int64) ShadowCandidate {
		return ShadowCandidate{Virtual: Repository{Name: qname.Repo{Project: "it", Key: "all"}}, Name: "acme-app", Remotes: []Repository{{ID: "2", rid: 2, Version: version}}}
	}
	under := func(version int64, a ShadowAnswer) map[ShadowKey]ShadowAnswer {
		cd := cand(version)
		return map[ShadowKey]ShadowAnswer{cd.Key(cd.Remotes[0]): a}
	}
	fallback, err := (&Service{}).askGuard(t.Context(), Caller{}, []ShadowCandidate{cand(8)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		answers map[ShadowKey]ShadowAnswer
		again   bool
		want    []string // the unchecked names of the last run
	}{
		{"the version after the write that enables the remote", under(8, ShadowNotServed), false, []string{}},
		{"the version before that write", under(7, ShadowNotServed), true, []string{"acme-app"}},
		{"a remote another write changed since the answer was late", under(7, ShadowLate), true, []string{"acme-app"}},
		{"a remote another write changed since it was unsaved", under(7, ShadowUnsaved), true, []string{"acme-app"}},
		{"no guard is bound", fallback, false, []string{"acme-app"}},
	} {
		cands := []ShadowCandidate{cand(8)}
		if again := len(unanswered(cands, c.answers)) > 0; again != c.again {
			t.Errorf("%s: asked again %v, want %v", c.name, again, c.again)
		}
		shadowed, unchecked, why := shadowLists(shadowFindings(cands, c.answers))
		if len(shadowed) != 0 || !slices.Equal(unchecked, c.want) || len(why) != 0 {
			t.Errorf("%s: shadowed %v, unchecked %v for %+v; want %v unchecked without a reason", c.name, shadowed, unchecked, why, c.want)
		}
	}
}

// TestR_REPO_048_AnAnswerCountsForTheScopeItWasAskedIn: a name server answers in the scope of the virtual repository's settings, so what was
// answered in one scope decides no name in another (Q-REPO-270), while a change of the virtual repository that leaves the scope keeps the
// answers. The candidates are those of shadowCandidates. Microseconds, no data.
func TestR_REPO_048_AnAnswerCountsForTheScopeItWasAskedIn(t *testing.T) {
	asked := func(version int64, config string) []ShadowCandidate {
		sr := snapshotRows{projects: map[string]string{"": "it"}, rels: map[int64]*virtualRel{
			rowInner: {members: []relRef{{rowLocal, "team-local"}, {rowRemote, "upstream"}}},
		}}
		for _, r := range []q.Repository{
			{ID: rowLocal, Key: "team-local", Class: string(Local), Config: []byte("{}"), ConfigVersion: 7},
			{ID: rowRemote, Key: "upstream", Class: string(Remote), Config: []byte("{}"), ConfigVersion: 7},
			{ID: rowInner, Key: "inner", Class: string(Virtual), Config: []byte(config), ConfigVersion: version},
		} {
			r.Format, r.Lifecycle = "npmlike", string(Active)
			sr.rows = append(sr.rows, r)
		}
		s := &Service{cat: npmCatalog()}
		after, _ := buildSnapshot(sr, s.cat, slog.New(slog.DiscardHandler))
		cands, err := s.shadowCandidates(t.Context(), q.New(heldNames{names: []string{"left-pad"}}), &shadowBase{}, after,
			buildClaimIndex(nil, slog.New(slog.DiscardHandler)), shadowScope{changed: []int64{rowInner}})
		if err != nil || len(cands) != 1 {
			t.Fatalf("%v %v", cands, err)
		}
		return cands
	}
	const stable, wider = `{"npmlike":{"suites":["stable"]}}`, `{"npmlike":{"suites":["stable","testing"]}}`
	first := asked(7, stable)[0]
	answers := map[ShadowKey]ShadowAnswer{first.Key(first.Remotes[0]): ShadowNotServed}
	for _, c := range []struct {
		name    string
		version int64
		config  string
		again   bool
	}{
		{"the same scope", 7, stable, false},
		{"another member list, the same scope", 8, stable, false},
		{"another setting beside the format's", 8, `{"npmlike":{"suites":["stable"]},"description":"x"}`, false},
		{"another setting of the format, a default written out", 8, `{"npmlike":{"suites":["stable"],"components":["main"],"label":"x"}}`, false},
		{"a wider scope", 8, wider, true},
	} {
		if again := len(unanswered(asked(c.version, c.config), answers)) > 0; again != c.again {
			t.Errorf("%s: asked again %v, want %v", c.name, again, c.again)
		}
	}
}

// scopeRows is shadowRows with the settings of inner's format.
func scopeRows(member string, off ...int64) *snapshot {
	sr := snapshotRows{projects: map[string]string{"": "it"}, rels: map[int64]*virtualRel{
		rowInner: {members: []relRef{{rowLocal, "team-local"}, {rowRemote, "upstream"}}},
		rowOuter: {members: []relRef{{rowInner, "inner"}, {rowOther, "other"}}},
	}}
	for _, r := range []q.Repository{
		{ID: rowLocal, Key: "team-local", Class: string(Local)},
		{ID: rowRemote, Key: "upstream", Class: string(Remote)},
		{ID: rowOther, Key: "other", Class: string(Remote)},
		{ID: rowInner, Key: "inner", Class: string(Virtual)},
		{ID: rowOuter, Key: "outer", Class: string(Virtual)},
	} {
		doc := map[string]json.RawMessage{}
		if r.ID == rowInner && member != "" {
			doc["npmlike"] = json.RawMessage(member)
		}
		if slices.Contains(off, r.ID) {
			doc["disabled"] = json.RawMessage("true")
		}
		r.Config, _ = json.Marshal(doc)
		r.Format, r.Lifecycle, r.ConfigVersion = "npmlike", string(Active), 7
		sr.rows = append(sr.rows, r)
	}
	snap, _ := buildSnapshot(sr, npmCatalog(), slog.New(slog.DiscardHandler))
	return snap
}

// TestR_REPO_048_AWiderScopeAsksAboutTheNamesOfTheLocalMembers: a virtual repository that serves more of its remote members asks them about
// the names its local members hold, in the scope after the change and with the one before it, also a remote member that stood behind the
// local one before; the virtual repository above it keeps its own scope and asks nothing. A change that adds no entry to a list asks
// nothing (Q-REPO-205360). The candidates are those of shadowCandidates. Milliseconds, no data.
func TestR_REPO_048_AWiderScopeAsksAboutTheNamesOfTheLocalMembers(t *testing.T) {
	const stable = `{"suites":["stable"]}`
	const scope, former = `{"components":["main"],"suites":["stable","testing"]}`, `{"components":["main"],"suites":["stable"]}`
	for _, c := range []struct {
		name          string
		before, after string
		off           []int64
		want          []string
	}{
		{"one suite more", stable, `{"suites":["testing","stable"]}`, nil, []string{"inner: upstream " + scope + " " + former}},
		{"the first suite", ``, stable, nil, []string{"inner: upstream " + former + ` {"components":["main"],"suites":[]}`}},
		{"a component beside the default", stable, `{"suites":["stable"],"components":["main","contrib"]}`, nil, []string{
			`inner: upstream {"components":["contrib","main"],"suites":["stable"]} ` + former,
		}},
		{"another suite in place of one", stable, `{"suites":["testing"]}`, nil, []string{`inner: upstream {"components":["main"],"suites":["testing"]} ` + former}},
		{"one suite less", `{"suites":["stable","testing"]}`, stable, nil, nil},
		{"another order", `{"suites":["stable","testing"]}`, `{"suites":["testing","stable"]}`, nil, nil},
		{"another label and the default written out", stable, `{"suites":["stable"],"label":"x","components":["main"]}`, nil, nil},
		{"a virtual repository that is switched on has no scope before", stable, `{"suites":["stable","testing"]}`, []int64{rowInner}, []string{
			"inner: upstream " + scope + " ", "outer: upstream other " + `{"components":["main"],"suites":[]}` + " ",
		}},
	} {
		t.Run("R-REPO-048 "+c.name, func(t *testing.T) {
			before, after := scopeRows(c.before, c.off...), scopeRows(c.after)
			s := &Service{cat: npmCatalog()}
			cands, err := s.shadowCandidates(t.Context(), q.New(heldNames{names: []string{"left-pad"}}), &shadowBase{before: before}, after,
				buildClaimIndex(nil, slog.New(slog.DiscardHandler)), shadowScope{changed: []int64{rowInner}})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, cd := range cands {
				line, was := cd.Virtual.Name.Key+":", ""
				for _, r := range cd.Remotes {
					line, was = line+" "+r.Name.Key, cd.Key(r).Former
				}
				got = append(got, line+" "+cd.Scope+" "+was)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("asked\n%q, want\n%q", got, c.want)
			}
			// An update reads the routing only where one of the lists gains an entry.
			doc := func(member string) *Document {
				return &Document{Class: Virtual, Format: "deb", Settings: Settings{Deb: json.RawMessage(member)}}
			}
			if got := (&Service{cat: scopedCatalog("deb")}).widerScope(doc(c.before), doc(c.after)); got != (c.want != nil) {
				t.Errorf("widens %v, want %v", got, c.want != nil)
			}
		})
	}
}

// TestR_REPO_048_TwoEntriesThatWidenAScopeAskForThemselves: where one entry of a batch widens a scope from A to B and the next from B to C,
// neither answer decides the other's names (Q-REPO-205360). Microseconds, no data.
func TestR_REPO_048_TwoEntriesThatWidenAScopeAskForThemselves(t *testing.T) {
	a, b, c := scopeRows(`{"suites":["a"]}`), scopeRows(`{"suites":["a","b"]}`), scopeRows(`{"suites":["a","b","c"]}`)
	asked := func(before, after *snapshot) []ShadowCandidate {
		s := &Service{cat: npmCatalog()}
		cands, err := s.shadowCandidates(t.Context(), q.New(heldNames{names: []string{"left-pad"}}), &shadowBase{before: before}, after,
			buildClaimIndex(nil, slog.New(slog.DiscardHandler)), shadowScope{changed: []int64{rowInner}})
		if err != nil || len(cands) != 1 {
			t.Fatalf("%v %v", cands, err)
		}
		return cands
	}
	first, second, both := asked(a, b), asked(b, c), asked(a, c)
	answers := map[ShadowKey]ShadowAnswer{first[0].Key(first[0].Remotes[0]): ShadowNotServed}
	for name, x := range map[string]struct {
		cands []ShadowCandidate
		again bool
	}{"the first entry": {first, false}, "the second entry": {second, true}, "one change of both": {both, true}} {
		if again := len(unanswered(x.cands, answers)) > 0; again != x.again {
			t.Errorf("%s: asked again %v, want %v", name, again, x.again)
		}
	}
}

// heldNames is a database whose one query answers the names a repository holds, those of copied as copies of an upstream's versions alone.
type (
	heldNames struct {
		q.DBTX
		names, copied []string
	}
	heldNameRows struct {
		pgx.Rows
		left, copied []string
	}
)

func (h heldNames) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &heldNameRows{left: h.names, copied: h.copied}, nil
}

func (r *heldNameRows) Next() bool { return len(r.left) > 0 }
func (r *heldNameRows) Scan(dest ...any) error {
	*dest[0].(*string), *dest[1].(*bool) = r.left[0], !slices.Contains(r.copied, r.left[0])
	r.left = r.left[1:]
	return nil
}
func (*heldNameRows) Err() error { return nil }
func (*heldNameRows) Close()     {}

// R-REPO-048: the basis of a first publish holds a virtual repository that is disabled, so a publish that was checked before the
// virtual repository was switched on is not confirmed after it.
func TestR_REPO_048_TheBasisOfAFirstPublishHoldsADisabledVirtualRepository(t *testing.T) {
	b := shadowBasisOf(shadowRows([]int64{rowInner, rowOuter}), rowLocal)
	if !b.versionIs(rowInner, 7) {
		t.Fatalf("the basis lacks the disabled virtual repository: %+v", b)
	}
	c := committedExposure{local: rowLocal, own: 7, memberships: []q.MembershipsOfMemberRow{
		{VirtualID: rowInner, VirtualVersion: 8, Members: []int64{rowLocal, rowRemote}, HasRemote: true, Remotes: []int64{rowRemote}},
	}}
	if ok, err := c.confirms(context.Background(), b); ok || err != nil {
		t.Fatalf("a publish checked before the switch is confirmed after it: %v %v", ok, err)
	}
}

// TestR_REPO_048_NobodyConfirmsANameTheyAreNotTold: a change that shadows a name the caller is not told is refused with the names it is
// told, without a number of the others and without a confirmation, whatever confirmation it sends and however many names are withheld; a
// caller who is told every name gets the same refusal and the same confirmation as one that is no request (Q-REPO-15350). Microseconds,
// no data.
func TestR_REPO_048_NobodyConfirmsANameTheyAreNotTold(t *testing.T) {
	row := func(id int64, key string) Repository {
		return Repository{ID: strconv.FormatInt(id, 10), rid: id, Name: qname.Repo{Project: "it", Key: key}}
	}
	v, open, closed, up := row(1, "all"), row(2, "open"), row(3, "closed"), row(4, "upstream")
	claimed := func(local Repository, name string) ShadowCandidate {
		return ShadowCandidate{Virtual: v, Local: local, Name: name, ClaimedBy: []qname.Repo{{Project: "it", Key: "claims"}}}
	}
	served := func(local Repository, name string) ShadowCandidate {
		return ShadowCandidate{Virtual: v, Local: local, Name: name, Remotes: []Repository{up}}
	}
	// acme-both is held by both; where the holder that is told has it unchecked, the other's claim does not show.
	one := []ShadowCandidate{claimed(open, "acme-a"), served(open, "acme-both"), claimed(closed, "acme-both")}
	many := append(slices.Clone(one), claimed(closed, "acme-c"), claimed(closed, "acme-d"), served(closed, "acme-e"))
	ask := func(c Caller, cands []ShadowCandidate) (bool, *errs.Error) {
		t.Helper()
		ok, err := c.confirmsShadowing(t.Context(), cands, shadowFindings(cands, nil), shadowScope{cause: causeClaims}, nil)
		e, _ := errs.As(err)
		if !ok && e == nil {
			t.Fatalf("no refusal: %v", err)
		}
		return ok, e
	}
	tells := func(locals ...string) func(context.Context, qname.Repo, string) bool {
		return func(_ context.Context, local qname.Repo, _ string) bool { return slices.Contains(locals, local.Key) }
	}
	// answer is what the caller reads of a refusal.
	type answer struct {
		status       int
		code, detail string
		extensions   map[string]any
	}
	read := func(e *errs.Error) answer { return answer{e.Status(), e.Code, e.Detail, e.Extensions} }
	_, all := ask(Caller{}, many)
	confirmation, _ := all.Extensions["confirmation"].(string)
	if all.Code != errs.CodeShadowingUnconfirmed || confirmation == "" {
		t.Fatalf("%v, confirmation %q", all, confirmation)
	}

	t.Run("a caller who is told every name", func(t *testing.T) {
		if _, e := ask(Caller{Told: tells("open", "closed")}, many); e == nil || !reflect.DeepEqual(read(e), read(all)) {
			t.Errorf("%+v, want the refusal of a caller that is no request: %+v", e, all)
		}
		if ok, e := ask(Caller{Told: tells("open", "closed"), ConfirmShadowing: confirmation}, many); !ok {
			t.Errorf("the confirmation is refused: %v", e)
		}
	})
	t.Run("a caller who is not told one", func(t *testing.T) {
		_, first := ask(Caller{Told: tells("open")}, one)
		if first.Code != errs.CodeShadowingWithheld || first.Status() != 403 || len(first.Extensions) != 2 {
			t.Fatalf("%+v, want 403 with the two lists alone", first)
		}
		shadowed, _ := first.Extensions["shadowed"].([]string)
		unchecked, _ := first.Extensions["unchecked"].([]string)
		if !slices.Equal(shadowed, []string{"acme-a"}) || !slices.Equal(unchecked, []string{"acme-both"}) {
			t.Errorf("shadowed %v unchecked %v, want the names as the repository that is told holds them", shadowed, unchecked)
		}
		for what, sent := range map[string]string{"no confirmation": "", "the confirmation of every name": confirmation, "another": strings.Repeat("0", 64)} {
			if _, e := ask(Caller{Told: tells("open"), ConfirmShadowing: sent}, many); e == nil || !reflect.DeepEqual(read(e), read(first)) {
				t.Errorf("%s: %+v, want the answer of one withheld name: %+v", what, e, first)
			}
		}
	})
	t.Run("a caller who is told none", func(t *testing.T) {
		_, e := ask(Caller{Told: tells()}, many)
		for _, list := range []string{"shadowed", "unchecked"} {
			if names, ok := e.Extensions[list].([]string); !ok || names == nil || len(names) != 0 {
				t.Errorf("%s is %v, want an empty list", list, e.Extensions[list])
			}
		}
	})
	t.Run("in a batch the refusal is the entry's", func(t *testing.T) {
		f := batchFailure{member: "updates", total: 2, verb: "changed"}
		c := f.entry(Caller{Told: tells("open")}, 1)
		if ok, err := c.confirmsShadowing(t.Context(), one, shadowFindings(one, nil), shadowScope{}, nil); ok || err != nil {
			t.Fatalf("%v %v: want the run to go on", ok, err)
		}
		e, _ := errs.As(f.end())
		if e == nil || e.Code != errs.CodeShadowingWithheld || len(e.Fields) != 1 || e.Fields[0].Pointer != "/updates/1" {
			t.Errorf("the end of the batch: %+v", e)
		}
	})
}

// TestR_REPO_048_TheGrantsAreLearntOutsideTheWrite: a run that would withhold a name first hands the repositories that hold such names to
// Caller.Learn, once, after its transaction ended, and the run after it decides; nothing is asked of a remote member for it. Another write
// that brings such a name meanwhile is decided as it stands (Q-REPO-15350). Microseconds, no data.
func TestR_REPO_048_TheGrantsAreLearntOutsideTheWrite(t *testing.T) {
	g := &guardStub{}
	s := &Service{}
	s.BindShadowGuard(g)
	local := Repository{ID: "2", rid: 2, Name: qname.Repo{Project: "it", Key: "new"}}
	claims := qname.Repo{Project: "it", Key: "claims"}
	cands := []ShadowCandidate{{Name: "acme-a", Local: local, ClaimedBy: []qname.Repo{claims}}}
	after := &snapshot{keys: map[int64]qname.Repo{9: claims}}
	for _, learns := range []bool{true, false} {
		for _, batch := range []bool{false, true} {
			t.Run(fmt.Sprintf("the index learns it %v, a batch %v", learns, batch), func(t *testing.T) {
				known, inRun, runs := false, false, 0
				var learnt [][]qname.Repo
				var recorded []audit.Changed
				c := Caller{
					Told: func(context.Context, qname.Repo, string) bool { return known },
					Learn: func(_ context.Context, locals []qname.Repo) {
						if inRun {
							t.Error("the grants are read inside the run of the write")
						}
						learnt, known = append(learnt, locals), learns
					},
					Refused: func(_ context.Context, change audit.RefusedChange) {
						if inRun {
							t.Error("the refusal is recorded inside the run of the write")
						}
						recorded = append(recorded, change.Of...)
					},
				}
				err := s.WithShadowing(t.Context(), c, func(c Caller) error {
					runs++
					inRun = true
					defer func() { inRun = false }()
					var f batchFailure
					if batch {
						f = batchFailure{member: "updates", total: 1, verb: "changed"}
						c = f.entry(c, 0)
					}
					if _, err := c.confirmsShadowing(t.Context(), cands, shadowFindings(cands, nil), shadowScope{changed: []int64{9}}, after); err != nil {
						return err
					}
					return f.end()
				})
				// The refusal for a name that is not told is recorded once, with the repository of the change (Q-AUTHZ-15550).
				want, wantRecorded := errs.CodeShadowingWithheld, []audit.Changed{audit.OfRepository(claims)}
				if learns {
					want, wantRecorded = errs.CodeShadowingUnconfirmed, nil
				}
				if !slices.Equal(recorded, wantRecorded) {
					t.Errorf("recorded %v, want %v", recorded, wantRecorded)
				}
				if e, _ := errs.As(err); e == nil || e.Code != want || runs != 2 {
					t.Errorf("%v after %d runs, want %s after 2", err, runs, want)
				}
				if len(learnt) != 1 || !slices.Equal(learnt[0], []qname.Repo{local.Name}) || len(g.ends) != 0 {
					t.Errorf("learnt %v, %d questions to the remote members", learnt, len(g.ends))
				}
			})
		}
	}
}
