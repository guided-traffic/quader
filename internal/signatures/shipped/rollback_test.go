package shipped

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/tuf"

	"github.com/guided-traffic/quader/internal/signatures/shipped/tuftest"
)

// TestR_SIG_017_ARefreshFromTheKeptRootRefusesARotatedOutKey: a refresh answers the newest root it verified and the versions it read
// (R-SIG-017). A repository that then withholds that root version and signs a higher snapshot with the online key it rotated out passes
// the chain from version 1, and is refused when the next refresh starts from the root the last one answered. Unit, milliseconds, a
// repository of a few kilobytes.
func TestR_SIG_017_ARefreshFromTheKeptRootRefusesARotatedOutKey(t *testing.T) {
	targets := map[string][]byte{TargetTrustedRoot: tuftest.TrustedRoot(t, "good"), TargetNPMKeys: npmKeysDoc(t)}
	repo := tuftest.New(t, targets)
	rotated := repo.RotateOnlineKey()
	repo.Publish(targets)
	got, err := refreshFrom(repo)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got.Root.Version != 2 || !bytes.Equal(got.Root.Document, rotated) || got.Targets.Version != 2 || len(got.Targets.Document) == 0 {
		t.Fatalf("the refresh answers root version %d and targets version %d, want 2 and 2 with their bytes", got.Root.Version, got.Targets.Version)
	}

	repo.WithholdNewestRoot()
	repo.Publish(targets)
	if old, err := refreshFrom(repo); err != nil || old.TUFVersion != 3 || old.Root.Version != 1 {
		t.Fatalf("from root version 1: root %d, snapshot %d, %v; the chain alone was to pass", old.Root.Version, old.TUFVersion, err)
	}
	if _, err := Refresh(context.Background(), RefreshOptions{URL: repo.URL, Client: repo.Client(), Root: got.Root.Document}); err == nil {
		t.Fatal("a snapshot signed with the rotated-out key passed from the kept root")
	}
}

// TestR_SIG_017_NoRoleGoesBack holds the comparison of a refresh with what Quader verified before and with what the release ships
// (R-SIG-017). Unit, microseconds.
func TestR_SIG_017_NoRoleGoesBack(t *testing.T) {
	kept, release := Versions{Snapshot: 170, Targets: 14, NPMRole: 9}, Versions{Snapshot: 166, Targets: 13, NPMRole: 10}
	for _, tc := range []struct {
		name string
		got  Versions
		want string
	}{
		{"equal", Versions{Snapshot: 170, Targets: 14, NPMRole: 10}, ""},
		{"higher", Versions{Snapshot: 171, Targets: 15, NPMRole: 11}, ""},
		{"npm's role no longer delegated", Versions{Snapshot: 171, Targets: 15}, ""},
		{
			"an older snapshot",
			Versions{Snapshot: 169, Targets: 14, NPMRole: 10},
			"the update repository served older metadata (snapshot version 169) than Quader verified before (170)",
		},
		{
			"older targets under a newer snapshot",
			Versions{Snapshot: 171, Targets: 13, NPMRole: 10},
			"the update repository served older metadata (targets version 13) than Quader verified before (14)",
		},
		{
			"an npm role older than the release's",
			Versions{Snapshot: 171, Targets: 14, NPMRole: 9},
			"the update repository served older metadata (registry.npmjs.org version 9) than this release of Quader ships (10)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckRollback(kept, release, tc.got)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var back *RollbackError
			if !errors.As(err, &back) || err.Error() != tc.want {
				t.Fatalf("%v, want %q", err, tc.want)
			}
		})
	}
}

// TestR_SIG_017_TheChainStartsAtTheNewestRoot: the chain starts at the kept root when it is newer than the release's, and at the release's
// newest shipped root, newer than the one sigstore-go embeds, when nothing newer is kept or what is kept does not read (R-SIG-017). Unit,
// microseconds.
func TestR_SIG_017_TheChainStartsAtTheNewestRoot(t *testing.T) {
	ships := shippedMetadata("root").Document
	newer := []byte(`{"signed":{"_type":"root","version":999}}`)
	for name, tc := range map[string]struct{ kept, want []byte }{
		"nothing kept": {nil, ships},
		"older kept":   {tuf.DefaultRoot(), ships},
		"unreadable":   {[]byte("{"), ships},
		"newer kept":   {newer, newer},
	} {
		if got := NewestRoot(tc.kept); len(got) == 0 || !bytes.Equal(got, tc.want) {
			t.Errorf("%s: the chain starts at version %d, want %d", name, versionOf(got), versionOf(tc.want))
		}
	}
}

// TestR_SIG_017_AKeptVersionIsAFloorWhileItsDocumentVerifies: a kept snapshot, targets metadata or npm role holds a refresh to its version
// while its document verifies under the metadata that delegates to the role now, and is let go once the role's key was replaced; the other
// roles' versions stay. The release's own versions follow the same rule (R-SIG-017). Unit, under 0.1 s, update repositories in memory with
// documents of a few hundred bytes.
func TestR_SIG_017_AKeptVersionIsAFloorWhileItsDocumentVerifies(t *testing.T) {
	targets := map[string][]byte{TargetTrustedRoot: tuftest.TrustedRoot(t, "good"), TargetNPMKeys: npmKeysDoc(t)}
	low := tuftest.Versions{Snapshot: 5, Targets: 5, NPMRole: 5}
	for _, tc := range []struct {
		name   string
		kept   tuftest.Versions
		rotate func(*tuftest.Repo)
		// refused is the role a refresh is refused for, floor what holds it, letGo what does not any more.
		refused string
		floor   Versions
		letGo   []LetGo
	}{
		{
			"no key replaced",
			tuftest.Versions{Snapshot: 9, Targets: 5, NPMRole: 5},
			func(*tuftest.Repo) {},
			"snapshot",
			Versions{Snapshot: 9, Targets: 5, NPMRole: 5},
			nil,
		},
		{
			"the online key replaced",
			tuftest.Versions{Snapshot: 9, Targets: 5, NPMRole: 5},
			func(r *tuftest.Repo) { r.RotateOnlineKey() },
			"",
			Versions{Targets: 5, NPMRole: 5},
			[]LetGo{{Role: "snapshot", Version: 9}},
		},
		{
			"the online key replaced, older targets",
			tuftest.Versions{Snapshot: 9, Targets: 6, NPMRole: 5},
			func(r *tuftest.Repo) { r.RotateOnlineKey() },
			"targets",
			Versions{Targets: 6, NPMRole: 5},
			[]LetGo{{Role: "snapshot", Version: 9}},
		},
		{
			"the online key replaced, a newer snapshot",
			tuftest.Versions{Snapshot: 4, Targets: 5, NPMRole: 5},
			func(r *tuftest.Repo) { r.RotateOnlineKey() },
			"",
			Versions{Targets: 5, NPMRole: 5},
			nil,
		},
		{
			"the targets' key replaced",
			tuftest.Versions{Snapshot: 5, Targets: 9, NPMRole: 5},
			func(r *tuftest.Repo) { r.RotateTargetsKey() },
			"",
			Versions{NPMRole: 5},
			[]LetGo{{Role: "targets", Version: 9}},
		},
		{
			"npm's key replaced",
			tuftest.Versions{Snapshot: 5, Targets: 5, NPMRole: 9},
			func(r *tuftest.Repo) { r.Delegate() },
			"",
			Versions{Snapshot: 5, Targets: 5},
			[]LetGo{{Role: roleNPM, Version: 9}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := tuftest.New(t, targets)
			repo.Delegate()
			repo.PublishAt(targets, tc.kept)
			first, err := refreshFrom(repo)
			if err != nil {
				t.Fatal(err)
			}
			tc.rotate(repo)
			repo.PublishAt(targets, low)
			got, err := refreshFrom(repo)
			if err != nil {
				t.Fatal(err)
			}
			for _, ships := range []bool{false, true} {
				kept, release := first.Roles(), Roles{}
				if ships {
					kept, release = release, kept
				}
				keptFloor, releaseFloor, letGo := Floors(kept, release, got.Roles())
				floor, none := keptFloor, releaseFloor
				want := slices.Clone(tc.letGo)
				if ships {
					floor, none = releaseFloor, keptFloor
					for i := range want {
						want[i].Shipped = true
					}
				}
				if floor != tc.floor || none != (Versions{}) || !slices.Equal(letGo, want) {
					t.Errorf("shipped %v: floors %+v and %+v, let go %+v; want %+v and %+v", ships, floor, none, letGo, tc.floor, want)
				}
				err := CheckRollback(keptFloor, releaseFloor, got.Versions())
				var back *RollbackError
				if errors.As(err, &back) != (tc.refused != "") || (back != nil && (back.Role != tc.refused || back.Shipped != ships)) {
					t.Errorf("shipped %v: %v, want a refusal for %q", ships, err, tc.refused)
				}
			}
		})
	}
}

// TestR_SIG_017_AKeptDocumentThatDoesNotReadKeepsItsVersion: a kept document of any role that does not read holds a refresh to its version,
// under a root that reads (R-SIG-017). Unit, milliseconds, the release's own metadata.
func TestR_SIG_017_AKeptDocumentThatDoesNotReadKeepsItsVersion(t *testing.T) {
	newest := Release().Metadata
	broken := func(m Metadata) Metadata { return Metadata{Document: []byte("{"), Version: m.Version + 1} }
	kept := Roles{Root: newest.Root, Snapshot: broken(newest.Snapshot), Targets: broken(newest.Targets), NPMRole: broken(newest.NPMRole)}
	if floor, _, letGo := Floors(kept, Roles{}, newest); floor != kept.Versions() || len(letGo) != 0 {
		t.Fatalf("floors %+v, let go %+v; want %+v and none", floor, letGo, kept.Versions())
	}
}

// TestR_SIG_017_WhichDocumentsAReleaseReplaces: between the release's documents and stored ones the higher snapshot version counts, unless
// one snapshot alone verifies under the newest root known. A release whose targets are older than kept ones that verify replaces nothing
// (R-SIG-017). Unit, under 0.1 s, the release's own metadata and an update repository in memory.
func TestR_SIG_017_WhichDocumentsAReleaseReplaces(t *testing.T) {
	repo := tuftest.New(t, map[string][]byte{TargetTrustedRoot: tuftest.TrustedRoot(t, "good"), TargetNPMKeys: npmKeysDoc(t)})
	other, err := refreshFrom(repo)
	if err != nil {
		t.Fatal(err)
	}
	rel := Release()
	foreign := rel
	foreign.Metadata.Snapshot = other.Snapshot
	v := rel.TUFVersion
	kept := func(change func(*Roles)) Roles {
		k := rel.Metadata
		change(&k)
		return k
	}
	forged := func(k *Roles) { k.Snapshot = Metadata{Document: other.Snapshot.Document, Version: v + 900} }
	for _, tc := range []struct {
		name   string
		rel    Snapshot
		kept   Roles
		stored int64
		want   int
	}{
		{"nothing stored", rel, Roles{}, 0, 1},
		{"stored without metadata, newer", rel, Roles{}, v + 1, -1},
		{"the same version", rel, rel.Metadata, v, 0},
		{"stored is newer", rel, rel.Metadata, v + 1, -1},
		{"stored is older", rel, rel.Metadata, v - 1, 1},
		{"the kept snapshot does not verify", rel, kept(forged), v + 900, 1},
		{"the kept snapshot does not verify, newer targets that do", rel, kept(func(k *Roles) { forged(k); k.Targets.Version++ }), v + 900, -1},
		{"the release's snapshot does not verify", foreign, rel.Metadata, v - 1, -1},
		{"neither verifies", foreign, kept(forged), v - 1, 1},
	} {
		if got := tc.rel.Compare(tc.kept, tc.stored); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}
