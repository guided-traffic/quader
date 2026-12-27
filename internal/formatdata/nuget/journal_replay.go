package nuget

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"regexp"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of package.published and package.deleted entries of local NuGet repositories after a restore (R-NUGET-033, Q-NUGET-10); the
// listing and the deprecation of a version are in journal_replay_metadata.go.
// The two mirror what the platform does not know: what became of a version number the restored database never held. A version published
// after the backup is lost with it, and the replay reserves its number for the journaled bytes; one published and deleted after it left a
// number that stays refused. The files themselves, with their version rows, follow the platform's journal of files
// (internal/items/journal.go, Q-NUGET-259): the item store moves a deleted package into the trash can again and brings back what the
// source restored from it, and the storage hooks set and clear the tombstone of its number as they did at the source.
//
// The two never decide one number. No entry stores a file or deletes one, so a number whose version the restored database holds, live or
// in the trash can, keeps it through the whole replay: a live version or its `removed` tombstone answers every entry here with nothing.
// For a number it does not hold no entry of the platform finds a file, and only the entries here count.
//
// An entry is a claim: it acts only on a local NuGet repository, only with a complete SHA-512, and never grants anything. The order of
// the entries comes from times that whoever writes an entry chooses, so the end state of a number that is not held must not depend on it
// (Q-NUGET-112): a reservation holds only while every entry names its digest, and an addition or a removal that names other bytes than
// the reservation makes the number `removed`, with a warning that names both digests, so that no entry takes a number from the genuine
// package by coming first.

func init() {
	journal.Register(journal.Handler{
		Domain: "nuget",
		Events: []string{audit.EventPackagePublished, audit.EventPackageDeleted},
		Apply:  replayPackage,
	})
	journal.Register(journal.Handler{Domain: "nuget", Events: []string{audit.EventPackageMetadataChanged}, Apply: replayMetadata})
}

// packageEntry is the entry of both events (journalEntry): the repository, the lower-cased ID, the URL form of the
// version and the hex SHA-512 of the .nupkg.
type packageEntry struct {
	Repository int64  `json:"repository"`
	ID         string `json:"id"`
	Version    string `json:"version"`
	SHA512     string `json:"sha512"`
}

var sha512Hex = regexp.MustCompile(`^[0-9a-f]{128}$`)

// maxEntryText bounds the ID and the version of an entry before they reach a statement.
const maxEntryText = 512

// decodePackage parses an entry and its digest; the last result says why it is no entry the replay can act on, "" for a usable one.
func decodePackage(raw json.RawMessage) (packageEntry, []byte, string) {
	var e packageEntry
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, nil, "the entry is not a package entry"
	}
	sum, why := e.check()
	return e, sum, why
}

// check decodes the digest of an entry and says why the entry is none the replay can act on.
func (e packageEntry) check() ([]byte, string) {
	if e.Repository <= 0 || e.ID == "" || len(e.ID) > maxEntryText || e.Version == "" || len(e.Version) > maxEntryText || !sha512Hex.MatchString(e.SHA512) {
		return nil, "the entry is incomplete"
	}
	sum := make([]byte, hex.DecodedLen(len(e.SHA512)))
	hex.Decode(sum, []byte(e.SHA512)) //nolint:errcheck // sha512Hex admits only hexadecimal digits
	return sum, ""
}

// replayPackage applies one entry.
func replayPackage(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	e, sum, why := decodePackage(o.Entry)
	if why != "" {
		return skipped(res, why), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return res, err
	}
	res.Subject = e.ID + " " + e.Version
	repos, err := qs.BackupNuGetReplayRepository(ctx, e.Repository)
	if err != nil {
		return res, err
	}
	if len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, nil
	}
	res.Subject = repos[0].Ref + " " + res.Subject
	return replayer{ctx: ctx, qs: qs, env: env, e: e, sum: sum, res: res}.apply(o.Event == audit.EventPackagePublished)
}

type replayer struct {
	ctx context.Context
	qs  *q.Queries
	env journal.Env
	e   packageEntry
	sum []byte
	res journal.Result
}

// The kinds of a version number's tombstone; kindNone is no tombstone.
const (
	kindNone     = ""
	kindReserved = "reserved"
	kindRemoved  = "removed"
)

// numberState is what the restored database holds of a version number: the SHA-512 of the live version that has it, nil for none, and its
// tombstone.
type numberState struct {
	Stored []byte
	Kind   string
	Sha512 []byte
}

// step is what the replay does to a version number for one entry.
type step int

const (
	stepNothing step = iota
	stepReserve
	stepRemove
	stepPromote
)

// numberStep decides an entry as a function of the number's state alone. A number that is taken stays as it is: a live version has it, or
// a removal refuses it, whose package the trash can may hold. For any other number, the entries about it end in the same state in
// whatever order they are taken: it stays `reserved` only while every entry names the digest of the reservation, and anything else, a
// removal or a second digest, makes it `removed`, which no entry here leaves (Q-NUGET-112). The warning is true where an entry, an
// addition or a removal, turned a reservation for other bytes into a removal.
func numberStep(published bool, n numberState, sum []byte) (step, bool) {
	switch {
	case n.Stored != nil, n.Kind == kindRemoved:
		return stepNothing, false
	case n.Kind == kindNone && published:
		return stepReserve, false
	case n.Kind == kindNone:
		return stepRemove, false
	case !published:
		return stepPromote, !bytes.Equal(n.Sha512, sum)
	case bytes.Equal(n.Sha512, sum):
		return stepNothing, false
	}
	return stepPromote, true
}

// apply is the table of R-NUGET-033; published says which of the two events the entry is of.
//
//	either    | a live version has the number, with the journaled SHA-512 | nothing (already in effect); its files follow the platform's entries
//	either    | a live version has it, with other bytes                   | nothing (subject unknown)
//	either    | a `removed` tombstone                                     | nothing (already in effect)
//	published | neither version nor tombstone                             | a `reserved` tombstone with the journaled SHA-512 (applied)
//	published | a `reserved` tombstone with the journaled SHA-512         | nothing (already in effect)
//	published | a `reserved` tombstone for other bytes                    | it becomes `removed` (applied, with a warning naming both SHA-512s)
//	deleted   | neither version nor tombstone                             | a `removed` tombstone with the journaled SHA-512 (applied)
//	deleted   | a `reserved` tombstone                                    | it becomes `removed` (applied; with the warning when it names other bytes)
func (r replayer) apply(published bool) (journal.Result, error) {
	n, err := r.number()
	if err != nil {
		return r.res, err
	}
	did, changed := "refused", int64(0)
	st, warn := numberStep(published, n, r.sum)
	switch st {
	case stepReserve:
		did = "reserved"
		changed, err = r.insertTombstone(kindReserved)
	case stepRemove:
		changed, err = r.insertTombstone(kindRemoved)
	case stepPromote:
		changed, err = r.promote()
	}
	switch {
	case err != nil:
		return r.res, err
	case changed > 0:
		if warn {
			r.res.Note = r.disputeNote(n.Sha512)
		}
		r.res.Outcome = journal.Applied
		r.res.Detail, err = json.Marshal(map[string]string{did: r.e.ID + " " + r.e.Version})
	case n.Stored != nil && !bytes.Equal(n.Stored, r.sum):
		r.res.Outcome = journal.SubjectUnknown
	default:
		r.res.Outcome = journal.AlreadyInEffect
	}
	return r.res, err
}

// disputeNote is the warning of an entry that turned a reservation for other bytes into a removal. The replayer prints it as
// it is, so it holds fixed text and hexadecimal digits, never the entry's ID or version.
func (r replayer) disputeNote(reserved []byte) string {
	return "an entry names other bytes than the reservation of its version (SHA-512 " + hex.EncodeToString(reserved) + " and " +
		r.e.SHA512 + "): the number refuses every package"
}

func (r replayer) promote() (int64, error) {
	return r.qs.BackupNuGetPromoteReserved(r.ctx, q.BackupNuGetPromoteReservedParams{
		RepositoryID: r.e.Repository, LowerID: r.e.ID, LowerVersion: r.e.Version, At: stamp(r.env.Now), By: noActor,
	})
}

// number reads what the restored database holds of the entry's number.
func (r replayer) number() (numberState, error) {
	var n numberState
	facts, err := r.qs.NuGetVersionFacts(r.ctx, q.NuGetVersionFactsParams{RepositoryID: r.e.Repository, LowerID: r.e.ID, LowerVersion: r.e.Version})
	if err != nil {
		return n, err
	}
	if len(facts) > 0 {
		n.Stored = facts[0].Sha512
	}
	ts, err := r.qs.NuGetTombstone(r.ctx, q.NuGetTombstoneParams{RepositoryID: r.e.Repository, LowerID: r.e.ID, LowerVersion: r.e.Version})
	if err == nil && len(ts) > 0 {
		n.Kind, n.Sha512 = ts[0].Kind, ts[0].Sha512
	}
	return n, err
}

// insertTombstone writes the tombstone of the entry, with the time of the replay and the system principal of the
// restore (the nil UUID).
func (r replayer) insertTombstone(kind string) (int64, error) {
	return r.qs.BackupNuGetInsertTombstone(r.ctx, q.BackupNuGetInsertTombstoneParams{
		RepositoryID: r.e.Repository, LowerID: r.e.ID, LowerVersion: r.e.Version, Sha512: r.sum,
		At: stamp(r.env.Now), By: noActor, Kind: kind,
	})
}

func skipped(res journal.Result, why string) journal.Result {
	res.Outcome = journal.Skipped
	res.Detail, _ = json.Marshal(map[string]string{"reason": why}) //nolint:errcheck // a map of strings marshals
	return res
}
