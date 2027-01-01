package repokeys

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/secrets"
)

// keyLead is how far before the database's time a generated key's creation time lies, so that every signature Quader makes with it
// is later than the key on every client whose clock trails the database by less than that (R-DEB-015, Q-DEB-30, R-RPM-007).
const keyLead = time.Hour

// Options configure [New].
type Options struct {
	// DB runs the custody's transactions.
	DB meta.Runner
	// Ring seals and opens the private keys (R-ARCH-021). A process that never signs or creates a key (the restore) may leave it nil;
	// an operation that needs it answers an internal error.
	Ring *secrets.KeyRing
	// Recorder records the events of the key changes in their transactions.
	Recorder audit.Recorder
	// Source gives the source of an audit event for the request in ctx; nil gives none.
	Source func(ctx context.Context) audit.Source
	// Actor gives the actor of the request in ctx; nil names the actor by the id the operation was given.
	Actor func(ctx context.Context) audit.Actor
}

// Custody holds the signing keys of the repositories (R-REPO-080).
type Custody struct {
	o Options
	// rowsOf is the store of a transaction: pgRowsOf, or a map in the unit tests.
	rowsOf func(tx meta.Tx) (rowStore, error)
}

// last is the custody the creation hooks of the composition root follow (Q-REPO-273): the one handed to Follow last.
var last atomic.Pointer[Custody]

// New creates the custody. It changes nothing of the process: the creation hooks follow it only once it is handed to Follow.
func New(o Options) (*Custody, error) {
	if o.DB == nil || o.Recorder == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "repokeys: the custody needs a database and an audit recorder")
	}
	return &Custody{o: o, rowsOf: pgRowsOf}, nil
}

// Follow makes c the custody the creation hooks of the process follow: a replica's, or a restore's, which composes the formats' bindings.
// A custody built for one task of its own (the data ports `quader migrate` drops a remote's documents with) is never followed.
func Follow(c *Custody) { last.Store(c) }

// Last returns the custody handed to Follow last in the process, nil before the first.
func Last() *Custody { return last.Load() }

func (c *Custody) inTx(ctx context.Context, fn func(tx meta.Tx, rs rowStore) error) error {
	return c.o.DB.InTx(ctx, func(tx meta.Tx) error {
		rs, err := c.rowsOf(tx)
		if err != nil {
			return err
		}
		return fn(tx, rs)
	})
}

func (c *Custody) ring() (*secrets.KeyRing, error) {
	if c.o.Ring == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "repokeys: the signing keys need the stored-secret key ring")
	}
	return c.o.Ring, nil
}

// lookup reads the repository of an operation: 404 for an unknown id, 422 not_applicable for one that has no keys (a remote of a format
// that does not declare Remotes, a format that declares none).
func lookup(ctx context.Context, rs rowStore, repoID int64, lock bool) (repoRef, Format, error) {
	repo, ok, err := rs.repo(ctx, repoID, lock)
	if err != nil {
		return repoRef{}, Format{}, err
	}
	if !ok {
		return repoRef{}, Format{}, errs.E(errs.NotFound, errs.CodeNotFound, "The repository does not exist.")
	}
	f, keyed := repo.keyed()
	if !keyed {
		return repoRef{}, Format{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable, "Only a local or virtual repository of a format that "+
			"signs its index has signing keys, and a remote one only where its format signs what a remote serves; "+repo.Ref+" is a "+
			repo.Class+" "+repo.Format+" repository (R-REPO-080).")
	}
	return repo, f, nil
}

// OnCreated is the creation hook of every format that declares keys (Q-REPO-273): in the transaction that creates a local or virtual
// repository, or a remote one of a format that declares Remotes, it generates the primary key, then runs the format's own hook. The
// transaction is the creation's, so this key, unlike a next one (CreateNext), is made while it is open, in the place ctx carries from before
// it ([ReservePlace]). ref is "<project>/<key>", the user ID's suffix; any other remote gets nothing.
func (c *Custody) OnCreated(ctx context.Context, tx meta.Tx, repoID int64, ref, class string) error {
	rs, err := c.rowsOf(tx)
	if err != nil {
		return err
	}
	if class == "remote" {
		repo, ok, err := rs.repo(ctx, repoID, false)
		if err != nil {
			return err
		}
		if f, declared := Declared(repo.Format); !ok || !declared || !f.hasKeys(class) {
			return nil
		}
	}
	repo, f, err := lookup(ctx, rs, repoID, false)
	if err != nil {
		return err
	}
	if ref != "" {
		repo.Ref = ref
	}
	return c.first(ctx, tx, rs, repo, f)
}

// OnSwitchedOn gives a repository that is switched on its first key, in the transaction that switches it on, when it never had one
// (Q-REPO-249560): `quader migrate` creates the presets of the project upstream without the key ring, switched off. ctx carries the place
// of the key, as for OnCreated. One that holds a key in any state gets none: a key the replay of a restore withheld waits for the decision of
// whoever manages the repository. The row lock makes one of two writers the first; the other finds its key. A repository without keys gets
// nothing.
func (c *Custody) OnSwitchedOn(ctx context.Context, tx meta.Tx, repoID int64) error {
	rs, err := c.rowsOf(tx)
	if err != nil {
		return err
	}
	repo, ok, err := rs.repo(ctx, repoID, true)
	if err != nil || !ok {
		return err
	}
	f, keyed := repo.keyed()
	if !keyed {
		return nil
	}
	ks, err := rs.keys(ctx, repoID, true)
	if err != nil || len(ks) > 0 {
		return err
	}
	return c.first(ctx, tx, rs, repo, f)
}

// first generates and stores the primary key of a repository that has none, records it and runs the format's own step after it.
func (c *Custody) first(ctx context.Context, tx meta.Tx, rs rowStore, repo repoRef, f Format) error {
	now, err := rs.now(ctx)
	if err != nil {
		return err
	}
	m, err := generateFirst(ctx, f.Kind, ownerOf(repo.Ref), now)
	if err != nil {
		return err
	}
	actor := c.actorID(ctx)
	if err := c.insert(ctx, rs, repo, f.Kind, m, StatePrimary, OriginGenerated, actor); err != nil {
		return err
	}
	if err := c.record(ctx, tx, repo, f.Kind, audit.EventRepoSigningKeyCreated, actor,
		map[string]any{"fingerprint": m.Fingerprint, "state": StatePrimary, "origin": OriginGenerated}, nil); err != nil {
		return err
	}
	if f.Created != nil {
		return f.Created(ctx, tx, repo.ID, repo.Class)
	}
	return nil
}

// generate makes a next key at the database's time now: created an hour before it. Behind a kind's gate it waits for a place, with no
// transaction open, and a caller whose context ends meanwhile gets that context's cause and no key.
func generate(ctx context.Context, k Kind, owner Owner, now time.Time) (Material, error) {
	if g, ok := k.(gated); ok {
		places := g.gate()
		if err := takePlace(ctx, places); err != nil {
			return Material{}, err
		}
		defer func() { <-places }()
	}
	return k.Generate(owner, now.Add(-keyLead), now)
}

// generateFirst makes the first key of a repository in the transaction that creates it, in the place the creation reserved before the
// transaction opened ([ReservePlace]). It waits for none here, where the transaction holds locks: a creation without one fails.
func generateFirst(ctx context.Context, k Kind, owner Owner, now time.Time) (Material, error) {
	if g, ok := k.(gated); ok && !holdsPlace(ctx, g.gate()) {
		return Material{}, errNoPlace
	}
	if ctx.Err() != nil {
		return Material{}, context.Cause(ctx)
	}
	return k.Generate(owner, now.Add(-keyLead), now)
}

// ownerOf reads the owner of a key from "<project>/<key>".
func ownerOf(ref string) Owner {
	project, key, _ := strings.Cut(ref, "/")
	return Owner{Project: project, Key: key}
}

// insert seals the secret key under the row it will occupy and stores the key. The row's id is made here because the sealed value is
// bound to it (R-ARCH-021).
func (c *Custody) insert(ctx context.Context, rs rowStore, repo repoRef, k Kind, m Material, state, origin, by string) error {
	defer clear(m.Secret)
	ring, err := c.ring()
	if err != nil {
		return err
	}
	id := uuid.NewString()
	sealed, err := ring.Seal(SealedColumn, secrets.Row(id), m.Secret)
	if err != nil {
		return fmt.Errorf("repokeys: seal the secret key: %w", err)
	}
	return rs.insert(ctx, newRow{
		ID: id, RepoID: repo.ID, Format: repo.Format, Kind: k.Name(), State: state, Origin: origin, Sealed: sealed, By: uuidOrEmpty(by), Material: m,
	})
}

// Listing is the keys of a repository with what its format declares.
type Listing struct {
	Format   string
	Kind     string
	Rotation Rotation
	// Keys are every key in every state, newest first.
	Keys []Key
}

func listing(repo repoRef, f Format, ks keySet) Listing {
	out := Listing{Format: repo.Format, Kind: f.Kind.Name(), Rotation: f.Rotation, Keys: slices.Clone([]Key(ks))}
	slices.Reverse(out.Keys)
	return out
}

// List reads the keys of a repository in every state, newest first, with its format's kind and rotation (R-API-089).
func (c *Custody) List(ctx context.Context, repoID int64) (Listing, error) {
	var out Listing
	err := c.inTx(ctx, func(_ meta.Tx, rs rowStore) error {
		repo, f, err := lookup(ctx, rs, repoID, false)
		if err != nil {
			return err
		}
		ks, err := rs.keys(ctx, repoID, false)
		if err != nil {
			return err
		}
		out = listing(repo, f, ks)
		return nil
	})
	return out, err
}

// PublicBlock returns what a client fetches (signing-key.asc, R-DEB-018, R-RPM-006): the primary and, while one exists, the next key in
// one block of the kind, with the SHA-256 that is its ETag. A repository without a primary or next key answers an empty block.
func (c *Custody) PublicBlock(ctx context.Context, repoID int64) ([]byte, [32]byte, error) {
	var block []byte
	err := c.inTx(ctx, func(_ meta.Tx, rs rowStore) error {
		block = nil
		_, f, err := lookup(ctx, rs, repoID, false)
		if err != nil {
			return err
		}
		ks, err := rs.keys(ctx, repoID, false)
		if err != nil {
			return err
		}
		var publics []string
		for _, k := range ks.served() {
			publics = append(publics, k.PublicKey)
		}
		if len(publics) == 0 {
			return nil
		}
		if block, err = f.Kind.PublicBlock(publics); err != nil {
			return errs.E(errs.Internal, errs.CodeInternal, "A stored public key cannot be read.", errs.WithCause(err))
		}
		return nil
	})
	if err != nil {
		return nil, [32]byte{}, err
	}
	return block, sha256.Sum256(block), nil
}

// Signers returns the keys that sign an index of the repository, the primary first, with their private keys opened, as the format's
// rotation says: the primary alone (announce), the primary and the next key (co-sign). A repository without a primary key returns none,
// the build's failure no_signing_key. The caller uses each secret for one signing call and drops it.
func (c *Custody) Signers(ctx context.Context, repoID int64) ([]SigningKey, error) {
	ring, err := c.ring()
	if err != nil {
		return nil, err
	}
	var out []SigningKey
	err = c.inTx(ctx, func(_ meta.Tx, rs rowStore) error {
		out = nil
		_, f, err := lookup(ctx, rs, repoID, false)
		if err != nil {
			return err
		}
		ks, err := rs.keys(ctx, repoID, false)
		if err != nil {
			return err
		}
		signers := ks.signers(f.Rotation)
		if len(signers) == 0 {
			return nil
		}
		sealed, err := rs.sealed(ctx, repoID)
		if err != nil {
			return err
		}
		for _, k := range signers {
			i := slices.IndexFunc(sealed, func(s sealedRow) bool { return s.ID == k.ID })
			if i < 0 {
				continue
			}
			secret, err := ring.Open(SealedColumn, secrets.Row(sealed[i].ID), sealed[i].Sealed)
			if err != nil {
				// The error names the key ring problem, not the key.
				return errs.E(errs.Internal, errs.CodeInternal, "A signing key cannot be opened with the key ring.", errs.WithCause(err))
			}
			out = append(out, SigningKey{Key: k, Secret: secret})
		}
		return nil
	})
	return out, err
}

// NewKey is a key to add as the next key: generated by Quader, or imported.
type NewKey struct {
	RepoID int64
	// Generate asks for a key generated by Quader; otherwise Armored is imported.
	Generate bool
	// Armored is the private key to import; Passphrase unlocks it, used once and never stored.
	Armored    []byte
	Passphrase []byte
	Actor      string
}

// nextMaterial generates or imports the key of a request before the transaction that stores it: making a key and opening a protected one
// take processor time, and no row lock or connection is held while they run (Q-REPO-61160). The repository, the time and, for a key to
// generate, the state of the keys are read in a transaction of their own, without a lock; CreateNext checks the state again under the
// lock. A request that has ended gets no key. The caller clears the secret.
func (c *Custody) nextMaterial(ctx context.Context, in NewKey) (Material, error) {
	var (
		kind  Kind
		owner Owner
		now   time.Time
	)
	if err := c.inTx(ctx, func(_ meta.Tx, rs rowStore) error {
		repo, f, err := lookup(ctx, rs, in.RepoID, false)
		if err != nil {
			return err
		}
		if in.Generate {
			ks, err := rs.keys(ctx, in.RepoID, false)
			if err != nil {
				return err
			}
			if err := ks.checkCreateNext(); err != nil {
				return err
			}
		}
		kind, owner = f.Kind, ownerOf(repo.Ref)
		now, err = rs.now(ctx)
		return err
	}); err != nil {
		return Material{}, err
	}
	if err := ctx.Err(); err != nil {
		return Material{}, err
	}
	var m Material
	var err error
	if in.Generate {
		m, err = generate(ctx, kind, owner, now)
	} else {
		m, err = kind.Import(owner, in.Armored, in.Passphrase, now)
	}
	if errors.Is(err, ErrRefused) {
		return Material{}, errs.E(errs.Unprocessable, errs.CodeSigningKeyUnsupported, "The signing key is refused: "+err.Error(), errs.WithCause(err))
	}
	if err != nil {
		return Material{}, err
	}
	if err := ctx.Err(); err != nil {
		clear(m.Secret)
		return Material{}, err
	}
	return m, nil
}

// CreateNext adds the next key, generated or imported (R-REPO-080). A repository has at most one: a second answers 409
// signing_key_state. An imported key the kind refuses answers 422 signing_key_unsupported; a fingerprint any repository holds in any
// state answers 409 signing_key_known, so a retired or withheld key cannot come back by import (Q-DEB-31).
func (c *Custody) CreateNext(ctx context.Context, in NewKey) (Key, error) {
	made, err := c.nextMaterial(ctx, in)
	if err != nil {
		return Key{}, err
	}
	defer clear(made.Secret)
	origin := OriginImported
	if in.Generate {
		origin = OriginGenerated
	}
	var out Key
	err = c.inTx(ctx, func(tx meta.Tx, rs rowStore) error {
		repo, f, err := lookup(ctx, rs, in.RepoID, true)
		if err != nil {
			return err
		}
		ks, err := rs.keys(ctx, in.RepoID, true)
		if err != nil {
			return err
		}
		if err := ks.checkCreateNext(); err != nil {
			return err
		}
		known, err := rs.known(ctx, made.Fingerprint)
		if err != nil {
			return err
		}
		if known {
			return errs.E(errs.Conflict, errs.CodeSigningKeyKnown, "This key is known to Quader already, in this or another repository.")
		}
		// The insert clears the secret it seals; an attempt the runner repeats seals the same key again.
		m := made
		m.Secret = slices.Clone(made.Secret)
		if err := c.insert(ctx, rs, repo, f.Kind, m, StateNext, origin, in.Actor); err != nil {
			if uniqueViolation(err) {
				return stateError("The key is known already, or the repository's keys changed meanwhile: try again (R-REPO-080).")
			}
			return err
		}
		if err := f.changed(ctx, tx, in.RepoID); err != nil {
			return err
		}
		if err := c.record(ctx, tx, repo, f.Kind, audit.EventRepoSigningKeyCreated, in.Actor,
			map[string]any{"fingerprint": m.Fingerprint, "state": StateNext, "origin": origin}, nil); err != nil {
			return err
		}
		after, err := rs.keys(ctx, in.RepoID, false)
		if err != nil {
			return err
		}
		out, _ = after.byFingerprint(m.Fingerprint)
		return nil
	})
	return out, err
}

// Promote makes the next key primary and retires the old primary: it stops signing, leaves the public block and its private key is
// erased. It writes repository.signing_key.promoted with the journal entry a restore's replay applies. A repository without a primary
// key (after a replay) promotes its next key and retires nobody (Q-DEB-74). It answers the keys after the promotion.
func (c *Custody) Promote(ctx context.Context, repoID int64, actor string) (Listing, error) {
	var out Listing
	err := c.inTx(ctx, func(tx meta.Tx, rs rowStore) error {
		repo, f, err := lookup(ctx, rs, repoID, true)
		if err != nil {
			return err
		}
		ks, err := rs.keys(ctx, repoID, true)
		if err != nil {
			return err
		}
		next, old, err := ks.planPromote()
		if err != nil {
			return err
		}
		details := map[string]any{"newFingerprint": next.Fingerprint}
		entry := map[string]any{"newFingerprint": next.Fingerprint}
		if old != nil {
			if err := rs.retire(ctx, old.ID, uuidOrEmpty(actor)); err != nil {
				return err
			}
			details["oldFingerprint"], entry["oldFingerprint"] = old.Fingerprint, old.Fingerprint
		}
		if err := rs.setState(ctx, next.ID, StatePrimary, uuidOrEmpty(actor)); err != nil {
			return err
		}
		if err := f.changed(ctx, tx, repoID); err != nil {
			return err
		}
		if err := c.record(ctx, tx, repo, f.Kind, audit.EventRepoSigningKeyPromoted, actor, details, entry); err != nil {
			return err
		}
		after, err := rs.keys(ctx, repoID, false)
		if err != nil {
			return err
		}
		out = listing(repo, f, after)
		return nil
	})
	return out, err
}

// Retire erases the private key of the next key before a promotion, or confirms the retirement of a key the replay withheld, and writes
// repository.signing_key.retired with its journal entry. The primary and a retired key answer 409 signing_key_state.
func (c *Custody) Retire(ctx context.Context, repoID int64, fingerprint, actor string) error {
	return c.inTx(ctx, func(tx meta.Tx, rs rowStore) error {
		repo, f, err := lookup(ctx, rs, repoID, true)
		if err != nil {
			return err
		}
		ks, err := rs.keys(ctx, repoID, true)
		if err != nil {
			return err
		}
		k, err := ks.planRetire(fingerprint)
		if err != nil {
			return err
		}
		if err := rs.retire(ctx, k.ID, uuidOrEmpty(actor)); err != nil {
			return err
		}
		// A withheld key signed nothing and was not served, so confirming its retirement changes no index; the next key did.
		if k.State == StateNext {
			if err := f.changed(ctx, tx, repoID); err != nil {
				return err
			}
		}
		return c.record(ctx, tx, repo, f.Kind, audit.EventRepoSigningKeyRetired, actor,
			map[string]any{"fingerprint": fingerprint}, map[string]any{"fingerprint": fingerprint})
	})
}

// Reinstate returns a withheld key: to primary when the repository has none, else to next when it has none, else it answers 409
// signing_key_state. It writes repository.signing_key.reinstated.
func (c *Custody) Reinstate(ctx context.Context, repoID int64, fingerprint, actor string) (Key, error) {
	var out Key
	err := c.inTx(ctx, func(tx meta.Tx, rs rowStore) error {
		repo, f, err := lookup(ctx, rs, repoID, true)
		if err != nil {
			return err
		}
		ks, err := rs.keys(ctx, repoID, true)
		if err != nil {
			return err
		}
		k, to, err := ks.planReinstate(fingerprint)
		if err != nil {
			return err
		}
		if err := rs.setState(ctx, k.ID, to, uuidOrEmpty(actor)); err != nil {
			return err
		}
		if err := f.changed(ctx, tx, repoID); err != nil {
			return err
		}
		if err := c.record(ctx, tx, repo, f.Kind, audit.EventRepoSigningKeyReinstated, actor,
			map[string]any{"fingerprint": fingerprint, "state": to}, nil); err != nil {
			return err
		}
		after, err := rs.keys(ctx, repoID, false)
		if err != nil {
			return err
		}
		out, _ = after.byFingerprint(fingerprint)
		return nil
	})
	return out, err
}

// uniqueViolation reports whether err is the violation of a unique index of the keys: two requests imported one key at once, or changed
// one repository's keys at once, which the row lock should have prevented. Neither loser is an internal error.
func uniqueViolation(err error) bool { return postgres.IsState(err, "23505") }

// uuidOrEmpty keeps an actor id for a uuid column: the empty string is no actor, anything that is no uuid is none as well.
func uuidOrEmpty(id string) string {
	if _, err := uuid.Parse(id); err != nil {
		return ""
	}
	return id
}

// actorID is the id of the request's actor, "" outside a request.
func (c *Custody) actorID(ctx context.Context) string {
	if c.o.Actor == nil {
		return ""
	}
	return c.o.Actor(ctx).ID
}

func (c *Custody) actor(ctx context.Context, id string) audit.Actor {
	if c.o.Actor != nil {
		if a := c.o.Actor(ctx); a.Kind != "" && (id == "" || a.ID == id) {
			return a
		}
	}
	if id == "" {
		return audit.Actor{Kind: "anonymous"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

// record writes an event of a key change in its transaction, with the format, the kind and, for a journaled event, the entry the replay
// applies: the repository, the fingerprints and the actor, never key material.
func (c *Custody) record(ctx context.Context, tx meta.Tx, repo repoRef, k Kind, typ, actorID string, details, journalEntry map[string]any) error {
	details["format"], details["kind"] = repo.Format, k.Name()
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	ev := audit.Event{
		Type: typ, Outcome: audit.Success, Actor: c.actor(ctx, actorID),
		Subject: audit.Subject{Kind: "repository", ID: fmt.Sprint(repo.ID), Name: repo.Ref}, Repository: repo.Ref, Project: repo.Project, Details: raw,
	}
	if c.o.Source != nil {
		ev.Source = c.o.Source(ctx)
	}
	if journalEntry != nil {
		journalEntry["repositoryId"] = repo.ID
		journalEntry["actorId"] = uuidOrEmpty(actorID)
		if ev.Journal, err = json.Marshal(journalEntry); err != nil {
			return err
		}
	}
	return c.o.Recorder.RecordTx(ctx, tx, ev)
}
