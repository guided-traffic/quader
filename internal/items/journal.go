package items

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The platform's journal of a removal and a restore (storage.md R-STOR-022, R-STOR-023, Q-STOR-792; ha-and-helm.md R-HA-054). A person's
// removal, or a person's rule's, of files of a local repository is journaled once by the item store, whatever the format: the files it
// takes ride as the entry of artifact.deleted, the content a person's overwrite replaced as the entry of the overwrite's own event
// (artifact.deployed, artifact.copied or artifact.moved, Q-STOR-800), a move's removal of its sources beside it on artifact.moved
// (Q-STOR-801), and the files a restore from the trash brings back as the entry of artifact.restored, all shared event types whose entry
// is optional. A format that journals with events of its own states it (formats.Descriptor.RemovalJournal) and the item store writes
// nothing for it.
//
// The replay after a restore of a backup or a database runs the entries through the removal path of the running system: a removal's entry
// moves the files the restored database holds live with the entry's digests into the trash, in an operation that stands for the journaled
// deletion (trash_operations.replay_of), and the storage hooks of the format take its versions and side rows with them as they did for the
// person's removal. A restore's entry lifts only what an operation of its deletion holds, through the restore path with the format's
// restore hook. The replay deletes nothing: what it withholds lies in the trash can, where an administrator sees and restores it, until
// the retention ends it as it ends every deletion (Q-STOR-760).

// The bounds of one entry. A removal's batch is cut into entries between two versions, never inside one, so that the replay hands a
// format's storage hook a version's files together, as the removal did (Q-STOR-800): an entry closes at the end of the first version
// that reaches journalFiles files or about journalBytes of paths. Only a version beyond maxEntryFiles or maxEntryBytes is cut inside,
// into parts that name each other (Q-STOR-805), which the replay withholds together; the parts' sums take at most maxParts × 67 bytes
// beside the paths, so an entry stays below the audit writer's limit of 1 MiB.
const (
	journalFiles  = 1000
	journalBytes  = 256 << 10
	maxEntryFiles = 10000
	maxEntryBytes = 960 << 10
	maxParts      = 800
	maxEntryPath  = 1024 // a canonical path's bound (R-STOR-003), applied to an entry before it reaches a statement
	entryFileSize = 88   // what a file adds to an entry besides its path: the digest and the JSON around both
)

// entryBounds are the bounds a cut applies; a test lowers them.
type entryBounds struct{ files, bytes, maxFiles, maxBytes int }

var defaultBounds = entryBounds{files: journalFiles, bytes: journalBytes, maxFiles: maxEntryFiles, maxBytes: maxEntryBytes}

// FilesEntry is the journal entry of a removal's, an overwrite's or a restore's files (Q-STOR-792, Q-STOR-800): the repository by its
// id, the trash operation of the deletion or the overwrite ("" for one that took the files for good), the principal, and each file with
// its digest: for an overwrite, the digest of the content it replaced.
type FilesEntry struct {
	Repository int64       `json:"repository"`
	Operation  string      `json:"operation,omitempty"`
	ActorID    string      `json:"actorId,omitempty"`
	Files      []EntryFile `json:"files"`
	Part       *EntryPart  `json:"part,omitempty"`
}

// EntryPart is the place of an entry among the parts a version too large for one entry was cut into (Q-STOR-805): I from 1, and Sums,
// the SHA-256 of each part's files in order ([filesSum]), which every part carries. A part is checked against its own sum, and the sums
// with the repository, the operation and the principal key the group, so a part that names other files joins no genuine group.
type EntryPart struct {
	I    int      `json:"i"`
	Sums []string `json:"sums"`
}

// EntryFile is one file of a [FilesEntry].
type EntryFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// journals decides whether a removal or an overwrite that asked for the trash, or did not, writes the journal's entries: a person's or a
// person's rule's (the ones that ask for the trash, Q-STOR-745, Q-STOR-746) in a local repository of a format that keeps no journal of
// its own. It is decided whether the trash can is enabled or not: a removal for good is withheld by the replay as one into the trash.
func (s *Store) journals(repo RepoRef, asked bool) bool {
	if !asked || repo.Class != string(repository.Local) {
		return false
	}
	return s.ownJrnl == nil || !s.ownJrnl(repo.Format)
}

// removalEntries returns, for each file a removal's batch took, the journal entry its artifact.deleted carries: the last file of each
// entry's slice carries the entry, every other file none.
func (s *Store) removalEntries(w who, repo RepoRef, removed []q.DeleteItemsByIDRow) ([]json.RawMessage, error) {
	files := make([]entryFile, len(removed))
	for i, r := range removed {
		files[i] = entryFile{EntryFile: EntryFile{Path: r.Path, SHA256: hex.EncodeToString(r.BlobSha256)}, version: r.VersionID}
	}
	op := ""
	if w.trash.on() {
		op = w.trash.id
	}
	return cutEntries(w.journal, FilesEntry{Repository: repo.ID, Operation: op, ActorID: actorID(w.actor)}, files)
}

// restoreEntries is removalEntries for the files a restore brought back: a restore names the deletion its files came from.
func (s *Store) restoreEntries(spec RestoreSpec, u TrashUnit, back []q.UntrashItemsRow) ([]json.RawMessage, error) {
	files := make([]entryFile, len(back))
	for i, r := range back {
		files[i] = entryFile{EntryFile: EntryFile{Path: r.Path, SHA256: hex.EncodeToString(r.BlobSha256)}, version: r.VersionID}
	}
	on := !spec.replay && s.journals(u.Repo, true)
	return cutEntries(on, FilesEntry{Repository: u.Repo.ID, Operation: u.Operation, ActorID: actorID(spec.Actor)}, files)
}

// overwriteEntry is the journal entry of a person's overwrite (Q-STOR-800): the content it replaced at the path, and the trash operation
// that keeps it ("" with the trash can off). The overwrite's own event carries it (artifact.deployed, artifact.copied, a move's
// artifact.moved as the Replaced of its MoveEntry), and the replay withholds the replaced content as it withholds a removal's file. nil when the overwrite is not journaled.
func (s *Store) overwriteEntry(repo RepoRef, asked bool, op, path string, replaced []byte, actor audit.Actor) (json.RawMessage, error) {
	if !s.journals(repo, asked) || len(replaced) == 0 {
		return nil, nil
	}
	return json.Marshal(FilesEntry{Repository: repo.ID, Operation: op, ActorID: actorID(actor), Files: []EntryFile{{Path: path, SHA256: hex.EncodeToString(replaced)}}})
}

// MoveEntry is the journal entry of a moved file's artifact.moved (Q-STOR-801): Removed is the entry of the source's removal, a
// FilesEntry of the source's repository on the last moved file of each version's slice, as a removal's; Replaced is the entry of the
// target's overwrite on the file's own event (Q-STOR-800). One event carries both, since a move over other content needs both for one
// file; either may be absent.
type MoveEntry struct {
	Removed  json.RawMessage `json:"removed,omitempty"`
	Replaced json.RawMessage `json:"replaced,omitempty"`
}

// moveEntry is the entry of a moved file's artifact.moved: nil when neither the source's removal nor the target's overwrite is journaled
// on the file.
func moveEntry(removed, replaced json.RawMessage) (json.RawMessage, error) {
	if removed == nil && replaced == nil {
		return nil, nil
	}
	return json.Marshal(MoveEntry{Removed: removed, Replaced: replaced})
}

// entryFile is a file of an entry with the version it belongs to (0 for none), which the cut keeps together.
type entryFile struct {
	EntryFile
	version int64
}

// cutEntries cuts files into entries of base and places each on its last file; off places none. The files of a version go together: they
// are grouped by version in the order each version first appears, and a cut falls only between two versions (a file of no version is a
// version of its own), so an entry holds whole versions; only a version that alone passes maxEntryFiles or maxEntryBytes is cut inside,
// and the entries it spans are the parts of one group (Q-STOR-805), the last of them closing at the version's end.
func cutEntries(on bool, base FilesEntry, files []entryFile) ([]json.RawMessage, error) {
	return cutWithin(defaultBounds, on, base, files)
}

// cutWithin is cutEntries with the bounds given.
func cutWithin(b entryBounds, on bool, base FilesEntry, files []entryFile) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, len(files))
	if !on {
		return out, nil
	}
	type cut struct {
		files   []EntryFile
		carrier int
		group   int // the group of a version cut inside, -1 for an entry that stands alone
	}
	var cuts []cut
	order := byVersion(files)
	var cur []EntryFile
	size, group, groups := 0, -1, 0
	flush := func(carrier int) {
		cuts = append(cuts, cut{files: cur, carrier: carrier, group: group})
		cur, size = nil, 0
	}
	for k, i := range order {
		f := files[i]
		if len(cur) > 0 && (len(cur)+1 > b.maxFiles || size+len(f.Path)+entryFileSize > b.maxBytes) {
			if group < 0 && f.version != 0 && files[order[k-1]].version == f.version {
				group, groups = groups, groups+1 // the cut falls inside f's version: the entries it spans are one group's parts
			}
			flush(order[k-1])
		}
		cur = append(cur, f.EntryFile)
		size += len(f.Path) + entryFileSize
		last := k+1 == len(order)
		versionEnds := last || f.version == 0 || files[order[k+1]].version != f.version
		if last || versionEnds && (group >= 0 || len(cur) >= b.files || size >= b.bytes) {
			flush(i)
			if versionEnds {
				group = -1
			}
		}
	}
	parts := make([][]string, groups)
	for _, c := range cuts {
		if c.group >= 0 {
			parts[c.group] = append(parts[c.group], filesSum(c.files))
		}
	}
	place := make([]int, groups)
	for _, c := range cuts {
		e := base
		e.Files = c.files
		if c.group >= 0 && len(parts[c.group]) <= maxParts {
			place[c.group]++
			e.Part = &EntryPart{I: place[c.group], Sums: parts[c.group]}
		}
		raw, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		out[c.carrier] = raw
	}
	return out, nil
}

// filesSum is the SHA-256 of a part's files, in hex: the sum each part of a group carries for every part (Q-STOR-805).
func filesSum(files []EntryFile) string {
	raw, _ := json.Marshal(files) //nolint:errcheck // a slice of strings marshals
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// byVersion is the order of files with each version's files together, the versions in the order each first appears and a file of no
// version where it stands.
func byVersion(files []entryFile) []int {
	first := make(map[int64]int, len(files))
	group := make([]int, len(files))
	for i, f := range files {
		g, ok := first[f.version]
		if f.version == 0 || !ok {
			g = i
			if f.version != 0 {
				first[f.version] = i
			}
		}
		group[i] = g
	}
	order := make([]int, len(files))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return group[a] - group[b] })
	return order
}

func init() {
	journal.Register(journal.Handler{Domain: "storage", Events: []string{
		audit.EventArtifactDeleted, audit.EventArtifactDeployed, audit.EventArtifactCopied,
	}, Apply: replayRemoval(true), PartOf: filesPart})
	journal.Register(journal.Handler{Domain: "storage", Events: []string{audit.EventArtifactMoved}, Apply: replayMove, PartOf: movePart})
	journal.Register(journal.Handler{Domain: "storage", Events: []string{audit.EventArtifactRestored}, Apply: replayRemoval(false), PartOf: filesPart})
}

// filesPart is the PartOf of an entry of files (Q-STOR-805): its place in the group of a version cut inside, when its own files hold the
// sum its place names. The key is the SHA-256 over the repository, the operation, the principal and every sum, so the parts of a
// group name one repository, operation and principal, and a part that names other files than its sum joins no group.
func filesPart(o journal.Object) (journal.Part, bool) {
	var e FilesEntry
	if !o.Into(&e) {
		return journal.Part{}, false
	}
	return partOf(e)
}

// movePart is the PartOf of a move's entry: the part of its source's removal.
func movePart(o journal.Object) (journal.Part, bool) {
	var m MoveEntry
	if !o.Into(&m) || len(m.Removed) == 0 {
		return journal.Part{}, false
	}
	var e FilesEntry
	if json.Unmarshal(m.Removed, &e) != nil {
		return journal.Part{}, false
	}
	return partOf(e)
}

func partOf(e FilesEntry) (journal.Part, bool) {
	p := e.Part
	if p == nil || len(p.Sums) < 2 || len(p.Sums) > maxParts || p.I < 1 || p.I > len(p.Sums) || len(e.Files) == 0 {
		return journal.Part{}, false
	}
	for _, sum := range p.Sums {
		if !sha256Hex.MatchString(sum) {
			return journal.Part{}, false
		}
	}
	if filesSum(e.Files) != p.Sums[p.I-1] {
		return journal.Part{}, false
	}
	key := sha256.Sum256(fmt.Appendf(nil, "%d\n%s\n%s\n%s", e.Repository, e.Operation, e.ActorID, strings.Join(p.Sums, "\n")))
	return journal.Part{Of: hex.EncodeToString(key[:]), I: p.I, N: len(p.Sums)}, true
}

// replayRemoval is the handler of artifact.deleted and of an overwrite's artifact.deployed or artifact.copied (withhold), or of
// artifact.restored: it hands the entry to the item store the replay was given. An event of these types without an entry is a file a
// format or the system removed or wrote, which the platform does not journal.
func replayRemoval(withhold bool) func(context.Context, meta.Tx, journal.Env, journal.Object) (journal.Result, error) {
	return func(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
		if env.Content == nil {
			return noItemStore(o), nil
		}
		if withhold {
			return env.Content.Withhold(ctx, tx, env, o)
		}
		return env.Content.Lift(ctx, tx, env, o)
	}
}

// replayMove is the handler of artifact.moved (Q-STOR-801): each part of its MoveEntry, the source's removal and the target's overwrite,
// is withheld as a removal's entry, in that order, and the second part's line rides as the first's Also. An entry with neither part is
// malformed. For the moves whose source's removal is a group's parts (Q-STOR-805) the removal is withheld once with every part, then
// each move's overwrite.
func replayMove(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	if env.Content == nil {
		return noItemStore(o), nil
	}
	var e MoveEntry
	if !o.Into(&e) {
		return o.Malformed("the entry is not {removed, replaced}"), nil
	}
	type step struct {
		obj   journal.Object
		entry json.RawMessage
	}
	steps := []step{{o, e.Removed}, {o, e.Replaced}}
	var removed []journal.Object
	for _, p := range o.Parts {
		var pe MoveEntry
		if !p.Into(&pe) {
			continue // a part answered PartOf, so it reads; a copy that does not is no part of the group
		}
		sub := p
		sub.Entry, sub.Parts = pe.Removed, nil
		removed = append(removed, sub)
		if p.ID != o.ID {
			steps = append(steps, step{p, pe.Replaced})
		}
	}
	var out journal.Result
	n := 0
	for k, st := range steps {
		part := st.entry
		if len(part) == 0 || string(part) == "null" {
			continue
		}
		sub := st.obj
		sub.Entry, sub.Parts = part, nil
		if k == 0 {
			sub.Parts = removed
		}
		res, err := env.Content.Withhold(ctx, tx, env, sub)
		if err != nil {
			return journal.Result{}, err
		}
		if n == 0 {
			out = res
		} else {
			out.Also = append(out.Also, res)
		}
		n++
	}
	if n == 0 {
		return o.Malformed("the entry names neither a removal nor an overwrite"), nil
	}
	return out, nil
}

// noItemStore is the result of a platform entry in a replay given no item store.
func noItemStore(o journal.Object) journal.Result {
	res := o.Result(journal.Skipped, "")
	res.Detail, _ = json.Marshal(map[string]string{"reason": "the replay was given no item store"}) //nolint:errcheck // a map of strings marshals
	return res
}

var _ journal.Content = (*Store)(nil)

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// decodeEntry parses a platform entry; the second result says why it is no entry the replay can act on, "" for a usable one. An entry is
// a claim to be checked against the restored database, not a fact. The entry of a group's parts (Object.Parts, Q-STOR-805) is their
// files together, each part checked as an entry of its own; the replayer joined only parts whose files hold their sums.
func decodeEntry(o journal.Object, needOperation bool) (FilesEntry, string) {
	if len(o.Parts) == 0 {
		return decodeOne(o, needOperation)
	}
	var whole FilesEntry
	seen := map[string]bool{}
	for k, p := range o.Parts {
		e, why := decodeOne(p, needOperation)
		if why != "" {
			return e, why
		}
		if k == 0 {
			whole = e
			whole.Files, whole.Part = nil, nil
		}
		for _, f := range e.Files {
			if !seen[f.Path] { // a copy of a part names its files again
				seen[f.Path] = true
				whole.Files = append(whole.Files, f)
			}
		}
	}
	return whole, ""
}

// decodeOne is decodeEntry of one entry.
func decodeOne(o journal.Object, needOperation bool) (FilesEntry, string) {
	var e FilesEntry
	switch {
	case !o.Into(&e):
		return e, "the entry is not {repository, operation, files}"
	case e.Repository <= 0:
		return e, "the entry names no repository"
	case len(e.Files) == 0 || len(e.Files) > maxEntryFiles:
		return e, fmt.Sprintf("the entry names no file or more than %d", maxEntryFiles)
	case e.Operation != "" && !journal.IsUUID(e.Operation), e.ActorID != "" && !journal.IsUUID(e.ActorID):
		return e, "the entry names an operation or a principal that is no id"
	case needOperation && e.Operation == "":
		return e, "a restore's entry names no deletion"
	}
	for _, f := range e.Files {
		if f.Path == "" || len(f.Path) > maxEntryPath || !sha256Hex.MatchString(f.SHA256) {
			return e, "the entry names a file without a path or a digest"
		}
	}
	return e, ""
}

// replayRepo reads the repository an entry names: nil for an unknown one, one being deleted, or one of a class the platform does not
// journal.
func replayRepo(ctx context.Context, qs *q.Queries, id int64) (*RepoRef, error) {
	rows, err := qs.ReplayRepository(ctx, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	r := rows[0]
	if r.Class != string(repository.Local) {
		return nil, nil
	}
	return &RepoRef{ID: r.ID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: r.Class, Format: r.Format}, nil
}

// subjectOf names an entry in the replay's line: the repository and the first path, with the count of the others.
func subjectOf(repo RepoRef, e FilesEntry) string {
	s := repo.Name.String() + " " + e.Files[0].Path
	if n := len(e.Files) - 1; n > 0 {
		s += fmt.Sprintf(" and %d more", n)
	}
	return s
}

// replayActor is the actor of the events the replay writes, as the restore's own.
var replayActor = audit.Actor{Kind: "system", Name: "restore"}

// matched is what the restored database holds at an entry's paths with the entry's digests.
type matched struct {
	live    []q.ReplayFilesAtRow // live files with the digest
	trashed []q.ReplayFilesAtRow // trashed files with the digest
}

func (s *Store) match(ctx context.Context, qs *q.Queries, repo RepoRef, e FilesEntry) (matched, error) {
	paths := make([]string, len(e.Files))
	want := make(map[string]string, len(e.Files))
	for i, f := range e.Files {
		paths[i], want[f.Path] = f.Path, f.SHA256
	}
	rows, err := qs.ReplayFilesAt(ctx, q.ReplayFilesAtParams{RepoID: repo.ID, Paths: paths})
	if err != nil {
		return matched{}, err
	}
	var m matched
	for _, r := range rows {
		if hex.EncodeToString(r.BlobSha256) != want[r.Path] {
			continue
		}
		if r.Trashed {
			m.trashed = append(m.trashed, r)
		} else if !r.Generated {
			m.live = append(m.live, r)
		}
	}
	return m, nil
}

// Withhold replays a removal's entry (artifact.deleted, Q-STOR-792): the files the restored database holds live at the entry's paths with
// its digests go to the trash, in the operation that stands for the journaled deletion, through the removal path with the storage hooks,
// which take the versions and rows hanging on them as the person's removal did; a refusal of a hook leaves everything and is reported
// skipped with its reason. Files the trash already holds with the digests are already in effect, and an operation of the restored database
// that is the journaled deletion itself is marked as standing for it, so the restore's entry lifts it. Applied when it moved a file.
func (s *Store) Withhold(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	e, why := decodeEntry(o, false)
	if why != "" {
		return o.Malformed(why), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	repo, err := replayRepo(ctx, qs, e.Repository)
	if err != nil || repo == nil {
		return o.Result(journal.SubjectUnknown, fmt.Sprintf("repository %d", e.Repository)), err
	}
	res := o.Result(journal.SubjectUnknown, subjectOf(*repo, e))
	m, err := s.match(ctx, qs, *repo, e)
	if err != nil {
		return journal.Result{}, err
	}
	for _, r := range m.trashed {
		if e.Operation != "" && r.Operation == e.Operation && r.ReplayOf == "" {
			if err := qs.AdoptTrashOperation(ctx, q.AdoptTrashOperationParams{ID: r.Operation, RepoID: repo.ID}); err != nil {
				return journal.Result{}, err
			}
		}
	}
	if len(m.live) == 0 {
		if len(m.trashed) > 0 {
			res.Outcome = journal.AlreadyInEffect
			return res, nil
		}
		// Nothing at the paths with the digests: a backup from after the removal, a move's or one for good, holds the removal's own
		// audit event (Q-STOR-806); anything else is unknown.
		if held, err := eventHeld(ctx, qs, o); err != nil || held {
			res.Outcome = journal.AlreadyInEffect
			return res, err
		}
		return res, nil
	}
	op, err := s.replayOp(ctx, qs, *repo, e, o.ID)
	if err != nil {
		return journal.Result{}, err
	}
	rows := make([]subtreeRow, len(m.live))
	for i, r := range m.live {
		rows[i] = subtreeRow{ID: r.ID, Path: r.Path, Kind: KindFile, Digest: r.BlobSha256, Size: r.Size, VersionID: r.VersionID}
	}
	refusal, err := inUnit(ctx, tx, unitSavepoint{qs}, func() error {
		if err := asRefusal(s.removeRows(ctx, tx, qs, who{actor: replayActor, trash: op}, *repo, rows, scopeOf(rows)), rows[0].Path); err != nil {
			return err
		}
		for _, p := range parentsOf(rows) {
			if err := s.sweepAncestors(ctx, tx, qs, repo.ID, p); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return journal.Result{}, err
	}
	if refusal != nil {
		res.Outcome = journal.Skipped
		res.Detail, err = json.Marshal(map[string]string{"reason": refusal.text, "code": refusal.code, "path": refusal.path})
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]any{"withheld": len(rows), "repository": repo.Name.String(), "operation": op.id})
	return res, err
}

// eventHeld reports whether the restored database holds the audit event of the entry: the act it records is then in the database.
func eventHeld(ctx context.Context, qs *q.Queries, o journal.Object) (bool, error) {
	if !journal.IsUUID(o.ID) || o.At.IsZero() {
		return false, nil // an id that is no UUID, or no time, names no event
	}
	return qs.JournalEventHeld(ctx, q.JournalEventHeldParams{ID: o.ID, At: o.At.UTC().Format(time.RFC3339Nano)})
}

// replayOp is the trash operation the replay withholds a journaled deletion's files in: the one an earlier entry of the deletion created,
// or a new one of the cause delete with the deletion's principal, which stands for the deletion's operation, or for the entry of a
// removal that took the files for good.
func (s *Store) replayOp(ctx context.Context, qs *q.Queries, repo RepoRef, e FilesEntry, entryID string) (*trashOp, error) {
	of := e.Operation
	if of == "" {
		of = entryID
	}
	ids, err := qs.ReplayTrashOperation(ctx, q.ReplayTrashOperationParams{RepoID: repo.ID, ReplayOf: of})
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		return joinTrashOp(ids[0]), nil
	}
	id := uuid.NewString()
	return &trashOp{id: id, pending: &q.InsertTrashOperationParams{
		ID: id, RepoID: repo.ID, Path: e.Files[0].Path, Cause: CauseDelete, Actor: e.ActorID, ReplayOf: of,
	}}, nil
}

// asRefusal turns a storage hook's refusal of a replayed removal or restore into the unit's, so its savepoint rolls back.
func asRefusal(err error, path string) error {
	if e, ok := errs.As(err); ok {
		switch e.Kind {
		case errs.Conflict, errs.Unprocessable, errs.Forbidden, errs.Invalid, errs.NotFound:
			return &unitRefusal{path: path, code: e.Code, text: e.Detail}
		}
	}
	return err
}

// parentsOf are the distinct parent folders of rows, deepest first.
func parentsOf(rows []subtreeRow) []string {
	var out []string
	for _, r := range rows {
		if p := ParentOf(r.Path); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// Lift replays a restore's entry (artifact.restored, Q-STOR-792): the files the trash holds at the entry's paths with its digests in an
// operation that stands for the restore's deletion come back through the restore path, whole units with the format's restore hook, as
// the person's restore brought them back. A file the person put into the trash for another deletion, and any other bytes, stay. A unit
// whose path a live file holds, or whose hook refuses, stays in the trash and is reported skipped with its code; live files with the
// digests and nothing left to lift are already in effect.
func (s *Store) Lift(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	e, why := decodeEntry(o, true)
	if why != "" {
		return o.Malformed(why), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return journal.Result{}, err
	}
	repo, err := replayRepo(ctx, qs, e.Repository)
	if err != nil || repo == nil {
		return o.Result(journal.SubjectUnknown, fmt.Sprintf("repository %d", e.Repository)), err
	}
	res := o.Result(journal.SubjectUnknown, subjectOf(*repo, e))
	m, err := s.match(ctx, qs, *repo, e)
	if err != nil {
		return journal.Result{}, err
	}
	seeds := map[int64]bool{}
	var ops []string
	for _, r := range m.trashed {
		if r.ReplayOf == e.Operation {
			seeds[r.ID] = true
			if !slices.Contains(ops, r.Operation) {
				ops = append(ops, r.Operation)
			}
		}
	}
	if len(seeds) == 0 {
		if len(m.live) > 0 {
			res.Outcome = journal.AlreadyInEffect
		}
		return res, nil
	}
	files, err := qs.TrashedFilesOfOperations(ctx, ops)
	if err != nil {
		return journal.Result{}, err
	}
	repoOf := make(map[string]RepoRef, len(ops))
	for _, op := range ops {
		repoOf[op] = *repo
	}
	plan := s.cutUnits(files, repoOf, seeds)
	spec := RestoreSpec{Actor: replayActor, replay: true}
	restored, skipped := 0, map[string]string{}
	for _, u := range plan.Units {
		var n int
		refusal, err := inUnit(ctx, tx, unitSavepoint{qs}, func() error {
			var err error
			n, _, err = s.restoreUnit(ctx, tx, qs, spec, u, map[string]bool{})
			return err
		})
		if err != nil {
			return journal.Result{}, err
		}
		if refusal != nil {
			skipped[refusal.path] = refusal.code
			continue
		}
		restored += n
	}
	if restored == 0 {
		res.Outcome = journal.Skipped
		res.Detail, err = json.Marshal(map[string]any{"reason": "every unit stays in the trash can", "skipped": skipped})
		return res, err
	}
	res.Outcome = journal.Applied
	detail := map[string]any{"lifted": restored, "repository": repo.Name.String()}
	if len(skipped) > 0 {
		detail["skipped"] = skipped
		res.Note = fmt.Sprintf("%d units of %s stay in the trash can", len(skipped), repo.Name.String())
	}
	res.Detail, err = json.Marshal(detail)
	return res, err
}
