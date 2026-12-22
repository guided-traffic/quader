package npm

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/held"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of npm.unpublish and npm.version.restored entries after a restore (R-NPM-047, R-HA-054). The two mirror what the platform
// does not know: the number an unpublish or a move took, which stays taken also where the restored database never held the version, and
// the dist-tags that named it. The files themselves, with their version rows, follow the platform's journal of files
// (internal/items/journal.go, Q-NPM-134): the item store moves an unpublished tarball into the trash can again and brings back what the
// source restored from it. At the source an event of these two is recorded before the file's own in the same transaction, so the replay
// sets or clears the tombstone before the storage hooks of the file run, and they find it as the source's did.
//
// An entry is a claim to be checked against the restored database, not a fact: it acts only on a local npm repository the entry names,
// and where that stores the version, only when the entry names its bytes. It serves nothing by itself and deletes no version.

func init() {
	journal.Register(journal.Handler{Domain: "npm", Events: []string{audit.EventNPMUnpublish}, Apply: replayUnpublish})
	journal.Register(journal.Handler{Domain: "npm", Events: []string{audit.EventNPMVersionRestored}, Apply: replayRestored})
}

// numberEntry is the journal entry of both events: the number, the integrity of its version and, for npm.unpublish, the source of its
// tombstone.
type numberEntry struct {
	RepositoryID int64  `json:"repositoryId"`
	Package      string `json:"package"`
	Version      string `json:"version"`
	Integrity    string `json:"integrity"`
	Source       string `json:"source,omitempty"`
	ActorID      string `json:"actorId"`
}

var uuidText = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// maxEntryText bounds each string of an entry before it reaches a statement: an npm name is at most 214 characters,
// a version a few hundred, an SRI string of a SHA-512 about 100.
const maxEntryText = 512

// noActor is the principal ID a tombstone records when no principal acted: the column is a not-null uuid, and the nil
// UUID is the one value that names nobody.
const noActor = "00000000-0000-0000-0000-000000000000"

// decodeEntry parses an entry; the second result says why it is no entry the replay can act on, "" for a usable one.
func decodeEntry(raw json.RawMessage, unpublish bool) (numberEntry, string) {
	var e numberEntry
	switch {
	case json.Unmarshal(raw, &e) != nil:
		return e, "the entry is not an npm entry"
	case e.RepositoryID <= 0:
		return e, "the entry is incomplete: no repository"
	case e.Package == "" || len(e.Package) > maxEntryText:
		return e, "the entry is incomplete: no package name"
	case e.Version == "" || len(e.Version) > maxEntryText:
		return e, "the entry is incomplete: no version"
	case !strings.HasPrefix(e.Integrity, "sha512-") || len(e.Integrity) > maxEntryText:
		return e, "the entry is incomplete: no integrity"
	case unpublish && e.Source != "unpublish" && e.Source != "move":
		return e, "the entry is incomplete: no source"
	}
	return e, ""
}

// replaying is what both handlers act on: the entry, the queries of the transaction, and what the restored database holds of the number.
type replaying struct {
	numberEntry
	qs  *q.Queries
	now time.Time
	// ref is the repository's qualified name, pkg the package's id, 0 for none.
	ref string
	pkg int64
	holding
}

// holding is what the restored database holds of a number: the integrity of its stored version and of its tombstone, "" for none.
type holding struct{ stored, tombstone string }

// begin checks an entry against the restored database; done says that res is the entry's result already.
func begin(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object, unpublish bool) (r replaying, res journal.Result, done bool, err error) {
	res = journal.Result{ID: o.ID, Event: o.Event}
	e, why := decodeEntry(o.Entry, unpublish)
	if why != "" {
		res.Outcome = journal.Skipped
		res.Detail, err = json.Marshal(map[string]string{"reason": why})
		return r, res, true, err
	}
	res.Subject = e.Package + "@" + e.Version
	qs, err := queries(tx)
	if err != nil {
		return r, res, true, err
	}
	repos, err := qs.BackupNPMReplayRepository(ctx, e.RepositoryID)
	if err != nil || len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return r, res, true, err
	}
	res.Subject = repos[0].Ref + " " + res.Subject
	if in, err := held.Event(ctx, qs, o); err != nil || in {
		res.Outcome = journal.AlreadyInEffect // the number and the tags are as the acts after this one left them (Q-ARCH-1524)
		return r, res, true, err
	}
	r = replaying{numberEntry: e, qs: qs, now: env.Now, ref: repos[0].Ref}
	return r, res, false, r.read(ctx)
}

// read takes the package's lock and reads what the database holds of the number.
func (r *replaying) read(ctx context.Context) error {
	pkgs, err := r.qs.LockPackage(ctx, q.LockPackageParams{RepoID: r.RepositoryID, Name: r.Package})
	if err != nil {
		return err
	}
	if len(pkgs) > 0 {
		r.pkg = pkgs[0].ID
		stored, err := r.qs.BackupNPMStoredVersion(ctx, q.BackupNPMStoredVersionParams{PackageID: r.pkg, Version: r.Version})
		if err != nil {
			return err
		}
		if len(stored) > 0 {
			r.stored = stored[0]
		}
	}
	tomb, err := r.qs.BackupNPMTombstone(ctx, q.BackupNPMTombstoneParams{RepoID: r.RepositoryID, Name: r.Package, Version: r.Version})
	if err == nil && len(tomb) > 0 {
		r.tombstone = tomb[0]
	}
	return err
}

// applied completes the result of an entry that changed something; did names what.
func (r *replaying) applied(res journal.Result, did string) (journal.Result, error) {
	var err error
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{did: "true", "repository": r.ref, "package": r.Package, "version": r.Version, "integrity": r.Integrity})
	return res, err
}

// unpublished is what the replay of npm.unpublish does with the number: a tombstone that exists stays, a version stored with other bytes
// than the entry names is another one, and any other number is taken.
func (h holding) unpublished(integrity string) journal.Outcome {
	switch {
	case h.tombstone != "":
		return journal.AlreadyInEffect
	case h.stored != "" && h.stored != integrity:
		return journal.SubjectUnknown
	}
	return journal.Applied
}

// restored is what the replay of npm.version.restored does with the number: only the tombstone of the restored bytes goes.
func (h holding) restored(integrity string) journal.Outcome {
	switch {
	case h.tombstone == "":
		return journal.AlreadyInEffect
	case h.tombstone != integrity:
		return journal.SubjectUnknown
	}
	return journal.Applied
}

// replayUnpublish applies one npm.unpublish entry: the number is taken, and the dist-tags leave a stored version by the rule of
// R-NPM-016. The version's files go by the platform's entry after it.
func replayUnpublish(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	r, res, done, err := begin(ctx, tx, env, o, true)
	if err != nil || done {
		return res, err
	}
	if res.Outcome = r.unpublished(r.Integrity); res.Outcome != journal.Applied {
		return res, nil
	}
	by := r.ActorID
	if !uuidText.MatchString(by) {
		by = noActor
	}
	if _, err := r.qs.BackupNPMInsertTombstone(ctx, q.BackupNPMInsertTombstoneParams{
		RepoID: r.RepositoryID, Name: r.Package, Version: r.Version, Integrity: r.Integrity, Source: r.Source, At: stamp(o.At), By: by,
	}); err != nil {
		return res, err
	}
	if r.stored != "" {
		err := r.retag(ctx, func(tags map[string]string, live []string) map[string]string {
			return semver.TagsAfterRemoval(tags, r.Version, live)
		})
		if err != nil {
			return res, err
		}
	}
	return r.applied(res, "taken")
}

// replayRestored applies one npm.version.restored entry: the tombstone of the restored bytes goes, so the number is as free or as used as
// the platform's entry after it leaves it. Where the version is stored live and only the tombstone withheld it, the package gets a latest
// tag if it has none, as the restore gave it one.
func replayRestored(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	r, res, done, err := begin(ctx, tx, env, o, false)
	if err != nil || done {
		return res, err
	}
	if res.Outcome = r.restored(r.Integrity); res.Outcome != journal.Applied {
		return res, nil
	}
	if err := r.qs.BackupNPMDeleteTombstone(ctx, q.BackupNPMDeleteTombstoneParams{
		RepoID: r.RepositoryID, Name: r.Package, Version: r.Version, Integrity: r.Integrity,
	}); err != nil {
		return res, err
	}
	if r.stored != "" {
		err := r.retag(ctx, func(tags map[string]string, live []string) map[string]string {
			if best, ok := semver.Highest(live); ok && tags["latest"] == "" {
				tags["latest"] = best
			}
			return tags
		})
		if err != nil {
			return res, err
		}
	}
	return r.applied(res, "freed")
}

// retag stores what change makes of the package's dist-tags and of the versions its document holds now, and raises its revision.
func (r *replaying) retag(ctx context.Context, change func(tags map[string]string, live []string) map[string]string) error {
	vs, err := r.qs.NPMLiveVersions(ctx, r.pkg)
	if err != nil {
		return err
	}
	live := make([]string, len(vs))
	for i, v := range vs {
		live[i] = v.Version
	}
	raw, err := r.qs.NPMReadTags(ctx, r.pkg)
	if err != nil {
		return err
	}
	tags := map[string]string{}
	if len(raw) > 0 {
		if tags, err = parseTags(raw[0]); err != nil {
			return err
		}
	}
	if err := setTags(ctx, r.qs, r.pkg, change(tags, live), r.now); err != nil {
		return err
	}
	_, err = r.qs.BumpPackageRevision(ctx, r.pkg)
	return err
}
