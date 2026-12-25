package attest

import (
	"slices"
	"testing"
	"time"

	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose presets decide
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signing/statement"
)

// TestR_SIG_051_TheMalwareSnapshotOfTheBlobsAStatementNames: an image's statement names the worst verdict of its blobs (infected before
// pending before failed and unscannable before clean), with the database and the times of the verdict that decided it; a blob without a
// verdict is pending; a release counts only when it passes every blob that is not clean. Unit, microseconds.
func TestR_SIG_051_TheMalwareSnapshotOfTheBlobsAStatementNames(t *testing.T) {
	clean := q.SigningAttestVerdictsRow{State: "clean", DbVersion: "main-62", ScannedAt: "2026-11-21T10:00:00.000000Z"}
	newer := q.SigningAttestVerdictsRow{State: "clean", DbVersion: "main-63", ScannedAt: "2026-11-21T11:00:00.000000Z"}
	infected := q.SigningAttestVerdictsRow{State: "infected", DbVersion: "main-62", ScannedAt: "2026-11-21T09:00:00.000000Z"}
	released := infected
	released.Released = true
	for name, c := range map[string]struct {
		rows        []q.SigningAttestVerdictsRow
		want        int
		state, db   string
		wantRelease bool
	}{
		"clean":                    {[]q.SigningAttestVerdictsRow{clean, newer}, 2, "clean", "main-63", false},
		"one blob without verdict": {[]q.SigningAttestVerdictsRow{clean}, 2, statement.MalwarePending, "", false},
		"infected wins":            {[]q.SigningAttestVerdictsRow{newer, infected}, 2, "infected", "main-62", false},
		"released":                 {[]q.SigningAttestVerdictsRow{released}, 1, "infected", "main-62", true},
		"pending row":              {[]q.SigningAttestVerdictsRow{{State: "pending"}}, 1, statement.MalwarePending, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			got := malwareOf(c.rows, c.want)
			if got.State != c.state || got.Database != c.db || got.Released != c.wantRelease {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

// TestR_SIG_053_ANewAttestationLooksAgainSoonThenLessOftenAndNeverAfterItsBound: the job looks again after a quarter of the item's age,
// between five seconds and five minutes, and at the bound of wait_for_checks at the latest. Unit, microseconds.
func TestR_SIG_053_ANewAttestationLooksAgainSoonThenLessOftenAndNeverAfterItsBound(t *testing.T) {
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	a := &Attester{o: Options{Now: func() time.Time { return now }}}
	if got := a.poll(now.Add(-2*time.Second), now.Add(time.Hour)); !got.Equal(now.Add(minPoll)) {
		t.Errorf("fresh: %v", got)
	}
	if got := a.poll(now.Add(-40*time.Minute), now.Add(20*time.Minute)); !got.Equal(now.Add(maxPoll)) {
		t.Errorf("old: %v", got)
	}
	if got := a.poll(now.Add(-58*time.Minute), now.Add(2*time.Minute)); !got.Equal(now.Add(2 * time.Minute)) {
		t.Errorf("at the bound: %v", got)
	}
}

// TestR_SIG_051_AnUploadStatesTheKindOfAccountAndAFillItsUpstream: the origin of an upload carries the kind of account the record holds:
// the emergency administrator as a user, and none where no kind was recorded or a kind that uploads nothing was. A fill's says when it was
// fetched, and the URL only where the remote's upstream is a preset of its format, since the signed document serves every reader of the
// file: none for a path of its own on a preset's host, nor for a copy in a local repository. Unit, microseconds.
func TestR_SIG_051_AnUploadStatesTheKindOfAccountAndAFillItsUpstream(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	for recorded, want := range map[string]string{
		"user": "user", "service_account": "service_account", "ci": "ci", "anonymous": "anonymous", "break_glass": "user", "": "", "system": "",
	} {
		up := item{SigningAttestItemRow: q.SigningAttestItemRow{Class: "local", PrincipalKind: recorded}, receivedAt: at}
		if o := originOf(up); o != (statement.Origin{Kind: statement.OriginUpload, PrincipalKind: want}) {
			t.Errorf("an upload recorded as %q: %+v, want the kind %q", recorded, o, want)
		}
	}
	const from = "https://ghcr.io/v2/acme-internal/app/blobs/sha256:aa"
	for name, c := range map[string]struct{ class, remote, want string }{
		"a remote of a preset":                  {"remote", "https://ghcr.io/", from},
		"a remote of a path on a preset's host": {"remote", "https://ghcr.io/acme-internal/", ""},
		"a copy in a local repository":          {"local", "", ""},
	} {
		fill := item{SigningAttestItemRow: q.SigningAttestItemRow{Format: "oci", Class: c.class, RemoteUrl: c.remote, UpstreamUrl: from}, receivedAt: at}
		if o := originOf(fill); o.Kind != statement.OriginFill || o.Upstream != c.want || !o.FetchedAt.Equal(at) {
			t.Errorf("%s: %+v, want a fill at %v from %q", name, o, at, c.want)
		}
	}
}

// TestR_SIG_053_ARestoreAndACopyWriteTheWorkACommitWrites: of the files a restore brought back, one an attestation of a listed identity
// stands for is no work and the others are the work of an upload or, from an upstream, of a fill; a copy's files are work whatever
// stands for them, since an overwrite keeps the row of the bytes it replaced; with fills off a fill is no work (Q-SIG-507). Unit,
// microseconds.
func TestR_SIG_053_ARestoreAndACopyWriteTheWorkACommitWrites(t *testing.T) {
	rows := []q.SigningAttestArrivalsRow{{ID: 1}, {ID: 2, Attested: true}, {ID: 3, Fill: true}, {ID: 4, Fill: true, Attested: true}}
	for _, c := range []struct {
		name              string
		restored, fills   bool
		wantUp, wantFills []int64
	}{
		{"a restore", true, true, []int64{1}, []int64{3}},
		{"a restore, fills off", true, false, []int64{1}, nil},
		{"a copy", false, true, []int64{1, 2}, []int64{3, 4}},
		{"a copy, fills off", false, false, []int64{1, 2}, nil},
	} {
		up, fills := arrivals(rows, c.restored, c.fills)
		if !slices.Equal(up, c.wantUp) || !slices.Equal(fills, c.wantFills) {
			t.Errorf("%s: uploads %v, fills %v; want %v, %v", c.name, up, fills, c.wantUp, c.wantFills)
		}
	}
}

// TestR_SIG_053_AnAttestationOfBytesTheItemNoLongerHoldsIsMadeAgain: an item's attestation is kept only while it names the bytes the
// item holds, by the current identity, with the malware state and release of now; an item overwritten in place under the same id, with
// the scanning off (not_scanned before and after), holds other bytes and is attested again (Q-SIG-508). Unit, microseconds.
func TestR_SIG_053_AnAttestationOfBytesTheItemNoLongerHoldsIsMadeAgain(t *testing.T) {
	old, now := [32]byte{1}, [32]byte{2}
	off := statement.Malware{State: statement.MalwareNotScanned}
	cur := q.SigningAttestationRow{SubjectSha256: old[:], IdentityID: 7, MalwareState: statement.MalwareNotScanned}
	if !upToDate(cur, old, 7, off) {
		t.Error("an attestation of the bytes the item holds is made again")
	}
	if upToDate(cur, now, 7, off) {
		t.Error("an attestation of the bytes the item held before its overwrite is kept")
	}
	if upToDate(cur, old, 8, off) {
		t.Error("an attestation of another identity is kept")
	}
	if upToDate(cur, old, 7, statement.Malware{State: "clean"}) || upToDate(cur, old, 7, statement.Malware{State: statement.MalwareNotScanned, Released: true}) {
		t.Error("an attestation of another malware state or release is kept")
	}
}
