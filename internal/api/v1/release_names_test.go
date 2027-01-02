package v1

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signing"
	signingstore "github.com/guided-traffic/quader/internal/signing/store"
)

// TestR_MAL_021_R_SIG_070_AReleaseNamesWhoAndWhyToInternalCallersOnly: a file's release, an artifact's release (R-SIG-070) and the release
// a refusal carries (R-SIG-073) name who released it and the written reason to an internal caller at the main installation's own door; for
// every other caller both are null, and what was released, for what and when stays. Unit, microseconds.
func TestR_MAL_021_R_SIG_070_AReleaseNamesWhoAndWhyToInternalCallersOnly(t *testing.T) {
	const who, why = "user:olga", "Checked by hand for ticket OPS-4711."
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	repo := qname.Repo{Project: "web", Key: "assets"}
	file := &malware.Release{
		Digest: blob.Digest{1}, Reason: why, State: malware.StateInfected, Signature: "Eicar-Test-Signature", ReleasedByName: who, ReleasedAt: at,
	}
	artifact := signatures.GateRelease{Subject: [32]byte{1}, Reason: why, RefusedReason: "unsigned", ReleasedByName: who, ReleasedAt: at}
	refusal := signatures.Refusal{
		Holder:  signatures.Holder{ProjectKey: repo.Project, RepoKey: repo.Key, Format: "generic", Path: "a.bin"},
		Subject: [32]byte{1}, Reason: "unsigned", FirstAt: at, LastAt: at, Count: 1, Release: &artifact,
	}
	s := New(Options{})
	for _, caller := range namesFor {
		ctx := caller.ctx(t.Context())
		names := internalCaller(ctx)
		for what, c := range map[string]struct {
			rep  any
			kept map[string]any
		}{
			"R-MAL-021 a file's release":      {malwareReleaseRep(file, names), map[string]any{"state": "infected", "signature": "Eicar-Test-Signature"}},
			"R-SIG-070 an artifact's release": {releaseRep(repo, artifact, names), map[string]any{"repository": "web/assets", "refusedReason": "unsigned"}},
			"R-SIG-073 a refusal's release":   {s.refusalRep(ctx, refusal).Release, nil},
		} {
			t.Run(what+" for "+caller.name, func(t *testing.T) {
				want := map[string]any{"releasedBy": nil, "reason": nil, "releasedAt": "2026-12-01T09:00:00Z"}
				if caller.names {
					want["releasedBy"], want["reason"] = who, why
				}
				for member, v := range c.kept {
					want[member] = v
				}
				wantMembers(t, c.rep, want)
			})
		}
	}
}

// TestR_SIG_020_ABlockNamesWhoAndWhyToInternalCallersOnly: a block tells its reason, and in the administrator's list who made it, to an
// internal caller at the main installation's own door; for every other caller both are null, and the block, its kind and its time stay,
// on a signature, on a finding and in the list. Unit, microseconds.
func TestR_SIG_020_ABlockNamesWhoAndWhyToInternalCallersOnly(t *testing.T) {
	const who, why = "user:olga", "Left the build machine, ticket OPS-4711."
	block := &signatures.BlockRecord{
		ID: 7, Kind: "fingerprint", Value: "AB12", Reason: why, CreatedBy: who, CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
	}
	s := New(Options{})
	for _, caller := range namesFor {
		ctx := caller.ctx(t.Context())
		names := internalCaller(ctx)
		for what, c := range map[string]struct {
			rep  any
			kept map[string]any
		}{
			"a signature's block": {sigTrustRep(&signatures.Trust{State: "blocked", Block: block}, names).Block, nil},
			"a finding's block":   {s.signatureFindingRep(ctx, signatures.Finding{Kind: "blocked", Block: block}, []malware.Item{{ProjectKey: "web", RepoKey: "assets"}}).Block, nil},
			"a block of the list": {signatureBlockRep(*block, names), map[string]any{"value": "AB12", "createdBy": nil}},
		} {
			t.Run(what+" for "+caller.name, func(t *testing.T) {
				want := map[string]any{"id": 7.0, "kind": "fingerprint", "reason": nil, "createdAt": "2026-12-01T09:00:00Z"}
				for member, v := range c.kept {
					want[member] = v
				}
				if caller.names {
					want["reason"] = why
					if _, listed := c.kept["createdBy"]; listed {
						want["createdBy"] = who
					}
				}
				wantMembers(t, c.rep, want)
			})
		}
	}
}

// TestR_SIG_021_TheSettingsNamePeopleToInternalCallersOnly: the note and the creator of an installation's anchor, who changed the signature
// settings and who made a signing identity are told to an internal caller at the main installation's own door and are null for every other
// one; a project's own anchor tells its readers both. Unit, microseconds.
func TestR_SIG_021_TheSettingsNamePeopleToInternalCallersOnly(t *testing.T) {
	const who, why = "user:olga", "Asked for in ticket OPS-4711."
	anchor := func(scope string) signatures.AnchorRecord {
		return signatures.AnchorRecord{ID: 3, Scope: scope, Key: "release", Kind: "openpgp", Note: why, CreatedBy: who}
	}
	overview := signingstore.Overview{Identities: []signing.Identity{{ID: 4, State: signing.StateCurrent, Source: signing.SourceUpload, CreatedBy: who}}}
	for _, caller := range namesFor {
		names := internalCaller(caller.ctx(t.Context()))
		told := func(v string) any {
			if caller.names {
				return v
			}
			return nil
		}
		for what, c := range map[string]struct {
			rep  any
			want map[string]any
		}{
			"an installation's anchor": {signatureAnchorRep(anchor("installation"), true, names), map[string]any{"key": "release", "note": told(why), "createdBy": told(who)}},
			"a project's own anchor":   {signatureAnchorRep(anchor("project"), true, names), map[string]any{"key": "release", "note": why, "createdBy": who}},
			"the signature settings":   {signatureSettingsRep(SignatureServices{}, signatures.Settings{Version: 2, UpdatedBy: who}, names), map[string]any{"version": 2.0, "updatedBy": told(who)}},
			"a signing identity":       {signingOverviewRep(SigningServices{}, overview, names).Current, map[string]any{"id": 4.0, "createdBy": told(who)}},
		} {
			t.Run(what+" for "+caller.name, func(t *testing.T) { wantMembers(t, c.rep, c.want) })
		}
	}
}

// wantMembers fails for every member of want that the JSON of rep does not hold with that value; a null member must be present.
func wantMembers(t *testing.T, rep any, want map[string]any) {
	t.Helper()
	b, err := json.Marshal(rep)
	var doc map[string]any
	if err == nil {
		err = json.Unmarshal(b, &doc)
	}
	if err != nil {
		t.Fatal(err)
	}
	for member, v := range want {
		if got, present := doc[member]; !present || got != v {
			t.Errorf("%s = %v (present: %v), want %v", member, got, present, v)
		}
	}
}
