package filelinks

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/secrets"
)

// fakeStore is the table in memory: rows by ID, the items that are live, and the events it recorded.
type fakeStore struct {
	rows       map[string]*Row
	revoked    map[string]string
	live       map[int64]string // item ID -> its path now
	restricted bool
	events     []audit.Event
	lookups    int
	uses       map[string]int64
}

func newFake() *fakeStore {
	return &fakeStore{rows: map[string]*Row{}, revoked: map[string]string{}, live: map[int64]string{}, uses: map[string]int64{}}
}

func (f *fakeStore) Insert(_ context.Context, r Row, ev audit.Event, admin bool) error {
	if f.restricted && !admin {
		return PublicRestricted()
	}
	f.rows[r.ID] = &r
	f.events = append(f.events, ev)
	return nil
}

func (f *fakeStore) BySecret(_ context.Context, hash [32]byte) (Found, bool, error) {
	f.lookups++
	for _, r := range f.rows {
		if r.Hash == hash {
			_, revoked := f.revoked[r.ID]
			return Found{ID: r.ID, Hint: r.Hint, Revoked: revoked, RepositoryID: r.RepositoryID, Repo: qname.Repo{Project: "web", Key: "generic-local"}, ItemID: r.ItemID, Path: f.live[r.ItemID]}, true, nil
		}
	}
	return Found{}, false, nil
}

func (f *fakeStore) RevokeBySecret(_ context.Context, hash [32]byte, _ string, ev func(Leaked) audit.Event) (Leaked, bool, error) {
	for _, r := range f.rows {
		if _, revoked := f.revoked[r.ID]; r.Hash == hash && !revoked {
			f.revoked[r.ID] = ReasonRevoked
			l := Leaked{ID: r.ID, Repo: qname.Repo{Project: "web", Key: "generic-local"}, Path: r.Path, Creator: "user", CreatorName: "alice"}
			f.events = append(f.events, ev(l))
			return l, true, nil
		}
	}
	return Leaked{}, false, nil
}

func (f *fakeStore) List(context.Context, int64, string, *Position, int) ([]Link, error) {
	return nil, errors.New("the lists are the statement's (test/integration/files)")
}

func (f *fakeStore) Count(context.Context, int64, string) (int64, error) {
	return int64(len(f.rows)), nil
}

func (f *fakeStore) Get(_ context.Context, repoID int64, id string) (Link, bool, error) {
	r, ok := f.rows[id]
	if !ok || r.RepositoryID != repoID {
		return Link{}, false, nil
	}
	l := Link{ID: r.ID, ItemID: r.ItemID, Path: r.Path, Hint: r.Hint, Downloads: f.uses[r.ID]}
	if why, ok := f.revoked[r.ID]; ok {
		now := time.Now()
		l.RevokedAt, l.RevokedReason = &now, why
	}
	_, l.FilePresent = f.live[r.ItemID]
	return l, true, nil
}

func (f *fakeStore) Sealed(_ context.Context, repoID int64, id string, admin bool) (string, bool, error) {
	if f.restricted && !admin {
		return "", false, PublicRestricted()
	}
	r, ok := f.rows[id]
	if _, revoked := f.revoked[id]; !ok || revoked || r.RepositoryID != repoID {
		return "", false, nil
	}
	return r.Sealed, true, nil
}

func (f *fakeStore) Revoke(_ context.Context, repoID int64, id, _ string, ev func(string) audit.Event) (bool, error) {
	r, ok := f.rows[id]
	if _, revoked := f.revoked[id]; !ok || revoked || r.RepositoryID != repoID {
		return false, nil
	}
	f.revoked[id] = ReasonRevoked
	f.events = append(f.events, ev(r.Path))
	return true, nil
}

func (f *fakeStore) NoteUses(_ context.Context, uses []Use) error {
	for _, u := range uses {
		f.uses[u.ID] += u.N
	}
	return nil
}

// deleteItem is what the removing transaction does (RevokeRemoved): the item is gone and its live links are revoked for good.
func (f *fakeStore) deleteItem(item int64) {
	delete(f.live, item)
	for id, r := range f.rows {
		if _, revoked := f.revoked[id]; r.ItemID == item && !revoked {
			f.revoked[id] = ReasonFileDeleted
		}
	}
}

// ring loads a key ring of the given key IDs, each 32 bytes of its own value, the active one named.
func ring(t *testing.T, dir, active string, ids ...string) *secrets.KeyRing {
	t.Helper()
	var files []string
	for i, id := range ids {
		f := filepath.Join(dir, id+".key")
		if _, err := os.Stat(f); err != nil {
			key := bytes.Repeat([]byte{byte(i + 1)}, 32)
			if err := os.WriteFile(f, []byte(base64.StdEncoding.EncodeToString(key)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		files = append(files, f)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: files, ActiveKeyID: active})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// throttle counts the failures and answers exceeded.
type throttle struct {
	exceeded bool
	counted  int
}

func (t *throttle) Exceeded(context.Context) bool { return t.exceeded }
func (t *throttle) Count(context.Context)         { t.counted++ }

var target = Target{RepoID: 5, Repo: qname.Repo{Project: "web", Key: "generic-local"}, ItemID: 42, Path: "tools/installer/2.4.1/installer-2.4.1.msi"}

func alice() Caller {
	return Caller{Actor: audit.Actor{Kind: "user", ID: "0193a7c4-0000-7000-8000-0000000000a1", Name: "alice"}}
}

// TestR_STOR_112_ALinkIsAStoredTokenThatOpensOneFile: a link is a token of the type lnk; the store knows it by its hash and keeps it
// sealed, the creation is recorded without the secret, and the lookup by the hash finds the file it opens.
func TestR_STOR_112_ALinkIsAStoredTokenThatOpensOneFile(t *testing.T) {
	f := newFake()
	f.live[42] = target.Path
	s := New(Options{Store: f, Ring: ring(t, t.TempDir(), "k1", "k1")})
	ctx := context.Background()
	c, err := s.Create(ctx, alice(), target)
	if err != nil {
		t.Fatal(err)
	}
	if typ, err := token.Check(c.Secret); err != nil || typ != token.TypeLNK {
		t.Fatalf("the secret %q is no link token: %v", c.Secret, err)
	}
	row := f.rows[c.Link.ID]
	if row.Hash != token.Hash(c.Secret) || row.Hint != token.Hint(c.Secret) || strings.Contains(row.Sealed, c.Secret[8:]) || !secrets.IsSealed(row.Sealed) {
		t.Fatalf("row %+v", row)
	}
	if len(f.events) != 1 || f.events[0].Type != audit.EventFileLinkCreated || strings.Contains(string(f.events[0].Details), c.Secret[8:]) ||
		f.events[0].Subject.ID != c.Link.ID || f.events[0].Path != target.Path {
		t.Fatalf("events %+v", f.events)
	}
	got, err := s.ResolveLink(ctx, token.Hash(c.Secret), token.Request{})
	if err != nil || got.ID != c.Link.ID || got.ItemID != 42 || got.Path != target.Path || got.Repo != target.Repo {
		t.Fatalf("resolve: %+v, %v", got, err)
	}
	if a := Address(c.Secret, "dir/a b+c.tar.gz"); a != "/files/-/"+c.Secret+"/a%20b+c.tar.gz" {
		t.Fatalf("address %q", a)
	}
}

// TestR_STOR_113_EveryLinkThatOpensNothingIsRefusedAlikeAndCounted: an unknown link, a revoked one and one whose file was deleted are
// refused by the one lookup, each counted as a failed credential of the address (R-AUTH-038); a throttled address is not looked up. A
// later upload to the deleted file's path opens nothing of the old link: the link names the item, and the delete revoked it for good.
func TestR_STOR_113_EveryLinkThatOpensNothingIsRefusedAlikeAndCounted(t *testing.T) {
	f := newFake()
	f.live[42], f.live[43] = target.Path, "other.bin"
	s := New(Options{Store: f, Ring: ring(t, t.TempDir(), "k1", "k1")})
	ctx := context.Background()
	revoked, _ := s.Create(ctx, alice(), target)
	deleted, _ := s.Create(ctx, alice(), Target{RepoID: 5, Repo: target.Repo, ItemID: 43, Path: "other.bin"})
	if ok, err := s.Revoke(ctx, alice(), 5, target.Repo, revoked.Link.ID); !ok || err != nil {
		t.Fatalf("revoke: %v, %v", ok, err)
	}
	f.deleteItem(43)
	f.live[44] = "other.bin" // a later upload to the path is a new item
	unknown, _ := token.Generate(token.TypeLNK)
	for name, secret := range map[string]string{"unknown": unknown, "revoked": revoked.Secret, "file deleted": deleted.Secret} {
		th := &throttle{}
		before := f.lookups
		_, err := s.ResolveLink(ctx, token.Hash(secret), token.Request{Throttle: th})
		if !errors.Is(err, token.ErrUnknown) && !errors.Is(err, token.ErrRevoked) {
			t.Errorf("%s: %v", name, err)
		}
		if th.counted != 1 || f.lookups-before != 1 {
			t.Errorf("%s: %d failures counted, %d lookups", name, th.counted, f.lookups-before)
		}
	}
	th := &throttle{exceeded: true}
	before := f.lookups
	var te *token.ThrottledError
	if _, err := s.ResolveLink(ctx, token.Hash(revoked.Secret), token.Request{Throttle: th, RetryAfter: time.Minute}); !errors.As(err, &te) || f.lookups != before {
		t.Fatalf("a throttled address: %v, %d lookups", err, f.lookups-before)
	}
	if again, err := s.Revoke(ctx, alice(), 5, target.Repo, revoked.Link.ID); again || err != nil {
		t.Fatalf("a revoked link revoked again: %v, %v", again, err)
	}
	if f.events[len(f.events)-1].Type != audit.EventFileLinkRevoked || len(f.events[len(f.events)-1].Journal) == 0 {
		t.Fatalf("the revocation's event %+v has no journal entry", f.events[len(f.events)-1])
	}
}

// TestR_STOR_112_ALinkIsShownAgainAcrossARotationOfTheKeyRing: the publisher is shown a live link again from its sealed secret
// (Q-STOR-535); after the key ring's rotation the secret still opens with the old key in the ring, the lookup by the hash never needs
// the ring, and secrets-reencrypt reseals it under the new key like every registered column. A revoked link is shown no more.
func TestR_STOR_112_ALinkIsShownAgainAcrossARotationOfTheKeyRing(t *testing.T) {
	dir := t.TempDir()
	f := newFake()
	f.live[42] = target.Path
	ctx := context.Background()
	c, err := New(Options{Store: f, Ring: ring(t, dir, "k1", "k1")}).Create(ctx, alice(), target)
	if err != nil {
		t.Fatal(err)
	}
	rotated := ring(t, dir, "k2", "k1", "k2")
	s := New(Options{Store: f, Ring: rotated})
	if got, ok, err := s.Reveal(ctx, alice(), 5, c.Link.ID); !ok || err != nil || got != c.Secret {
		t.Fatalf("shown again after the rotation: %q, %v, %v", got, ok, err)
	}
	row := f.rows[c.Link.ID]
	resealed, changed, err := rotated.Reseal(SealedColumn(), secrets.Row(c.Link.ID), row.Sealed)
	if err != nil || !changed {
		t.Fatalf("reseal: %v, %v", changed, err)
	}
	row.Sealed = resealed
	if got, ok, err := New(Options{Store: f, Ring: ring(t, dir, "k2", "k2")}).Reveal(ctx, alice(), 5, c.Link.ID); !ok || err != nil || got != c.Secret {
		t.Fatalf("shown again with the old key removed: %q, %v, %v", got, ok, err)
	}
	if _, err := New(Options{Store: f}).ResolveLink(ctx, token.Hash(c.Secret), token.Request{}); err != nil {
		t.Fatalf("the lookup needed the ring: %v", err)
	}
	if _, ok, _ := s.Reveal(ctx, alice(), 6, c.Link.ID); ok {
		t.Fatal("shown through another repository")
	}
	_, _ = s.Revoke(ctx, alice(), 5, target.Repo, c.Link.ID)
	if _, ok, _ := s.Reveal(ctx, alice(), 5, c.Link.ID); ok {
		t.Fatal("a revoked link was shown again")
	}
}

// TestR_STOR_112_APublicLevelRestrictedToAdministratorsRestrictsLinks: while the installation restricts the level public to
// administrators (R-AUTHZ-037), only a holder of security-settings:write creates a link (Q-STOR-534) and is shown one again
// (Q-STOR-646), refused with visibility_level_restricted.
func TestR_STOR_112_APublicLevelRestrictedToAdministratorsRestrictsLinks(t *testing.T) {
	f := newFake()
	f.restricted = true
	s := New(Options{Store: f, Ring: ring(t, t.TempDir(), "k1", "k1")})
	restricted := func(err error) bool {
		e, ok := errs.As(err)
		return ok && e.Code == errs.CodeVisibilityLevelRestricted
	}
	if _, err := s.Create(context.Background(), alice(), target); !restricted(err) {
		t.Fatalf("err = %v", err)
	}
	admin := alice()
	admin.Admin = true
	c, err := s.Create(context.Background(), admin, target)
	if err != nil {
		t.Fatalf("an administrator: %v", err)
	}
	if _, _, err := s.Reveal(context.Background(), alice(), 5, c.Link.ID); !restricted(err) {
		t.Fatalf("shown again to a caller who is no administrator: %v", err)
	}
	if got, ok, err := s.Reveal(context.Background(), admin, 5, c.Link.ID); !ok || err != nil || got != c.Secret {
		t.Fatalf("shown again to an administrator: %v, %v", ok, err)
	}
}

// TestR_STOR_113_TheDownloadsOfALinkAreCountedForItsPublisher: the downloads a replica serves through a link are added to it in one
// write per link however often it was used.
func TestR_STOR_113_TheDownloadsOfALinkAreCountedForItsPublisher(t *testing.T) {
	f := newFake()
	s := New(Options{Store: f})
	for range 3 {
		s.NoteUse("a")
	}
	s.NoteUse("b")
	if err := s.FlushUses(context.Background()); err != nil || f.uses["a"] != 3 || f.uses["b"] != 1 {
		t.Fatalf("uses %v, %v", f.uses, err)
	}
	if err := s.FlushUses(context.Background()); err != nil || f.uses["a"] != 3 {
		t.Fatalf("a second flush counted again: %v", f.uses)
	}
}

// TestR_HA_054_TheReplayOfARevokedLinkReadsOnlyAListOfIDs: the journal entry of file.link.revoked is an untrusted claim: a list of 1 to
// 1,000 IDs and a reason; anything else is skipped as malformed before it reaches a statement, and the handler is registered.
func TestR_HA_054_TheReplayOfARevokedLinkReadsOnlyAListOfIDs(t *testing.T) {
	if h, ok := journal.HandlerFor(audit.EventFileLinkRevoked); !ok || h.Apply == nil {
		t.Fatal("no replay handler for file.link.revoked")
	}
	id := "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12"
	many := make([]string, maxPerEvent+1)
	for i := range many {
		many[i] = id
	}
	tooMany, _ := json.Marshal(map[string]any{"linkIds": many})
	for entry, want := range map[string]bool{
		`{"linkIds":["` + id + `"],"reason":"revoked"}`:      true,
		`{"linkIds":["` + id + `"],"reason":"file_deleted"}`: true,
		`{"linkIds":["` + id + `"]}`:                         true,
		`{"linkIds":[]}`:                                     false,
		`{"linkIds":["not-an-id"]}`:                          false,
		`[1]`:                                                false,
		string(tooMany):                                      false,
	} {
		if _, _, ok := revokedEntry(journal.Object{Entry: json.RawMessage(entry)}); ok != want {
			t.Errorf("%.60s: ok %v, want %v", entry, ok, want)
		}
	}
	ids, reason, _ := revokedEntry(journal.Object{Entry: json.RawMessage(`{"linkIds":["` + id + `"],"reason":"forged"}`)})
	if len(ids) != 1 || reason != ReasonRevoked {
		t.Fatalf("an unknown reason: %v %q", ids, reason)
	}
}

// heldUses is a store whose writes of counted downloads wait for release, or for the end of their context.
type heldUses struct {
	*fakeStore
	entered, release chan struct{}
}

func (h *heldUses) NoteUses(ctx context.Context, uses []Use) error {
	h.entered <- struct{}{}
	select {
	case <-h.release:
		return h.fakeStore.NoteUses(ctx, uses)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// R-STOR-113, R-ARCH-032: a flush of the links' downloads waits for the batch the loop is writing, as long as its caller's context
// lives; one that cannot wait says so and drops nothing. On the test's own clock, two downloads in memory.
func TestR_STOR_113_AFlushWaitsForTheBatchTheLoopWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &heldUses{fakeStore: newFake(), entered: make(chan struct{}, 4), release: make(chan struct{})}
		s := New(Options{Store: store})
		s.NoteUse("l1")
		go s.RunUses(t.Context())
		<-store.entered // the loop has taken the batch, and nothing is written
		s.NoteUse("l1")
		ended, cancel := context.WithCancel(t.Context())
		cancel()
		if err := s.FlushUses(ended); !errors.Is(err, context.Canceled) || len(store.entered) != 0 {
			t.Errorf("a flush that could not wait answered %v after %d writes of its own, want its context's error and none", err, len(store.entered))
		}
		flushed := make(chan error, 1)
		go func() { flushed <- s.FlushUses(t.Context()) }()
		synctest.Wait()
		if len(flushed) != 0 || len(store.entered) != 0 {
			t.Error("a flush went on while the loop's batch was not written")
		}
		close(store.release)
		if err := <-flushed; err != nil {
			t.Errorf("the flush after the write: %v", err)
		}
		if n := store.uses["l1"]; n != 2 {
			t.Errorf("%d downloads written, want the loop's one and the one counted meanwhile", n)
		}
	})
}
