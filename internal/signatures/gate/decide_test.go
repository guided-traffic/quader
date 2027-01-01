package gate

import (
	"testing"

	"github.com/guided-traffic/quader/internal/signatures"
)

var (
	blobA = [32]byte{0xa}
	blobB = [32]byte{0xb}
)

// snapshotOf is a snapshot the tests build: anchor 1 shipped, 2 of the configuration, 3 the administrator's, 4 a project's; epoch 10.
func snapshotOf() *Snapshot {
	return &Snapshot{
		Anchors: map[int64]Anchor{
			1: {ID: 1, Scope: ScopeShipped, Key: "sigstore-public", Enabled: true},
			2: {ID: 2, Scope: "configuration", Key: "gitlab-ci-signing", Enabled: true},
			3: {ID: 3, Scope: "installation", Key: "release-key", Enabled: true},
			4: {ID: 4, Scope: ScopeProject, ProjectID: "p1", Key: "team-key", Enabled: true},
		},
		ProjectAnchors: true, Epoch: 10,
	}
}

func valid(subject [32]byte, state string, anchors ...int64) Row {
	return Row{
		Subject: subject, State: signatures.StateValid, HasTrust: true, TrustState: state, TrustAnchors: anchors, TrustEpoch: 10,
		KeyIDs: []string{"ABCDEF0123456789"},
	}
}

// issued marks a row as a signature Quader made itself (stage 2's identity_id).
func issued(r Row) Row {
	r.Issued = true
	return r
}

// expired marks a row as a signature past the end date its signer set (Notation's signed expiry).
func expired(r Row) Row {
	r.Expired = true
	return r
}

// TestR_SIG_062_WhatPassesAndWhatIsRefused: the table of R-SIG-062 as signature sets to a decision and a reason, with any anchor and with
// chosen anchors; one of Quader's own signatures never passes. Unit, milliseconds, rows built by the test.
func TestR_SIG_062_WhatPassesAndWhatIsRefused(t *testing.T) {
	snap := snapshotOf()
	chosenRelease := snap.Chosen([]string{"installation/release-key"}, "")
	for _, tc := range []struct {
		name   string
		rows   []Row
		chosen map[int64]bool
		rel    bool
		want   Judgement
	}{
		{"no signature: missing", nil, nil, false, Judgement{Outcome: Refused, Reason: ReasonMissing}},
		{"one pending: pending", []Row{{Subject: blobA, State: signatures.StatePending}}, nil, false, Judgement{Outcome: Pending}},
		{"one valid without a trust row: pending", []Row{{Subject: blobA, State: signatures.StateValid}}, nil, false, Judgement{Outcome: Pending}},
		{"one internal: passes", []Row{valid(blobA, TrustInternal, 3)}, nil, false, Judgement{Outcome: Pass}},
		{"one public with any anchor: passes", []Row{valid(blobA, TrustPublic, 1)}, nil, false, Judgement{Outcome: Pass}},
		{"one public whose anchor is not chosen", []Row{valid(blobA, TrustPublic, 1)}, chosenRelease, false, Judgement{Outcome: Refused, Reason: ReasonNotChosen}},
		{"one internal whose anchor is chosen", []Row{valid(blobA, TrustInternal, 3)}, chosenRelease, false, Judgement{Outcome: Pass}},
		{
			"one untrusted and one invalid: invalid",
			[]Row{valid(blobA, TrustUntrusted), {Subject: blobA, State: signatures.StateInvalid}},
			nil, false,
			Judgement{Outcome: Refused, Reason: ReasonInvalid},
		},
		{"one blocked beside one internal: passes", []Row{valid(blobA, TrustBlocked), valid(blobA, TrustInternal, 2)}, nil, false, Judgement{Outcome: Pass}},
		{"one blocked: blocked", []Row{valid(blobA, TrustBlocked)}, nil, false, Judgement{Outcome: Refused, Reason: ReasonBlocked}},
		{"one expired whose anchor knows it: untrusted", []Row{expired(valid(blobA, TrustInternal, 3))}, nil, false, Judgement{Outcome: Refused, Reason: ReasonUntrusted}},
		{"one expired of a chosen anchor: untrusted", []Row{expired(valid(blobA, TrustInternal, 3))}, chosenRelease, false, Judgement{Outcome: Refused, Reason: ReasonUntrusted}},
		{"one expired and blocked: blocked", []Row{expired(valid(blobA, TrustBlocked))}, nil, false, Judgement{Outcome: Refused, Reason: ReasonBlocked}},
		{"one expired beside one in date: passes", []Row{expired(valid(blobA, TrustInternal, 3)), valid(blobA, TrustPublic, 1)}, nil, false, Judgement{Outcome: Pass}},
		{"no key: untrusted", []Row{{Subject: blobA, State: signatures.StateNoKey}}, nil, false, Judgement{Outcome: Refused, Reason: ReasonUntrusted}},
		{"unsupported: not checked", []Row{{Subject: blobA, State: signatures.StateUnsupported}}, nil, false, Judgement{Outcome: Refused, Reason: ReasonNotChecked}},
		{"one of Quader's own whose chain ends in an anchor: missing", []Row{issued(valid(blobA, TrustInternal, 3))}, nil, false, Judgement{Outcome: Refused, Reason: ReasonMissing}},
		{"one of Quader's own beside a pending one: pending", []Row{issued(valid(blobA, TrustInternal, 3)), {Subject: blobA, State: signatures.StatePending}}, nil, false, Judgement{Outcome: Pending}},
		{"one of Quader's own beside a publisher's internal one: passes", []Row{issued(valid(blobA, TrustInternal, 3)), valid(blobB, TrustInternal, 3)}, nil, false, Judgement{Outcome: Pass}},
		{"a release passes whatever", nil, nil, true, Judgement{Outcome: Pass, Released: true}},
		{"a covering digest's signature passes", []Row{valid(blobB, TrustInternal, 3)}, nil, false, Judgement{Outcome: Pass}},
	} {
		got := Judge(snap, tc.chosen, [][32]byte{blobA, blobB}, tc.rows, nil, tc.rel)
		if got != tc.want {
			t.Errorf("%s: Judge = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// TestR_SIG_062_FetchStateOfARemote: a fetch due or running is pending, a failed one reads not_checked, a done one decides on the rows.
// Unit, milliseconds.
func TestR_SIG_062_FetchStateOfARemote(t *testing.T) {
	snap := snapshotOf()
	for _, tc := range []struct {
		name string
		f    Fetch
		want Judgement
	}{
		{"queued", Fetch{Subject: blobA, Queued: true}, Judgement{Outcome: Pending}},
		{"failed", Fetch{Subject: blobA, Failed: true}, Judgement{Outcome: Refused, Reason: ReasonNotChecked}},
		{"fetched, nothing found", Fetch{Subject: blobA, Fetched: true}, Judgement{Outcome: Refused, Reason: ReasonMissing}},
		{"fetched and queued again by a refresh", Fetch{Subject: blobA, Fetched: true, Queued: true}, Judgement{Outcome: Refused, Reason: ReasonMissing}},
	} {
		if got := Judge(snap, nil, [][32]byte{blobA}, nil, []Fetch{tc.f}, false); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// TestR_SIG_066_TheGateSubtractsANarrowing: a row whose only anchor was removed reads untrusted; with the removed anchor and another it
// reads by the other; a block created after the row makes it blocked, one created before changes nothing; an anchor whose material was
// replaced after the row counts for nothing; an anchor added after the row is not in it; a project anchor while the switch is off counts
// for nothing. Unit, milliseconds, a snapshot built by the test.
func TestR_SIG_066_TheGateSubtractsANarrowing(t *testing.T) {
	removed := snapshotOf()
	delete(removed.Anchors, 3)
	if s, _ := removed.Subtract(valid(blobA, TrustInternal, 3)); s != TrustUntrusted {
		t.Errorf("the only anchor removed: %s", s)
	}
	if s, a := removed.Subtract(valid(blobA, TrustInternal, 1, 3)); s != TrustPublic || len(a) != 1 || a[0] != 1 {
		t.Errorf("the removed anchor and a shipped one: %s %v", s, a)
	}
	blockedLater := snapshotOf()
	blockedLater.Blocks = []Block{{ID: 1, Kind: signatures.BlockFingerprint, Value: "abcdef0123456789", Epoch: 11}}
	if s, _ := blockedLater.Subtract(valid(blobA, TrustInternal, 3)); s != TrustBlocked {
		t.Errorf("a block after the row: %s", s)
	}
	blockedBefore := snapshotOf()
	blockedBefore.Blocks = []Block{{ID: 1, Kind: signatures.BlockFingerprint, Value: "abcdef0123456789", Epoch: 9}}
	if s, _ := blockedBefore.Subtract(valid(blobA, TrustInternal, 3)); s != TrustInternal {
		t.Errorf("a block before the row (the row holds it): %s", s)
	}
	identity := snapshotOf()
	identity.Blocks = []Block{{ID: 2, Kind: signatures.BlockIdentity, Value: `https://gitlab\.example/.*`, Issuer: "https://gitlab.example", Epoch: 11}}
	r := valid(blobA, TrustInternal, 2)
	r.OIDCIssuer, r.Identity = "https://gitlab.example", "https://gitlab.example/web/app//.gitlab-ci.yml@refs/heads/main"
	if s, _ := identity.Subtract(r); s != TrustBlocked {
		t.Errorf("an identity block after the row: %s", s)
	}
	narrowed := snapshotOf()
	a3 := narrowed.Anchors[3]
	a3.NarrowedEpoch = 11
	narrowed.Anchors[3] = a3
	if s, _ := narrowed.Subtract(valid(blobA, TrustInternal, 3)); s != TrustUntrusted {
		t.Errorf("an anchor whose material was replaced after the row: %s", s)
	}
	added := snapshotOf()
	added.Anchors[5] = Anchor{ID: 5, Scope: "installation", Key: "new", Enabled: true}
	if s, a := added.Subtract(valid(blobA, TrustUntrusted)); s != TrustUntrusted || len(a) != 0 {
		t.Errorf("an anchor added after the row widened it: %s %v", s, a)
	}
	switchedOff := snapshotOf()
	switchedOff.ProjectAnchors = false
	if s, _ := switchedOff.Subtract(valid(blobA, TrustInternal, 4)); s != TrustUntrusted {
		t.Errorf("a project anchor while the switch is off: %s", s)
	}
	disabled := snapshotOf()
	a2 := disabled.Anchors[2]
	a2.Enabled = false
	disabled.Anchors[2] = a2
	if got := Judge(disabled, nil, [][32]byte{blobA}, []Row{valid(blobA, TrustInternal, 2)}, nil, false); got != (Judgement{Outcome: Refused, Reason: ReasonUntrusted}) {
		t.Errorf("an anchor switched off: %+v", got)
	}
}

// TestR_SIG_061_ChosenAnchorsResolveInTheScope: references resolve to the anchors in force of the repository's scope; a removed one
// resolves to nothing, a project anchor only for its own project. Unit, milliseconds.
func TestR_SIG_061_ChosenAnchorsResolveInTheScope(t *testing.T) {
	snap := snapshotOf()
	got := snap.Chosen([]string{"installation/release-key", "project/team-key", "installation/removed"}, "p1")
	if len(got) != 2 || !got[3] || !got[4] {
		t.Errorf("in p1: %v", got)
	}
	if got := snap.Chosen([]string{"project/team-key"}, "p2"); len(got) != 0 {
		t.Errorf("another project's anchor resolved: %v", got)
	}
}

// TestR_SIG_066_ARowOlderThanAChangeOfMaterialWaits: an anchor in force whose material changed after the row (a refresh of the public
// root that took a log away, an administrator's edit) neither passes nor refuses the row: a decision only it could pass waits for the
// trust job's row (Pending, the 503 after the wait of R-SIG-067), and the recomputed row decides; another anchor of the row that counts
// passes at once, an anchor switched off refuses at once, and an anchor the setting does not accept changes nothing (Q-SIG-432). Unit,
// milliseconds, a snapshot built by the test.
func TestR_SIG_066_ARowOlderThanAChangeOfMaterialWaits(t *testing.T) {
	narrowedAt := func(epoch int64, ids ...int64) *Snapshot {
		s := snapshotOf()
		for _, id := range ids {
			a := s.Anchors[id]
			a.NarrowedEpoch = epoch
			s.Anchors[id] = a
		}
		return s
	}
	recomputed := valid(blobA, TrustPublic, 1)
	recomputed.TrustEpoch = 11
	off := narrowedAt(11, 1)
	a1 := off.Anchors[1]
	a1.Enabled = false
	off.Anchors[1] = a1
	for _, c := range []struct {
		name   string
		snap   *Snapshot
		chosen map[int64]bool
		row    Row
		want   Judgement
	}{
		{"the public root narrowed after the row", narrowedAt(11, 1), nil, valid(blobA, TrustPublic, 1), Judgement{Outcome: Pending}},
		{"the same under a setting that chose it", narrowedAt(11, 1), map[int64]bool{1: true}, valid(blobA, TrustPublic, 1), Judgement{Outcome: Pending}},
		{"another anchor of the row still counts", narrowedAt(11, 1), nil, valid(blobA, TrustInternal, 1, 3), Judgement{Outcome: Pass}},
		{"a setting that accepts only another anchor", narrowedAt(11, 1), map[int64]bool{3: true}, valid(blobA, TrustPublic, 1), Judgement{Outcome: Refused, Reason: ReasonUntrusted}},
		{"the narrowed anchor switched off", off, nil, valid(blobA, TrustPublic, 1), Judgement{Outcome: Refused, Reason: ReasonUntrusted}},
		{"narrowed before the row", narrowedAt(9, 1), nil, valid(blobA, TrustPublic, 1), Judgement{Outcome: Pass}},
		{"the row the trust job wrote after the change", narrowedAt(11, 1), nil, recomputed, Judgement{Outcome: Pass}},
	} {
		if got := Judge(c.snap, c.chosen, [][32]byte{blobA}, []Row{c.row}, nil, false); got.Outcome != c.want.Outcome || got.Reason != c.want.Reason {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestR_SIG_066_ARowWaitsWhileNoAuthorityOfItsTimeStands: a row judged at a time a timestamp proved passes while one of the authorities that
// proved it is in force and was not narrowed after the row; where none is, it waits for the trust job's row (Pending), and another signature
// that passes serves the artifact. What does not pass is not held: an untrusted, a not chosen and a blocked row refuse as before. Unit,
// milliseconds, snapshots built by the test.
func TestR_SIG_066_ARowWaitsWhileNoAuthorityOfItsTimeStands(t *testing.T) {
	// 7 and 8 are the installation's timestamping anchors, 9 a project's.
	with := func(change func(*Snapshot)) *Snapshot {
		s := snapshotOf()
		for _, a := range []Anchor{
			{ID: 7, Scope: "installation", Key: "timestamps", Enabled: true},
			{ID: 8, Scope: "installation", Key: "more-timestamps", Enabled: true},
			{ID: 9, Scope: ScopeProject, ProjectID: "p1", Key: "team-timestamps", Enabled: true},
		} {
			s.Anchors[a.ID] = a
		}
		change(s)
		return s
	}
	set := func(id int64, enabled bool, narrowed int64) func(*Snapshot) {
		return func(s *Snapshot) {
			a := s.Anchors[id]
			a.Enabled, a.NarrowedEpoch = enabled, narrowed
			s.Anchors[id] = a
		}
	}
	timed := func(r Row, ids ...int64) Row {
		r.TrustTimeAnchors = ids
		return r
	}
	row := valid(blobA, TrustInternal, 3)
	unchanged, gone := func(*Snapshot) {}, func(s *Snapshot) { delete(s.Anchors, 7) }
	pass, wait := Judgement{Outcome: Pass}, Judgement{Outcome: Pending}
	refused := func(r Reason) Judgement { return Judgement{Outcome: Refused, Reason: r} }
	for _, c := range []struct {
		name   string
		snap   *Snapshot
		chosen map[int64]bool
		rows   []Row
		want   Judgement
	}{
		{"the authority stands", with(unchanged), nil, []Row{timed(row, 7)}, pass},
		{"removed", with(gone), nil, []Row{timed(row, 7)}, wait},
		{"removed, under a setting that chose the signer's anchor", with(gone), map[int64]bool{3: true}, []Row{timed(row, 7)}, wait},
		{"switched off", with(set(7, false, 11)), nil, []Row{timed(row, 7)}, wait},
		{"its material changed after the row", with(set(7, true, 11)), nil, []Row{timed(row, 7)}, wait},
		{"its material changed before the row", with(set(7, true, 10)), nil, []Row{timed(row, 7)}, pass},
		{"a project's, with project anchors switched off", with(func(s *Snapshot) { s.ProjectAnchors = false }), nil, []Row{timed(row, 9)}, wait},
		{"another authority proved the same time", with(gone), nil, []Row{timed(row, 7, 8)}, pass},
		{"no authority of the row's time is left", with(func(s *Snapshot) { gone(s); set(8, false, 11)(s) }), nil, []Row{timed(row, 7, 8)}, wait},
		{"a row that rests on no timestamp", with(gone), nil, []Row{row}, pass},
		{"a further signature passes", with(gone), nil, []Row{timed(row, 7), row}, pass},
		{"a row no anchor knows", with(gone), nil, []Row{timed(valid(blobA, TrustUntrusted), 7)}, refused(ReasonUntrusted)},
		{"a row the setting does not accept", with(gone), map[int64]bool{2: true}, []Row{timed(row, 7)}, refused(ReasonNotChosen)},
		{"a blocked row", with(gone), nil, []Row{timed(valid(blobA, TrustBlocked), 7)}, refused(ReasonBlocked)},
		{"no snapshot", nil, nil, []Row{timed(row, 7)}, pass},
	} {
		if got := Judge(c.snap, c.chosen, [][32]byte{blobA}, c.rows, nil, false); got.Outcome != c.want.Outcome || got.Reason != c.want.Reason {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestR_SIG_062_AProjectsTimeCountsForTheProjectsAnchors: with chosen anchors a project's row whose time only the project's timestamping
// authority proves counts for the project's chosen anchors alone; the installation's row of the signature decides for the others wherever
// the project's row does not pass, and the decision waits while that row is missing. A time an authority of the installation proves counts
// for every chosen anchor, and under any anchor the project's row decides. Unit, milliseconds, rows and snapshots built by the test.
func TestR_SIG_062_AProjectsTimeCountsForTheProjectsAnchors(t *testing.T) {
	// 3 is the installation's anchor of the signer, 4 a project's; 7 the installation's timestamping anchor, 9 the project's.
	with := func(changes ...func(*Snapshot)) *Snapshot {
		s := snapshotOf()
		s.Anchors[7] = Anchor{ID: 7, Scope: "installation", Key: "timestamps", Enabled: true}
		s.Anchors[9] = Anchor{ID: 9, Scope: ScopeProject, ProjectID: "p1", Key: "team-timestamps", Enabled: true}
		for _, change := range changes {
			change(s)
		}
		return s
	}
	off := func(id int64) func(*Snapshot) {
		return func(s *Snapshot) {
			a := s.Anchors[id]
			a.Enabled, a.NarrowedEpoch = false, 11
			s.Anchors[id] = a
		}
	}
	changed := func(id int64) func(*Snapshot) {
		return func(s *Snapshot) {
			a := s.Anchors[id]
			a.NarrowedEpoch = 11
			s.Anchors[id] = a
		}
	}
	projectsOff := func(s *Snapshot) { s.ProjectAnchors = false }
	blocked := func(s *Snapshot) {
		s.Blocks = []Block{{ID: 1, Kind: signatures.BlockFingerprint, Value: "abcdef0123456789", Epoch: 11}}
	}
	// row is a project's row: the anchors that know the signer, the authorities of its time and the installation's row beside it.
	row := func(beside Trust, state string, anchors []int64, authorities ...int64) Row {
		r := valid(blobA, state, anchors...)
		r.TrustTimeAnchors, r.Installation = authorities, &beside
		return r
	}
	trust := func(state string, anchors ...int64) Trust {
		return Trust{Exists: true, State: state, Anchors: anchors, Epoch: 10}
	}
	timed := func(t Trust, authorities ...int64) Trust {
		t.TimeAnchors = authorities
		return t
	}
	passes, refuses, missing := trust(TrustInternal, 3), trust(TrustUntrusted), Trust{}
	by3, by34 := []int64{3}, []int64{3, 4}
	the3, the4, both := map[int64]bool{3: true}, map[int64]bool{4: true}, map[int64]bool{3: true, 4: true}
	pass, wait := Judgement{Outcome: Pass}, Judgement{Outcome: Pending}
	refused := func(r Reason) Judgement { return Judgement{Outcome: Refused, Reason: r} }
	for _, c := range []struct {
		name   string
		snap   *Snapshot
		chosen map[int64]bool
		row    Row
		want   Judgement
	}{
		{"the installation's row passes", with(), the3, row(passes, TrustInternal, by3, 9), pass},
		{"the installation's row knows no signer", with(), the3, row(refuses, TrustInternal, by3, 9), refused(ReasonNotChosen)},
		{"the installation's row is missing", with(), the3, row(missing, TrustInternal, by3, 9), wait},
		{"missing, and the project's anchor is chosen too", with(), both, row(missing, TrustInternal, by34, 9), pass},
		{"the project's anchor is chosen and knows the signer", with(), the4, row(refuses, TrustInternal, by34, 9), pass},
		{"the project's anchor is chosen and does not know the signer", with(), both, row(refuses, TrustInternal, by3, 9), refused(ReasonNotChosen)},
		{"only the installation's anchor knows the signer, the project's is chosen", with(), the4, row(passes, TrustInternal, by3, 9), refused(ReasonNotChosen)},
		{"the chosen project's anchor changed after the row", with(changed(4)), the4, row(refuses, TrustInternal, by34, 9), wait},
		{"the project's authority changed after the row, its anchor chosen", with(changed(9)), the4, row(refuses, TrustInternal, by34, 9), wait},
		{"the project's authority changed after the row, the installation's row passes", with(changed(9)), the3, row(passes, TrustInternal, by3, 9), pass},
		{"an authority of the installation proves the time", with(), the3, row(timed(passes, 7), TrustInternal, by3, 7), pass},
		{"authorities of both prove the time", with(), the3, row(timed(passes, 7), TrustInternal, by3, 7, 9), pass},
		{"both, the installation's switched off", with(off(7)), the3, row(timed(passes, 7), TrustInternal, by3, 7, 9), wait},
		{"both, the installation's switched off and its row judged again", with(off(7)), the3, row(refuses, TrustInternal, by3, 7, 9), refused(ReasonNotChosen)},
		{"no timestamp", with(), the3, row(missing, TrustInternal, by3), pass},
		{"any anchor", with(), nil, row(refuses, TrustInternal, by3, 9), pass},
		{"no anchor knows the signer in either row", with(), the3, row(refuses, TrustUntrusted, nil, 9), refused(ReasonUntrusted)},
		{"the project's row knows no signer, the installation's row passes", with(), the3, row(passes, TrustUntrusted, nil), pass},
		{"the project's row knows no signer, the installation's row is missing", with(), the3, row(missing, TrustUntrusted, nil), wait},
		{"no signer known and the installation's row missing, only the project's anchor chosen", with(), the4, row(missing, TrustUntrusted, nil), refused(ReasonUntrusted)},
		{"the project's row knows a signer not chosen, the installation's row passes", with(), the3, row(passes, TrustInternal, []int64{4}), pass},
		{"a blocked row of the project", with(), the3, row(passes, TrustBlocked, nil, 9), refused(ReasonBlocked)},
		{"a blocked row of the installation", with(), the3, row(trust(TrustBlocked), TrustInternal, by3, 9), refused(ReasonBlocked)},
		{"a block after both rows", with(blocked), the3, row(passes, TrustInternal, by3, 9), refused(ReasonBlocked)},
		{"past the end date its signer set", with(), the3, expired(row(missing, TrustInternal, by3, 9)), refused(ReasonUntrusted)},
		{"project anchors switched off", with(projectsOff), the3, row(passes, TrustInternal, by3, 9), pass},
		{"switched off, the installation's row knows no signer", with(projectsOff), the3, row(refuses, TrustInternal, by3, 9), refused(ReasonNotChosen)},
		{"no chosen anchor is in force", with(), map[int64]bool{}, row(passes, TrustInternal, by3, 9), refused(ReasonNotChosen)},
	} {
		if got := Judge(c.snap, c.chosen, [][32]byte{blobA}, []Row{c.row}, nil, false); got.Outcome != c.want.Outcome || got.Reason != c.want.Reason {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	// The installation's own row passes by no authority of a project, should it ever name one.
	own := valid(blobA, TrustInternal, 3)
	own.TrustTimeAnchors = []int64{9}
	if got := Judge(with(), the3, [][32]byte{blobA}, []Row{own}, nil, false); got.Outcome != Pending {
		t.Errorf("an installation's row that names a project's authority: %+v, want pending", got)
	}
}
