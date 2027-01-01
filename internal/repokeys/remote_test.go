package repokeys

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// The repositories of a test format that declares keys for its remotes (formats.SigningKeys.Remotes), beside setup's.
const (
	remotesRemote int64 = iota + 101
	remotesLocal
)

// setupRemotes is setup with the test format test-remotes bound with Remotes and the rotation announce, as Hex declares it
// (formats/hex.md Q-HEX-4), over the fake kind: what is tested is the class rule, not the key's material.
func setupRemotes(t *testing.T) (*Custody, *fakeDB) {
	t.Helper()
	c, d := setup(t)
	d.repos[remotesRemote] = repoRef{ID: remotesRemote, Project: "p", Ref: "p/hex-remote", Format: "test-remotes", Class: "remote"}
	d.repos[remotesLocal] = repoRef{ID: remotesLocal, Project: "p", Ref: "p/hex", Format: "test-remotes", Class: "local"}
	// The announcing test format's binding, with setup's hooks of the fake database, and Remotes.
	f, _ := Declared("test-announce")
	f.Remotes = true
	if err := Bind("test-remotes", f); err != nil {
		t.Fatal(err)
	}
	return c, d
}

// TestR_HEX_006_ARemoteOfADeclaringFormatGetsItsKeyAndAnyOtherRemoteNone: a remote of a format that declares Remotes gets its primary key
// in the transaction that creates it and runs the format's creation hook, and its keys are listed, served, signed with and rotated as a
// local's; a remote of a format that does not declare it still gets nothing and answers not_applicable (R-REPO-080, Q-HEX-4).
func TestR_HEX_006_ARemoteOfADeclaringFormatGetsItsKeyAndAnyOtherRemoteNone(t *testing.T) {
	c, d := setupRemotes(t)
	ctx := context.Background()
	create(t, c, remotesRemote, "remote")
	create(t, c, cosignRemote, "remote")
	if got := states(t, c, remotesRemote); got != "primary" {
		t.Fatalf("the declaring format's remote holds %q", got)
	}
	if len(d.rows) != 1 || d.rows[0].RepoID != remotesRemote {
		t.Fatalf("rows %+v: only the declaring format's remote has a key", d.rows)
	}
	if want := []string{"101 remote"}; !slices.Equal(d.created, want) {
		t.Errorf("the format's creation hook ran for %v", d.created)
	}
	if _, err := c.List(ctx, cosignRemote); codeOf(err) != errs.CodeNotApplicable {
		t.Errorf("a remote of a format without Remotes = %v", err)
	}
	if _, err := c.CreateNext(ctx, NewKey{RepoID: cosignRemote, Generate: true}); codeOf(err) != errs.CodeNotApplicable {
		t.Errorf("a next key of a remote of a format without Remotes = %v", err)
	}

	// The remote's key is rotated as a local's: announce serves the next key beside the primary and signs with the primary alone.
	next := generateNext(t, c, remotesRemote)
	block, _, err := c.PublicBlock(ctx, remotesRemote)
	if err != nil || len(block) == 0 {
		t.Fatalf("the remote's public block = %q, %v", block, err)
	}
	signers, err := c.Signers(ctx, remotesRemote)
	if err != nil || len(signers) != 1 || signers[0].State != StatePrimary {
		t.Fatalf("the remote's signers = %+v, %v", signers, err)
	}
	l, err := c.Promote(ctx, remotesRemote, "")
	if err != nil || l.Keys[0].Fingerprint != next.Fingerprint || l.Keys[0].State != StatePrimary {
		t.Fatalf("the promotion = %+v, %v", l, err)
	}
	if !slices.Contains(d.changed, remotesRemote) {
		t.Errorf("a key change of the remote did not reach the format's hook: %v", d.changed)
	}
	// A local of the same format is keyed as before.
	create(t, c, remotesLocal, "local")
	if got := states(t, c, remotesLocal); got != "primary" {
		t.Errorf("the declaring format's local holds %q", got)
	}
}

// TestR_REPO_080_ASwitchedOnRepositoryWithoutAKeyGetsItsFirst: a repository that never had a key gets its primary key when it is switched
// on, recorded and once, with the format's creation hook; one that holds a key in any state, a withheld one included, and one without
// signing keys get nothing (Q-REPO-249560). A costly key is made in the place reserved before the transaction or not at all.
func TestR_REPO_080_ASwitchedOnRepositoryWithoutAKeyGetsItsFirst(t *testing.T) {
	c, d := setupRemotes(t)
	on := func(ctx context.Context, id int64) error {
		return c.o.DB.InTx(ctx, func(tx meta.Tx) error { return c.OnSwitchedOn(ctx, tx, id) })
	}
	for range 2 {
		if err := on(t.Context(), remotesRemote); err != nil {
			t.Fatal(err)
		}
	}
	if got := states(t, c, remotesRemote); got != "primary" || !slices.Equal(d.created, []string{"101 remote"}) {
		t.Errorf("keys %q, the format's creation hook ran for %v; want one primary key and one run", got, d.created)
	}
	if len(d.events) != 1 || d.events[0].Type != audit.EventRepoSigningKeyCreated || d.events[0].Subject.Name != "p/hex-remote" {
		t.Errorf("events %+v, want the key's creation once", d.events)
	}
	d.rows[0].State = StateWithheld
	for _, id := range []int64{remotesRemote, cosignRemote, plainLocal, 999} {
		if err := on(t.Context(), id); err != nil {
			t.Errorf("repository %d: %v", id, err)
		}
	}
	if len(d.rows) != 1 || d.rows[0].State != StateWithheld {
		t.Errorf("rows %+v, want the withheld key alone", d.rows)
	}

	f, _ := Declared("test-remotes")
	f.Kind = &gatedKind{places: make(chan struct{}, 1)}
	if err := Bind("test-remotes", f); err != nil {
		t.Fatal(err)
	}
	if err := on(t.Context(), remotesLocal); !errors.Is(err, errNoPlace) || len(d.rows) != 1 {
		t.Errorf("without a place: %v, %d rows", err, len(d.rows))
	}
	held, give, err := ReservePlace(t.Context(), "test-remotes", "local")
	if err != nil {
		t.Fatal(err)
	}
	defer give()
	if err := on(held, remotesLocal); err != nil || states(t, c, remotesLocal) != "primary" {
		t.Errorf("in its place: %v, keys %q", err, states(t, c, remotesLocal))
	}
}
