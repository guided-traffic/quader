package v1

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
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
				b, err := json.Marshal(c.rep)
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
			})
		}
	}
}
