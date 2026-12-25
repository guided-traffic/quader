package shipped

import (
	"bytes"
	"context"
	"errors"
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
