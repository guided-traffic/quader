package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/history"
	"github.com/guided-traffic/quader/internal/cleanup"
	"github.com/guided-traffic/quader/internal/downloadlinks"
	"github.com/guided-traffic/quader/internal/limits"
	limitstore "github.com/guided-traffic/quader/internal/limits/store"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/proxy/offline"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signing"
	signingstore "github.com/guided-traffic/quader/internal/signing/store"
	"github.com/guided-traffic/quader/internal/support"
	"github.com/guided-traffic/quader/internal/sysstate"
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

// absent is the value of a member the JSON of an answer must not have.
type absent struct{}

// wantMembers fails for every member of want that the JSON of rep does not hold with that value; a null member must be present, an absent
// one must not.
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
		got, present := doc[member]
		if v == any(absent{}) {
			if present {
				t.Errorf("%s = %v, want no such member", member, got)
			}
			continue
		}
		if !present || !reflect.DeepEqual(got, v) {
			t.Errorf("%s = %v (present: %v), want %v", member, got, present, v)
		}
	}
}

// malwareSettingsFake answers what the settings of the malware scan are read from.
type malwareSettingsFake struct {
	malware.Store
	by string
}

func (f malwareSettingsFake) Settings(context.Context) (malware.Settings, error) {
	return malware.Settings{Version: 2, UpdatedByName: f.by}, nil
}

func (f malwareSettingsFake) Controller(context.Context) (malware.Controller, error) {
	return malware.Controller{}, nil
}

func (f malwareSettingsFake) Database(context.Context) (malware.Database, error) {
	return malware.Database{}, nil
}

// TestR_MAL_019_R_STOR_014_R_STOR_037_R_REPO_031_R_OPS_012_R_OPS_027_R_EP_016_R_BAS_134_R_LIM_033_ASettingNamesWhoKeepsItToInternalCallersOnly:
// who changed a setting of the installation last, and who created it, is told to an internal caller at the main installation's own door and is null for
// every other one, as are the note of a limit and of an acknowledged damaged copy; the setting stays (Q-API-15270). Unit with fakes,
// microseconds.
func TestR_MAL_019_R_STOR_014_R_STOR_037_R_REPO_031_R_OPS_012_R_OPS_027_R_EP_016_R_BAS_134_R_LIM_033_ASettingNamesWhoKeepsItToInternalCallersOnly(t *testing.T) {
	const who = "user:olga"
	s := New(Options{})
	l := LimitsServices{Principals: oneUser{"u-9", "olga"}}
	x := limits.NewIndex(limits.Snapshot{})
	const why = "Asked for in ticket OPS-4711."
	rule := limits.Rule{ID: "r-1", Place: limits.InstancePlace(), Builtin: true, Note: why, CreatedBy: "u-9", UpdatedBy: "u-9", Version: 2}
	shipped := limits.Rule{ID: "r-2", Place: limits.InstancePlace(), Builtin: true, Note: "Signed-in users.", Version: 1}
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	readOnly := sysstate.Maintenance{Mode: sysstate.ModeReadOnly, By: "olga", Since: at}
	damaged := history.Finding{ID: 7, Acknowledged: at, AcknowledgedBy: "u-9", ByName: "olga", Note: why}
	bundle := support.Bundle{ID: "0193f2a0-7c1e-7b55-9a10-3f2c8d4e5a61", Name: "case 7", State: "ready", CreatedBy: "u-9"}
	for _, caller := range namesFor {
		ctx := caller.ctx(t.Context())
		names := internalCaller(ctx)
		told := func(v string) any {
			if caller.names {
				return v
			}
			return nil
		}
		by, acknowledged := any(absent{}), map[string]any{"at": "2026-12-01T09:00:00Z", "by": nil, "note": nil}
		if caller.names {
			by = "olga"
			acknowledged["by"], acknowledged["note"] = map[string]any{"id": "u-9", "name": "olga"}, why
		}
		scan, _, err := s.malwareSettingsRep(ctx, MalwareServices{Store: malwareSettingsFake{by: who}})
		if err != nil {
			t.Fatal(err)
		}
		for what, c := range map[string]struct {
			rep  any
			want map[string]any
		}{
			"the maintenance mode":         {maintenanceBody(readOnly, names), map[string]any{"mode": "read_only", "since": "2026-12-01T09:00:00Z", "by": by}},
			"an acknowledged damaged copy": {storageFindingView(damaged, names), map[string]any{"id": 7.0, "acknowledged": acknowledged}},
			"the malware scan's settings":  {scan, map[string]any{"version": 2.0, "updatedBy": told(who)}},
			"the download links' settings": {
				downloadLinkSettingsRep(nil, downloadlinks.Settings{Version: 2, UpdatedByName: who}, names), map[string]any{"version": 2.0, "updatedBy": told(who)},
			},
			"the offline switch": {
				proxyOfflineRep(false, offline.State{Enabled: true, Reason: "INC-7", ChangedBy: who}, names),
				map[string]any{"enabled": true, "reason": "INC-7", "changedBy": told(who)},
			},
			"the override of the log levels": {overrideBody(sysstate.LogLevelOverride{SetBy: "olga"}, names), map[string]any{"setBy": told("olga")}},
			"an exposure rule": {
				docOfRule(authz.ExposureRule{Name: "sdk", CreatedBy: who, UpdatedBy: who}, names), map[string]any{"name": "sdk", "createdBy": told(who), "updatedBy": told(who)},
			},
			"a project a Bastion may distribute": {
				bastionProjectRep(bastionmain.AllowedProject{Key: "web", AllowedBy: "olga"}, names), map[string]any{"project": "web", "allowedBy": told("olga")},
			},
			"the limits' settings": {s.settingsRep(ctx, l, limits.Settings{Version: 2, UpdatedBy: "u-9"}), map[string]any{"version": 2.0, "updatedBy": told("olga")}},
			"a limit profile": {
				s.profileRep(ctx, l, limits.Profile{Key: "partners", CreatedBy: "u-9", UpdatedBy: "u-9"}, [2]int64{}, true),
				map[string]any{"key": "partners", "createdBy": told("olga"), "updatedBy": told("olga")},
			},
			"a project's maximum": {
				s.maximumRep(ctx, l, x, "web", limits.Maximum{ProjectKey: "web", Version: 2, UpdatedBy: "u-9"}), map[string]any{"project": "web", "updatedBy": told("olga")},
			},
			"a limit of the installation": {
				s.ruleRep(ctx, l, limitstore.Names{}, x, rule),
				map[string]any{"id": "r-1", "note": told(why), "createdBy": told("olga"), "updatedBy": told("olga")},
			},
			"a limit as the release ships it": {s.ruleRep(ctx, l, limitstore.Names{}, x, shipped), map[string]any{"id": "r-2", "note": "Signed-in users."}},
			"a support bundle in the list":    {supportBundleSummary(bundle, names), map[string]any{"name": "case 7", "createdBy": told("u-9")}},
			"a support bundle":                {supportBundleBody(bundle, names), map[string]any{"name": "case 7", "createdBy": told("u-9")}},
			"an instance-wide cleanup rule": {
				cleanupStoredRule(cleanup.Rule{Key: "old", CreatedBy: "u-9", UpdatedBy: "u-9"}, false, names),
				map[string]any{"key": "old", "createdBy": told("u-9"), "updatedBy": told("u-9")},
			},
			"a version kept against an instance-wide cleanup rule": {
				cleanupException(cleanup.Rule{Key: "old"}, cleanup.Exception{Version: "1.0", CreatedBy: "u-9"}, names),
				map[string]any{"version": "1.0", "createdBy": told("u-9")},
			},
			"a version kept against a repository's cleanup rule": {
				cleanupException(cleanup.Rule{Key: "old", RepoID: 3}, cleanup.Exception{Version: "1.0", CreatedBy: "u-9"}, names),
				map[string]any{"version": "1.0", "createdBy": "u-9"},
			},
			"a repository's cleanup rule": {
				cleanupStoredRule(cleanup.Rule{Key: "old", RepoID: 3, CreatedBy: "u-9", UpdatedBy: "u-9"}, false, names),
				map[string]any{"key": "old", "createdBy": "u-9", "updatedBy": "u-9"},
			},
			"a lifted block of the installation": {
				s.blockRep(ctx, l, limitstore.Names{}, limitstore.BlockRow{ID: "b-1", PlaceKey: "instance", LiftedBy: "u-9"}),
				map[string]any{"id": "b-1", "liftedBy": told("olga")},
			},
		} {
			t.Run(what+" for "+caller.name, func(t *testing.T) { wantMembers(t, c.rep, c.want) })
		}
	}
}

// blockedRepo answers the repository of a block's place.
type blockedRepo struct{ repository.Reader }

func (blockedRepo) ByID(_ context.Context, id int64) (repository.Repository, error) {
	return repository.Repository{ID: strconv.FormatInt(id, 10), Name: qname.Repo{Project: "web", Key: "npm"}}, nil
}

// TestR_LIM_031_R_LIM_033_AProjectsLimitNamesItsWriterToItsOwner: who wrote a limit or the ceilings of a project, its note, and who lifted
// a block there are told to an internal caller at the main installation's own door and to an Owner of that project, an external one too;
// every other reader, an Owner of another project among them, gets null (Q-API-15270). Unit with fakes, microseconds.
func TestR_LIM_031_R_LIM_033_AProjectsLimitNamesItsWriterToItsOwner(t *testing.T) {
	const why = "Asked for in ticket OPS-4711."
	l := LimitsServices{Principals: oneUser{"u-9", "olga"}, Repos: blockedRepo{}}
	x := limits.NewIndex(limits.Snapshot{})
	project := limits.Place{Kind: limits.PlaceProject, ProjectKey: "web"}
	repo := limits.Place{Kind: limits.PlaceRepository, ProjectKey: "web", RepoID: 7, Repo: qname.Repo{Project: "web", Key: "npm"}}
	rule := func(p limits.Place) limits.Rule {
		return limits.Rule{ID: "r-1", Place: p, Note: why, CreatedBy: "u-9", UpdatedBy: "u-9", Version: 1}
	}
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	ceilings := [2]limits.Ceiling{{RepoID: 7, UpdatedBy: "u-9", UpdatedAt: at}, {RepoID: 7}}
	for _, caller := range namesFor {
		for _, owned := range []string{"", "other", "web"} {
			s := New(Options{Access: projectCaller{owns: map[string]bool{owned: owned != ""}}})
			ctx := caller.ctx(t.Context())
			told := func(v string) any {
				if caller.names || owned == "web" {
					return v
				}
				return nil
			}
			limit := map[string]any{"id": "r-1", "note": told(why), "createdBy": told("olga"), "updatedBy": told("olga")}
			for what, c := range map[string]struct {
				rep  any
				want map[string]any
			}{
				"a project's limit":    {s.ruleRep(ctx, l, limitstore.Names{}, x, rule(project)), limit},
				"a repository's limit": {s.ruleRep(ctx, l, limitstore.Names{}, x, rule(repo)), limit},
				"the ceilings":         {s.ceilingsRep(ctx, l, repo, ceilings), map[string]any{"repository": "web/npm", "updatedBy": told("olga")}},
				"a lifted block": {
					s.blockRep(ctx, l, limitstore.Names{}, limitstore.BlockRow{ID: "b-1", PlaceKey: "repository:7", LiftedBy: "u-9"}),
					map[string]any{"id": "b-1", "liftedBy": told("olga")},
				},
			} {
				t.Run(fmt.Sprintf("%s for %s, Owner of %q", what, caller.name, owned), func(t *testing.T) { wantMembers(t, c.rep, c.want) })
			}
		}
	}
}

// TestR_LIM_031_ANoteThatIsWithheldOutlivesAWrite: a replace without a note, or with null, as a caller who is not told the note sends the
// rule back, keeps the stored one; a caller who reads the note takes it away so, and a note that is sent is stored. Unit, microseconds.
func TestR_LIM_031_ANoteThatIsWithheldOutlivesAWrite(t *testing.T) {
	sent := func(s string) *string { return &s }
	for _, c := range []struct {
		in   *string
		told bool
		want string
	}{{nil, false, "stored"}, {nil, true, ""}, {sent(""), false, ""}, {sent("new"), false, "new"}, {sent("new"), true, "new"}} {
		if got := noteToStore(c.in, "stored", c.told); got != c.want {
			t.Errorf("noteToStore(%v, told %v) = %q, want %q", c.in, c.told, got, c.want)
		}
	}
}
