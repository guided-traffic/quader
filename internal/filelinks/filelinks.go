// Package filelinks keeps the links to one stored file (storage.md R-STOR-112, R-STOR-113, migration 00173): a link's secret is a token
// of the type lnk (R-AUTH-022) that a request on /files/-/<link>/<name> presents in its path, and whoever holds it downloads that one
// file and nothing else, with no other credential.
//
// The database knows a link by the SHA-256 of its secret, as every token, and keeps the secret sealed by the key ring as well
// (R-ARCH-021), so that its creator is shown it again (Q-STOR-535, Q-STOR-646): nothing is derived from a key, a rotation of
// the ring reseals the column like every sealed one, and the lookup by the hash does not touch the ring at all. A link opens the item it
// was created for: an overwrite in place serves the new bytes, a delete revokes it for good (the item store revokes in the removing
// transaction, internal/items), and a later upload to the path opens nothing of it.
//
// The package decides nothing about who may do what: the management API decides a link's operations on the file's coordinate before it
// calls them (R-API-088), and the decision point decides the link subject's read with its creator's access (R-AUTHZ-044, Q-STOR-645).
// Nothing is cached per replica: a link is looked up by one indexed statement per request, so a revocation ends it on every replica at
// its commit.
package filelinks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/secrets"
)

// sealedColumn is the sealed secret of a link, registered with the key ring's registry so that the status counts it and
// secrets-reencrypt reseals it after a rotation (R-ARCH-021).
var sealedColumn = secrets.Register("file_link", "id", "sealed_secret")

// SealedColumn is the registered column, for the tests of the registry.
func SealedColumn() secrets.Column { return sealedColumn }

// Route is the prefix of every link's address below the base URL (R-STOR-113).
const Route = "/files/-/"

// Reasons of a revocation, the values of file_link.revoked_reason and of the event's reason.
const (
	ReasonRevoked     = "revoked"
	ReasonFileDeleted = "file_deleted"
	// ReasonLeaked is the event's reason of a link revoked by its value (R-AUTH-029); its row's reason is revoked, and a restore
	// replays the journal's leaked as revoked.
	ReasonLeaked = "leaked"
)

// Sealer seals and opens the secret of a link; *secrets.KeyRing implements it.
type Sealer interface {
	Seal(c secrets.Column, row secrets.RowKey, plaintext []byte) (string, error)
	Open(c secrets.Column, row secrets.RowKey, sealed string) ([]byte, error)
}

// Row is a new link as the store writes it.
type Row struct {
	ID           string
	RepositoryID int64
	ItemID       int64
	Path         string
	Hash         [32]byte
	Hint         string
	Sealed       string
	CreatedBy    string
}

// Found is a link the lookup by its hash found: its repository, the item it opens, the item's path now ("" when the file is gone) and the
// principal ID of its creator ("" for none), whose access decides whether it opens the file (Q-STOR-645).
type Found struct {
	ID           string
	Hint         string
	Revoked      bool
	RepositoryID int64
	Repo         qname.Repo
	ItemID       int64
	Path         string
	CreatedBy    string
}

// Link is a link as a list shows it. It holds no secret.
type Link struct {
	ID        string
	ItemID    int64
	Path      string
	Hint      string
	CreatedAt time.Time
	// CreatedBy is `<kind>:<name>` of the creator, "" when it is gone; CreatorID its principal ID, "" for a link without one.
	CreatedBy string
	CreatorID string
	// RevokedAt is nil for a live link; RevokedReason is ReasonRevoked or ReasonFileDeleted then, RevokedBy who revoked it.
	RevokedAt     *time.Time
	RevokedReason string
	RevokedBy     string
	Downloads     int64
	LastUsedAt    *time.Time
	// FilePresent is whether the item the link opens is still stored.
	FilePresent bool
}

// Active reports whether the link opens its file now.
func (l Link) Active() bool { return l.RevokedAt == nil && l.FilePresent }

// Position is a link's place in the order of the lists (R-API-088): the links nobody revoked first, each half newest first.
type Position struct {
	Revoked   bool
	CreatedAt time.Time
	ID        string
}

// Position is the link's place in the order of the lists.
func (l Link) Position() Position {
	return Position{Revoked: l.RevokedAt != nil, CreatedAt: l.CreatedAt, ID: l.ID}
}

// Use is the downloads one replica counted for a link since its last flush.
type Use struct {
	ID string
	N  int64
	At time.Time
}

// Store is the table file_link; *PG implements it over PostgreSQL and records the events in the transaction of the change.
type Store interface {
	// Insert writes the row and its file.link.created. admin says whether the caller holds security-settings:write for the request;
	// without it the insert fails with PublicRestricted while the installation restricts the level public (R-AUTHZ-037).
	Insert(ctx context.Context, r Row, ev audit.Event, admin bool) error
	// BySecret finds a link by the SHA-256 of its secret; false for none.
	BySecret(ctx context.Context, hash [32]byte) (Found, bool, error)
	// List lists the repository's links that come after the position (nil: from the first) in the order of [Position], of one path when
	// path is set, at most limit.
	List(ctx context.Context, repoID int64, path string, after *Position, limit int) ([]Link, error)
	// Count is the number of links of a path, revoked ones included.
	Count(ctx context.Context, repoID int64, path string) (int64, error)
	// Get reads one link of the repository; false for none.
	Get(ctx context.Context, repoID int64, id string) (Link, bool, error)
	// Sealed reads the sealed secret of a live link of the repository; false for none. admin is as for Insert: without it the read fails
	// with PublicRestricted while the installation restricts the level public, as a creation would (Q-STOR-646).
	Sealed(ctx context.Context, repoID int64, id string, admin bool) (string, bool, error)
	// Revoke revokes a live link of the repository and records the event ev returns for it; false when there is none.
	Revoke(ctx context.Context, repoID int64, id, by string, ev func(path string) audit.Event) (bool, error)
	// NoteUses adds the counted downloads to their links.
	NoteUses(ctx context.Context, uses []Use) error
	// RevokeBySecret revokes the live link of a secret's SHA-256 and records the event ev returns for it; false when no live link has it.
	RevokeBySecret(ctx context.Context, hash [32]byte, by string, ev func(Leaked) audit.Event) (Leaked, bool, error)
}

// Leaked is a link revoked by its value (R-AUTH-029): its ID, its file and who created it, for the answer an administrator receives.
type Leaked struct {
	ID          string
	Repo        qname.Repo
	Path        string
	Creator     principal.Kind
	CreatorName string
}

// RevokeLeaked revokes a link by its value, for whoever found it somewhere (R-AUTH-029, the revocation of a token by its value): the
// link that has the value's SHA-256 is revoked for good and file.link.revoked records the reason leaked with the caller and its address,
// journaled, so a Bastion drops it within one feed poll. A value that names no live link changes nothing; found says which, for an
// administrator's answer only.
func (s *Service) RevokeLeaked(ctx context.Context, c Caller, raw string) (Leaked, bool, error) {
	if s.o.Store == nil {
		return Leaked{}, false, unavailable()
	}
	if typ, err := token.Check(raw); err != nil || typ != token.TypeLNK {
		return Leaked{}, false, token.ErrMalformed
	}
	return s.o.Store.RevokeBySecret(ctx, token.Hash(raw), principal.IDOrEmpty(c.Actor.ID), func(l Leaked) audit.Event {
		return RevokedEvent(c.Actor, c.Source, c.Endpoint, l.Repo, l.Path, ReasonLeaked, []string{l.ID})
	})
}

// Options configure [New].
type Options struct {
	Store Store
	// Ring seals the secret of a new link and opens it for the publisher (R-ARCH-021).
	Ring Sealer
	// Recent is the marker of credentials validated recently, the tokens' (R-AUTH-038): a link that opened its file within
	// auth.rate_limit.recent_token_window is looked up while its address is throttled, so the people behind one address keep the
	// links that work when one of them guesses (H-2490). Nil marks nothing.
	Recent token.RecentTokens
	// Now is the clock of the counted downloads; nil is time.Now.
	Now func() time.Time
	Log *slog.Logger
}

// Service is the links' one door.
type Service struct {
	o    Options
	uses uses
}

// New returns the service.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{o: o}
}

// Target is the stored file a new link opens: the caller decided that it may create links on it and looked it up.
type Target struct {
	RepoID int64
	Repo   qname.Repo
	ItemID int64
	Path   string
}

// Caller is who creates or revokes a link: the actor and the source of the event, and the principal ID the row names.
type Caller struct {
	Actor  audit.Actor
	Source audit.Source
	// Endpoint is the name of the endpoint the request came through, for the event.
	Endpoint string
	// Admin is whether the caller holds security-settings:write for the request: an administrator of R-AUTHZ-037 (Q-AUTHZ-283).
	Admin bool
}

// PublicRestricted is the refusal of a link by a caller who is no administrator while the installation restricts the level public to
// administrators (R-AUTHZ-037, Q-STOR-534): a link opens its file to whoever holds it, wider than any level.
func PublicRestricted() error {
	return errs.E(errs.Forbidden, errs.CodeVisibilityLevelRestricted,
		"The installation restricts the level public to administrators. A link opens its file to whoever holds it, so creating one needs security-settings:write.")
}

// Created is a new link with its secret, which the answer of the creation shows and every later reveal by its creator opens again.
type Created struct {
	Link   Link
	Secret string
}

// Create makes a link to the file and records file.link.created in the transaction of its row.
func (s *Service) Create(ctx context.Context, c Caller, t Target) (Created, error) {
	if s.o.Store == nil || s.o.Ring == nil {
		return Created{}, unavailable()
	}
	secret, err := token.Generate(token.TypeLNK)
	if err != nil {
		return Created{}, fmt.Errorf("filelinks: %w", err)
	}
	id := uuid.Must(uuid.NewV7()).String()
	sealed, err := s.o.Ring.Seal(sealedColumn, secrets.Row(id), []byte(secret))
	if err != nil {
		return Created{}, fmt.Errorf("filelinks: seal: %w", err)
	}
	row := Row{
		ID: id, RepositoryID: t.RepoID, ItemID: t.ItemID, Path: t.Path, Hash: token.Hash(secret), Hint: token.Hint(secret), Sealed: sealed,
		CreatedBy: principal.IDOrEmpty(c.Actor.ID),
	}
	ev := s.event(c, t.Repo, audit.EventFileLinkCreated, id, t.Path, map[string]any{"linkId": id, "hint": row.Hint, "path": t.Path})
	if err := s.o.Store.Insert(ctx, row, ev, c.Admin); err != nil {
		return Created{}, err
	}
	l, found, err := s.Get(ctx, t.RepoID, id)
	if err != nil {
		return Created{}, err
	}
	if !found {
		return Created{}, errs.E(errs.Internal, errs.CodeInternal, "filelinks: the new link was not found")
	}
	return Created{Link: l, Secret: secret}, nil
}

// List lists the links of a repository, or of one of its paths, that come after the position (nil: from the first), at most limit.
func (s *Service) List(ctx context.Context, repoID int64, path string, after *Position, limit int) ([]Link, error) {
	if s.o.Store == nil {
		return nil, unavailable()
	}
	return s.o.Store.List(ctx, repoID, path, after, limit)
}

// Count is the number of links of one path of a repository, revoked ones included.
func (s *Service) Count(ctx context.Context, repoID int64, path string) (int64, error) {
	if s.o.Store == nil {
		return 0, unavailable()
	}
	return s.o.Store.Count(ctx, repoID, path)
}

// Get reads one link of a repository; false when the repository has none of the ID.
func (s *Service) Get(ctx context.Context, repoID int64, id string) (Link, bool, error) {
	if s.o.Store == nil {
		return Link{}, false, unavailable()
	}
	if !isID(id) {
		return Link{}, false, nil
	}
	return s.o.Store.Get(ctx, repoID, id)
}

// Reveal opens the secret of a live link of the repository again for its creator (Q-STOR-535, Q-STOR-646); false for a link that is
// revoked or not there. The caller decided that it is the link's creator and may read and deploy to the link's file; c.Admin is the
// rest of the creation's rights, read with the installation's restricted levels as a creation reads them.
func (s *Service) Reveal(ctx context.Context, c Caller, repoID int64, id string) (string, bool, error) {
	if s.o.Store == nil || s.o.Ring == nil {
		return "", false, unavailable()
	}
	if !isID(id) {
		return "", false, nil
	}
	sealed, ok, err := s.o.Store.Sealed(ctx, repoID, id, c.Admin)
	if err != nil || !ok {
		return "", false, err
	}
	raw, err := s.o.Ring.Open(sealedColumn, secrets.Row(id), sealed)
	if err != nil {
		return "", false, fmt.Errorf("filelinks: open the secret of %s: %w", id, err)
	}
	return string(raw), true, nil
}

// Revoke revokes a live link of the repository and records file.link.revoked, journaled; false when the repository has no live link
// of the ID.
func (s *Service) Revoke(ctx context.Context, c Caller, repoID int64, repo qname.Repo, id string) (bool, error) {
	if s.o.Store == nil {
		return false, unavailable()
	}
	if !isID(id) {
		return false, nil
	}
	return s.o.Store.Revoke(ctx, repoID, id, principal.IDOrEmpty(c.Actor.ID), func(path string) audit.Event {
		return RevokedEvent(c.Actor, c.Source, c.Endpoint, repo, path, ReasonRevoked, []string{id})
	})
}

// RevokedEvent is the file.link.revoked of links, with its journal entry: the links' IDs and the reason (R-HA-054). The item store
// records it for the links of the files a removal took; path is the file's when the event is about one file.
func RevokedEvent(actor audit.Actor, source audit.Source, endpoint string, repo qname.Repo, path, reason string, ids []string) audit.Event {
	d := map[string]any{"linkIds": ids, "reason": reason}
	if path != "" {
		d["path"] = path
	}
	subject := audit.Subject{Kind: "link"}
	if len(ids) == 1 {
		subject.ID = ids[0]
	}
	return audit.Event{
		Type: audit.EventFileLinkRevoked, Outcome: audit.Success, Reason: reason, Actor: actor, Source: source, Endpoint: endpoint,
		Subject: subject, Repository: repo.String(), Project: repo.Project, Path: path, Details: mustJSON(d),
		Journal: mustJSON(map[string]any{"linkIds": ids, "reason": reason}),
	}
}

func (s *Service) event(c Caller, repo qname.Repo, typ, id, path string, d map[string]any) audit.Event {
	return audit.Event{
		Type: typ, Outcome: audit.Success, Actor: c.Actor, Source: c.Source, Endpoint: c.Endpoint,
		Subject: audit.Subject{Kind: "link", ID: id}, Repository: repo.String(), Project: repo.Project, Path: path, Details: mustJSON(d),
	}
}

// ResolveLink is the lookup of the link route (R-STOR-113): the link by the SHA-256 of its secret, with the file it opens. An address
// in the failed-credential timeout is refused before the lookup (R-AUTH-038); an unknown link, a revoked one and one whose file is gone
// are token.ErrUnknown, token.ErrRevoked and token.ErrUnknown, each counted as a failed credential of the address.
//
// A link that opened its file on any replica within the marker's window passes a throttled address as a token the replica holds does
// (R-AUTH-038): it is still looked up, so a revoke ends it at its commit; only the throttle's refusal before the lookup is lifted. The
// lookup writes no mark: a link the decision refuses (its creator may no longer read or deploy there) opened nothing, so the route
// marks the link with [Service.Opened] once the decision allowed its file (Q-STOR-542).
func (s *Service) ResolveLink(ctx context.Context, hash [32]byte, req token.Request) (Found, error) {
	if req.Throttle != nil && req.Throttle.Exceeded(ctx) && (s.o.Recent == nil || !s.o.Recent.Seen(ctx, hash[:])) {
		return Found{}, &token.ThrottledError{RetryAfter: req.RetryAfter}
	}
	if s.o.Store == nil {
		return Found{}, unavailable()
	}
	f, ok, err := s.o.Store.BySecret(ctx, hash)
	if err != nil {
		return Found{}, err
	}
	fail := func(err error) (Found, error) {
		if req.Throttle != nil {
			req.Throttle.Count(ctx)
		}
		return Found{}, err
	}
	switch {
	case !ok:
		return fail(token.ErrUnknown)
	case f.Revoked:
		return fail(token.ErrRevoked)
	case f.Path == "":
		return fail(token.ErrUnknown) // the file is gone by a removal that did not revoke (a generated file)
	}
	return f, nil
}

// Opened marks the link of the secret as one that opened its file (R-AUTH-038, Q-STOR-542): the route calls it after the decision
// allowed the link's read of its file, never for a link the decision refused (Q-STOR-542). A mark that cannot be written costs the link
// its pass of a throttled address only.
func (s *Service) Opened(ctx context.Context, secret string) {
	if s.o.Recent == nil {
		return
	}
	hash := token.Hash(secret)
	if err := s.o.Recent.Mark(ctx, hash[:]); err != nil {
		s.o.Log.Debug("link marker not written", "err", err)
	}
}

// Address is the path of a link below the base URL: the route, the secret and the file's own name, escaped as one segment.
func Address(secret, itemPath string) string {
	return Route + secret + "/" + url.PathEscape(path.Base(itemPath))
}

// isID reports whether id reads as a link's ID; any other value names no link.
func isID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}

func unavailable() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The links of files are not available on this replica.", errs.WithRetryAfter(time.Second))
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // maps of strings and string slices always marshal
	}
	return raw
}
