package repokeys

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/secrets"
)

// fakeKind is a key kind without cryptography: a key's fingerprint is the SHA-1 of its seed, its secret and its public part name it.
type fakeKind struct{}

func (fakeKind) Name() string { return "fake" }

func (fakeKind) material(seed string, created time.Time) Material {
	sum := sha1.Sum([]byte(seed))
	fp := strings.ToUpper(hex.EncodeToString(sum[:]))
	return Material{Fingerprint: fp, Algorithm: 22, Bits: 256, Created: created, BoundSince: created, Public: "public " + fp, Secret: []byte("secret " + fp)}
}

func (k fakeKind) Generate(_ Owner, created, _ time.Time) (Material, error) {
	return k.material(rand.Text(), created), nil
}

func (k fakeKind) Import(_ Owner, armored, _ []byte, now time.Time) (Material, error) {
	if string(armored) == "refused" {
		return Material{}, fmt.Errorf("a key of 1024 bits: %w", ErrRefused)
	}
	return k.material(string(armored), now), nil
}

func (fakeKind) ValidFingerprint(text string) bool {
	_, err := hex.DecodeString(text)
	return err == nil && len(text) == 40
}

func (fakeKind) PublicBlock(publics []string) ([]byte, error) {
	return []byte(strings.Join(publics, "\n")), nil
}

// fakeTx is a transaction nobody looks into: the recorder and the hooks of the tests only count.
type fakeTx struct{ meta.Tx }

type fakeRow struct {
	Key
	sealed string
}

// fakeDB is the database of the tests: the repositories, the key rows in insertion order, the hooks' calls and the events. A
// transaction that fails leaves the rows as they were.
type fakeDB struct {
	repos   map[int64]repoRef
	rows    []fakeRow
	clock   time.Time
	changed []int64
	created []string
	events  []audit.Event
	// open is set while a transaction runs, and opened counts them; rerun makes each one run twice, as the runner's retry after a lost
	// connection does: the first attempt is rolled back.
	open   bool
	opened int
	rerun  bool
}

func (d *fakeDB) InTx(_ context.Context, fn func(tx meta.Tx) error) error {
	d.open = true
	d.opened++
	defer func() { d.open = false }()
	saved, events := slices.Clone(d.rows), len(d.events)
	if d.rerun {
		if err := fn(fakeTx{}); err != nil {
			return err
		}
		d.rows, d.events = slices.Clone(saved), d.events[:events]
	}
	if err := fn(fakeTx{}); err != nil {
		d.rows, d.events = saved, d.events[:events]
		return err
	}
	return nil
}

func (d *fakeDB) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	d.events = append(d.events, ev)
	return nil
}

func (d *fakeDB) Record(_ context.Context, ev audit.Event) { d.events = append(d.events, ev) }

type fakeRows struct{ d *fakeDB }

func (f fakeRows) repo(_ context.Context, id int64, _ bool) (repoRef, bool, error) {
	r, ok := f.d.repos[id]
	return r, ok, nil
}

func (f fakeRows) now(context.Context) (time.Time, error) { return f.d.clock, nil }

func (f fakeRows) keys(_ context.Context, repoID int64, _ bool) (keySet, error) {
	var out keySet
	for _, r := range f.d.rows {
		if r.RepoID == repoID {
			out = append(out, r.Key)
		}
	}
	return out, nil
}

func (f fakeRows) sealed(_ context.Context, repoID int64) ([]sealedRow, error) {
	var out []sealedRow
	for _, state := range []string{StatePrimary, StateNext} {
		for _, r := range f.d.rows {
			if r.RepoID == repoID && r.State == state && r.sealed != "" {
				out = append(out, sealedRow{ID: r.ID, Fingerprint: r.Fingerprint, Sealed: r.sealed})
			}
		}
	}
	return out, nil
}

func (f fakeRows) known(_ context.Context, fp string) (bool, error) {
	return slices.ContainsFunc(f.d.rows, func(r fakeRow) bool { return r.Fingerprint == fp }), nil
}

func (f fakeRows) insert(_ context.Context, n newRow) error {
	f.d.rows = append(f.d.rows, fakeRow{Key: Key{
		ID: n.ID, RepoID: n.RepoID, Format: n.Format, Kind: n.Kind, Fingerprint: n.Material.Fingerprint, Algorithm: n.Material.Algorithm,
		Bits: n.Material.Bits, KeyCreated: n.Material.Created, BoundSince: n.Material.BoundSince, State: n.State, Origin: n.Origin,
		PublicKey: n.Material.Public, CreatedAt: f.d.clock,
	}, sealed: n.Sealed})
	return nil
}

func (f fakeRows) row(id string) *fakeRow {
	for i := range f.d.rows {
		if f.d.rows[i].ID == id {
			return &f.d.rows[i]
		}
	}
	return nil
}

func (f fakeRows) setState(_ context.Context, id, state, _ string) error {
	r := f.row(id)
	if r == nil || r.State == StateRetired {
		return errors.New("no such key")
	}
	r.State = state
	return nil
}

func (f fakeRows) retire(_ context.Context, id, _ string) error {
	r := f.row(id)
	if r == nil {
		return errors.New("no such key")
	}
	r.State, r.sealed = StateRetired, ""
	return nil
}

func testRing(t *testing.T) *secrets.KeyRing {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(b)), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{path}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The repositories of the tests: a local and a virtual one of a co-signing format, a local one of an announcing format, a remote, and
// one of a format that declares no keys.
const (
	cosignLocal int64 = iota + 1
	cosignVirtual
	announceLocal
	cosignRemote
	plainLocal
)

// setup binds the two test formats to the fake database's hooks and returns the custody over it.
func setup(t *testing.T) (*Custody, *fakeDB) {
	t.Helper()
	d := &fakeDB{clock: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC), repos: map[int64]repoRef{
		cosignLocal:   {ID: cosignLocal, Project: "p", Ref: "p/apt", Format: "test-cosign", Class: "local"},
		cosignVirtual: {ID: cosignVirtual, Project: "p", Ref: "p/apt-all", Format: "test-cosign", Class: "virtual"},
		announceLocal: {ID: announceLocal, Project: "p", Ref: "p/rpm", Format: "test-announce", Class: "local"},
		cosignRemote:  {ID: cosignRemote, Project: "p", Ref: "p/apt-remote", Format: "test-cosign", Class: "remote"},
		plainLocal:    {ID: plainLocal, Project: "p", Ref: "p/npm", Format: "test-plain", Class: "local"},
	}}
	changed := func(_ context.Context, _ meta.Tx, id int64) error { d.changed = append(d.changed, id); return nil }
	created := func(_ context.Context, _ meta.Tx, id int64, class string) error {
		d.created = append(d.created, fmt.Sprint(id, " ", class))
		return nil
	}
	for name, r := range map[string]Rotation{"test-cosign": CoSign, "test-announce": Announce} {
		if err := Bind(name, Format{Kind: fakeKind{}, Rotation: r, Changed: changed, Created: created}); err != nil {
			t.Fatal(err)
		}
	}
	c, err := New(Options{DB: d, Ring: testRing(t), Recorder: d})
	if err != nil {
		t.Fatal(err)
	}
	c.rowsOf = func(meta.Tx) (rowStore, error) { return fakeRows{d}, nil }
	prev := replayRows
	replayRows = func(meta.Tx) (rowStore, error) { return fakeRows{d}, nil }
	t.Cleanup(func() { replayRows = prev })
	return c, d
}

func create(t *testing.T, c *Custody, id int64, class string) {
	t.Helper()
	if err := c.OnCreated(context.Background(), fakeTx{}, id, "", class); err != nil {
		t.Fatal(err)
	}
}

func generateNext(t *testing.T, c *Custody, id int64) Key {
	t.Helper()
	k, err := c.CreateNext(context.Background(), NewKey{RepoID: id, Generate: true})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func codeOf(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func states(t *testing.T, c *Custody, id int64) string {
	t.Helper()
	l, err := c.List(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, k := range slices.Backward(l.Keys) {
		out = append(out, k.State)
	}
	return strings.Join(out, ",")
}

func TestR_REPO_080_ALocalOrVirtualRepositoryGetsItsPrimaryKeyWhenCreated(t *testing.T) {
	c, d := setup(t)
	create(t, c, cosignLocal, "local")
	create(t, c, cosignVirtual, "virtual")
	create(t, c, cosignRemote, "remote")
	if got := states(t, c, cosignLocal) + " " + states(t, c, cosignVirtual); got != "primary primary" {
		t.Errorf("states %q", got)
	}
	if len(d.rows) != 2 {
		t.Errorf("a remote got a key: %d rows", len(d.rows))
	}
	if want := []string{"1 local", "2 virtual"}; !slices.Equal(d.created, want) {
		t.Errorf("the format's creation hook ran for %v", d.created)
	}
	if len(d.events) != 2 || d.events[0].Type != audit.EventRepoSigningKeyCreated || !strings.Contains(string(d.events[0].Details), `"kind":"fake"`) {
		t.Errorf("events %+v", d.events)
	}
	_, err := c.List(context.Background(), cosignRemote)
	if codeOf(err) != errs.CodeNotApplicable {
		t.Errorf("a remote's list = %v", err)
	}
	if _, err := c.List(context.Background(), plainLocal); codeOf(err) != errs.CodeNotApplicable {
		t.Errorf("a format without keys = %v", err)
	}
	if _, err := c.List(context.Background(), 99); codeOf(err) != errs.CodeNotFound {
		t.Errorf("an unknown repository = %v", err)
	}
}

// TestR_REPO_080_CoSignSignsWithThePrimaryAndTheNextKey: under co-sign both keys are served and both sign, the primary first.
func TestR_REPO_080_CoSignSignsWithThePrimaryAndTheNextKey(t *testing.T) {
	c, _ := setup(t)
	create(t, c, cosignLocal, "local")
	next := generateNext(t, c, cosignLocal)
	signers, err := c.Signers(context.Background(), cosignLocal)
	if err != nil {
		t.Fatal(err)
	}
	if len(signers) != 2 || signers[0].State != StatePrimary || signers[1].Fingerprint != next.Fingerprint {
		t.Fatalf("signers %+v", signers)
	}
	for _, s := range signers {
		if string(s.Secret) != "secret "+s.Fingerprint {
			t.Errorf("the secret of %s did not open to what was sealed", s.Fingerprint)
		}
	}
	block, _, err := c.PublicBlock(context.Background(), cosignLocal)
	if err != nil || strings.Count(string(block), "public ") != 2 || !strings.HasSuffix(string(block), next.Fingerprint) {
		t.Errorf("block %q: %v", block, err)
	}
}

// TestR_RPM_008_AnnounceServesTheNextKeyAndSignsWithThePrimaryAlone: under announce the next key is in the public block and signs
// nothing (Q-RPM-8: a signature file with two signatures is refused).
func TestR_RPM_008_AnnounceServesTheNextKeyAndSignsWithThePrimaryAlone(t *testing.T) {
	c, _ := setup(t)
	create(t, c, announceLocal, "local")
	next := generateNext(t, c, announceLocal)
	signers, err := c.Signers(context.Background(), announceLocal)
	if err != nil {
		t.Fatal(err)
	}
	if len(signers) != 1 || signers[0].State != StatePrimary {
		t.Fatalf("signers %+v", signers)
	}
	block, _, err := c.PublicBlock(context.Background(), announceLocal)
	if err != nil || !strings.Contains(string(block), next.Fingerprint) {
		t.Errorf("the next key is not announced: %q %v", block, err)
	}
	l, err := c.List(context.Background(), announceLocal)
	if err != nil || l.Rotation != Announce || l.Kind != "fake" {
		t.Errorf("listing %+v: %v", l, err)
	}
	// After the promotion the announced key signs, and the old primary is neither served nor signs.
	if _, err := c.Promote(context.Background(), announceLocal, ""); err != nil {
		t.Fatal(err)
	}
	signers, _ = c.Signers(context.Background(), announceLocal)
	block, _, _ = c.PublicBlock(context.Background(), announceLocal)
	if len(signers) != 1 || signers[0].Fingerprint != next.Fingerprint || string(block) != "public "+next.Fingerprint {
		t.Errorf("after the promotion: signers %+v, block %q", signers, block)
	}
}

func TestR_REPO_080_APromotionRetiresTheOldPrimaryAndErasesItsPrivateKey(t *testing.T) {
	c, d := setup(t)
	create(t, c, cosignLocal, "local")
	if _, err := c.Promote(context.Background(), cosignLocal, ""); codeOf(err) != errs.CodeSigningKeyState {
		t.Errorf("a promotion without a next key = %v", err)
	}
	old := d.rows[0]
	next := generateNext(t, c, cosignLocal)
	l, err := c.Promote(context.Background(), cosignLocal, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Keys) != 2 || l.Keys[0].Fingerprint != next.Fingerprint || l.Keys[0].State != StatePrimary || l.Keys[1].State != StateRetired {
		t.Errorf("the answer lists %+v", l.Keys)
	}
	if d.rows[0].sealed != "" {
		t.Error("the old primary keeps its private key")
	}
	if want := []int64{cosignLocal, cosignLocal}; !slices.Equal(d.changed, want) {
		t.Errorf("the format's change hook ran for %v", d.changed)
	}
	ev := d.events[len(d.events)-1]
	if ev.Type != audit.EventRepoSigningKeyPromoted {
		t.Fatalf("event %s", ev.Type)
	}
	var entry map[string]any
	if err := json.Unmarshal(ev.Journal, &entry); err != nil {
		t.Fatal(err)
	}
	if entry["oldFingerprint"] != old.Fingerprint || entry["newFingerprint"] != next.Fingerprint || entry["repositoryId"] != float64(cosignLocal) {
		t.Errorf("journal entry %v", entry)
	}
	if strings.Contains(string(ev.Journal)+string(ev.Details), "secret") {
		t.Error("the event carries key material")
	}
}

func TestR_REPO_080_RetireTakesTheNextKeyAndANewKeyMustBeUnknown(t *testing.T) {
	c, d := setup(t)
	create(t, c, cosignLocal, "local")
	primary := d.rows[0].Fingerprint
	if err := c.Retire(context.Background(), cosignLocal, primary, ""); codeOf(err) != errs.CodeSigningKeyState {
		t.Errorf("retiring the primary = %v", err)
	}
	imported, err := c.CreateNext(context.Background(), NewKey{RepoID: cosignLocal, Armored: []byte("a key")})
	if err != nil || imported.Origin != OriginImported || imported.State != StateNext {
		t.Fatalf("import %+v: %v", imported, err)
	}
	if _, err := c.CreateNext(context.Background(), NewKey{RepoID: cosignLocal, Generate: true}); codeOf(err) != errs.CodeSigningKeyState {
		t.Errorf("a second next key = %v", err)
	}
	if err := c.Retire(context.Background(), cosignLocal, imported.Fingerprint, ""); err != nil {
		t.Fatal(err)
	}
	if got := states(t, c, cosignLocal); got != "primary,retired" {
		t.Errorf("states %q", got)
	}
	// A retired key cannot come back by import, here or in another repository.
	create(t, c, cosignVirtual, "virtual")
	if _, err := c.CreateNext(context.Background(), NewKey{RepoID: cosignVirtual, Armored: []byte("a key")}); codeOf(err) != errs.CodeSigningKeyKnown {
		t.Errorf("a known key = %v", err)
	}
	if _, err := c.CreateNext(context.Background(), NewKey{RepoID: cosignLocal, Armored: []byte("refused")}); codeOf(err) != errs.CodeSigningKeyUnsupported {
		t.Errorf("a refused key = %v", err)
	}
}

func replay(t *testing.T, event string, entry map[string]any) journal.Result {
	t.Helper()
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	res, err := applyEntry(context.Background(), fakeTx{}, journal.Env{}, journal.Object{ID: "e1", Event: event, Entry: raw})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestR_REPO_080_TheReplayWithholdsAndNeverErases: a restore returned the repository to primary A and next B. The journal says B was
// promoted and then a new next key C retired afterwards. The replay withholds A (keeping its sealed key), makes B primary, ignores what it
// cannot find, applies nothing twice, and an administrator reinstates a withheld key.
func TestR_REPO_080_TheReplayWithholdsAndNeverErases(t *testing.T) {
	c, d := setup(t)
	create(t, c, cosignLocal, "local")
	a := d.rows[0]
	b := generateNext(t, c, cosignLocal)
	promoted := map[string]any{"repositoryId": cosignLocal, "oldFingerprint": a.Fingerprint, "newFingerprint": b.Fingerprint}
	if res := replay(t, audit.EventRepoSigningKeyPromoted, promoted); res.Outcome != journal.Applied || res.Note != "" {
		t.Fatalf("promotion: %+v", res)
	}
	if got := states(t, c, cosignLocal); got != "withheld,primary" || d.rows[0].sealed != a.sealed {
		t.Fatalf("states %q, the withheld key's sealed value kept: %v", got, d.rows[0].sealed == a.sealed)
	}
	if res := replay(t, audit.EventRepoSigningKeyPromoted, promoted); res.Outcome != journal.AlreadyInEffect {
		t.Errorf("a second replay: %+v", res)
	}
	unknown := strings.Repeat("C", 40)
	if res := replay(t, audit.EventRepoSigningKeyRetired, map[string]any{"repositoryId": cosignLocal, "fingerprint": unknown}); res.Outcome != journal.SubjectUnknown {
		t.Errorf("an unknown key: %+v", res)
	}
	// The retirement of the key that is primary now leaves the repository without one, and the output says so.
	res := replay(t, audit.EventRepoSigningKeyRetired, map[string]any{"repositoryId": cosignLocal, "fingerprint": b.Fingerprint})
	if res.Outcome != journal.Applied || !strings.Contains(res.Note, "no primary signing key") {
		t.Errorf("retirement: %+v", res)
	}
	if signers, err := c.Signers(context.Background(), cosignLocal); err != nil || len(signers) != 0 {
		t.Errorf("a repository without a primary signs with %d keys: %v", len(signers), err)
	}
	for _, r := range d.rows {
		if r.sealed == "" {
			t.Errorf("the replay erased the private key of %s", r.Fingerprint)
		}
	}
	// Entries about another repository, a remote, or without a fingerprint change nothing.
	for name, ev := range map[string]map[string]any{
		"unknown repository": {"repositoryId": 99, "fingerprint": b.Fingerprint},
		"remote":             {"repositoryId": cosignRemote, "fingerprint": b.Fingerprint},
		"no fingerprint":     {"repositoryId": cosignLocal, "fingerprint": "x"},
	} {
		if res := replay(t, audit.EventRepoSigningKeyRetired, ev); res.Outcome == journal.Applied {
			t.Errorf("%s: %+v", name, res)
		}
	}
	events := len(d.events)
	k, err := c.Reinstate(context.Background(), cosignLocal, b.Fingerprint, "")
	if err != nil || k.State != StatePrimary {
		t.Fatalf("reinstate %+v: %v", k, err)
	}
	if k, err := c.Reinstate(context.Background(), cosignLocal, a.Fingerprint, ""); err != nil || k.State != StateNext {
		t.Errorf("the second withheld key returns as next: %+v %v", k, err)
	}
	if len(d.events) != events+2 || d.events[events].Type != audit.EventRepoSigningKeyReinstated {
		t.Errorf("events after the reinstatements: %d", len(d.events)-events)
	}
}

// TestR_REPO_080_ASealedKeyOpensOnlyUnderItsOwnRow: the sealed private key is bound to its row; moved to another row it does not open.
func TestR_REPO_080_ASealedKeyOpensOnlyUnderItsOwnRow(t *testing.T) {
	c, d := setup(t)
	create(t, c, cosignLocal, "local")
	generateNext(t, c, cosignLocal)
	if strings.Contains(d.rows[0].sealed, "secret") {
		t.Fatal("the stored value holds the private key in the clear")
	}
	d.rows[0].sealed, d.rows[1].sealed = d.rows[1].sealed, d.rows[0].sealed
	if _, err := c.Signers(context.Background(), cosignLocal); err == nil {
		t.Error("a sealed key opened under another row")
	}
}
