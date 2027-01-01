package items

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/held"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The platform's journal of a removal and a restore (storage.md R-STOR-022, R-STOR-023, Q-STOR-792; ha-and-helm.md R-HA-054). A person's
// removal, or a person's rule's, of files of a local repository is journaled once by the item store, whatever the format: the files it
// takes ride as the entry of artifact.deleted, and the files a restore from the trash brings back as the entry of artifact.restored. The
// events that store a file (artifact.deployed, artifact.copied, artifact.moved) carry a [ChangeEntry]: the content a person's overwrite
// replaced (Q-STOR-800), a move's removal of its sources (Q-STOR-801), and, for a format that asks for it
// (formats.Descriptor.StoredJournal, Q-ARCH-1523), the file the event stored. All are shared event types whose entry is optional.
//
// The replay after a restore of a backup or a database runs the entries through the removal path of the running system: a removal's entry
// moves the files the restored database holds live with the entry's digests into the trash, in an operation that stands for the journaled
// deletion (trash_operations.replay_of), and the storage hooks of the format take its versions and side rows with them as they did for the
// person's removal. A restore's entry lifts what its deletion's operation holds, through the restore path with the format's restore hook,
// and the entry of a stored file the file the trash holds with its digest at its path. The replay deletes nothing: what it withholds lies
// in the trash can, where an administrator sees and restores it, until the retention ends it as it ends every deletion (Q-STOR-760).

// The bounds of one entry. A removal's batch is cut into entries between two versions, never inside one, so that the replay hands a
// format's storage hook a version's files together, as the removal did (Q-STOR-800): an entry closes at the end of the first version
// that reaches journalFiles files or about journalBytes of paths. Only a version beyond maxEntryFiles or maxEntryBytes is cut inside,
// into parts that name each other (Q-STOR-805), which the replay withholds together; the parts' sums take at most maxParts × 67 bytes
// beside the paths, so an entry stays below the audit writer's limit (audit.MaxDocument). The bytes are those JSON writes ([pathBytes]).
const (
	journalFiles  = 1000
	journalBytes  = 256 << 10
	maxEntryFiles = 10000
	maxEntryBytes = 960 << 10
	maxParts      = 800
	entryFileSize = 88 // what a file adds to an entry besides its path: the digest and the JSON around both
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
// person's rule's (the ones that ask for the trash, Q-STOR-745, Q-STOR-746) in a local repository. It is decided whether the trash can is
// enabled or not: a removal for good is withheld by the replay as one into the trash.
func (*Store) journals(repo RepoRef, asked bool) bool {
	return asked && repo.Class == string(repository.Local)
}

// removalEntries returns, for each file a removal's batch took, its cascades included (Q-ARCH-1532), the journal entry its
// artifact.deleted carries: the last file of each entry's slice carries the entry, every other file none.
func (s *Store) removalEntries(w who, repo RepoRef, removed []takenFile) ([]json.RawMessage, error) {
	files := make([]entryFile, len(removed))
	for i, t := range removed {
		r := t.row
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
// that keeps it ("" with the trash can off). The overwrite's own event carries it as the Replaced of its [ChangeEntry], and the replay
// withholds the replaced content as it withholds a removal's file. nil when the overwrite is not journaled.
func (s *Store) overwriteEntry(repo RepoRef, asked bool, op, path string, replaced []byte, actor audit.Actor) (json.RawMessage, error) {
	if !s.journals(repo, asked) || len(replaced) == 0 {
		return nil, nil
	}
	return json.Marshal(FilesEntry{Repository: repo.ID, Operation: op, ActorID: actorID(actor), Files: []EntryFile{{Path: path, SHA256: hex.EncodeToString(replaced)}}})
}

// storedEntry is the journal entry of a file that a publish, a copy or a move stored in a local repository of a format that asks for it
// (formats.Descriptor.StoredJournal, Q-ARCH-1523): the path and the digest. The file's own event carries it as the Stored of its
// [ChangeEntry], and the replay brings the file back where a deletion replayed before it put the same bytes into the trash. nil when the
// file is not journaled: lead is false for the companion of a commit, which a format whose lead names it leaves out (Q-ARCH-1533).
func (s *Store) storedEntry(repo RepoRef, path string, lead bool, digest []byte, actor audit.Actor) (json.RawMessage, error) {
	if s.stored == nil || !s.stored(repo.Format, path, lead) || !s.journals(repo, true) {
		return nil, nil
	}
	return json.Marshal(FilesEntry{Repository: repo.ID, ActorID: actorID(actor), Files: []EntryFile{{Path: path, SHA256: hex.EncodeToString(digest)}}})
}

// ChangeEntry is the journal entry of an event that stored a file (artifact.deployed, artifact.copied, artifact.moved). Removed is the
// entry of a move's removal of its sources, a FilesEntry of the source's repository on the last moved file of each version's slice, as a
// removal's (Q-STOR-801); Replaced is the entry of the overwrite of the target (Q-STOR-800); Stored is the file itself (Q-ARCH-1523). One
// event carries what the one file needs; each part may be absent.
type ChangeEntry struct {
	Removed  json.RawMessage `json:"removed,omitempty"`
	Replaced json.RawMessage `json:"replaced,omitempty"`
	Stored   json.RawMessage `json:"stored,omitempty"`
}

// raw is the entry an event carries, nil when no part of the change is journaled.
func (e ChangeEntry) raw() (json.RawMessage, error) {
	if e.Removed == nil && e.Replaced == nil && e.Stored == nil {
		return nil, nil
	}
	return json.Marshal(e)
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
		if len(cur) > 0 && (len(cur)+1 > b.maxFiles || size+pathBytes(f.Path)+entryFileSize > b.maxBytes) {
			if group < 0 && f.version != 0 && files[order[k-1]].version == f.version {
				group, groups = groups, groups+1 // the cut falls inside f's version: the entries it spans are one group's parts
			}
			flush(order[k-1])
		}
		cur = append(cur, f.EntryFile)
		size += pathBytes(f.Path) + entryFileSize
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

// pathBytes is the length of p as json.Marshal writes it, without the quotes: a quote, a backslash and the control characters with a
// short escape take two bytes, another control character, &, <, >, U+2028 and U+2029 six.
func pathBytes(p string) int {
	const short, long = len(`\n`), len(`\u0000`)
	n := 0
	for _, r := range p {
		switch {
		case r == '"', r == '\\', r == '\b', r == '\f', r == '\n', r == '\r', r == '\t':
			n += short
		case r < ' ', r == '&', r == '<', r == '>', r == '\u2028', r == '\u2029':
			n += long
		default:
			n += utf8.RuneLen(r) // three for a byte that is no UTF-8, written as U+FFFD
		}
	}
	return n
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
	journal.Register(journal.Handler{Domain: "storage", Events: []string{audit.EventArtifactDeleted}, Apply: replayRemoval(true), PartOf: filesPart})
	journal.Register(journal.Handler{Domain: "storage", Events: []string{
		audit.EventArtifactDeployed, audit.EventArtifactCopied, audit.EventArtifactMoved,
	}, Apply: replayChange, PartOf: changePart})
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

// changePart is the PartOf of a stored file's entry: the part of a move's removal of its source.
func changePart(o journal.Object) (journal.Part, bool) {
	var m ChangeEntry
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

// replayRemoval is the handler of artifact.deleted (withhold), or of artifact.restored: it hands the entry to the item store the replay was
// given. An event of these types without an entry is a file a format or the system removed or wrote, which the platform does not journal.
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

// replayChange is the handler of the events that store a file: of its [ChangeEntry] a move's removal of its source and the overwrite of
// the target are withheld as a removal's entry is (Q-STOR-801, Q-STOR-800), then the stored file comes back from the trash
// (Q-ARCH-1523), in that order; the lines after the first ride as its Also. An entry with no part is malformed. For the moves whose
// source's removal is a group's parts (Q-STOR-805) the removal is withheld once with every part, then each move's other parts follow.
func replayChange(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	if env.Content == nil {
		return noItemStore(o), nil
	}
	var e ChangeEntry
	if !o.Into(&e) {
		return o.Malformed("the entry is not {removed, replaced, stored}"), nil
	}
	type step struct {
		obj   journal.Object
		entry json.RawMessage
		act   func(context.Context, meta.Tx, journal.Env, journal.Object) (journal.Result, error)
	}
	withhold, back := env.Content.Withhold, env.Content.Stored
	steps := []step{{o, e.Removed, withhold}, {o, e.Replaced, withhold}, {o, e.Stored, back}}
	var removed []journal.Object
	for _, p := range o.Parts {
		var pe ChangeEntry
		if !p.Into(&pe) {
			continue // a part answered PartOf, so it reads; a copy that does not is no part of the group
		}
		sub := p
		sub.Entry, sub.Parts = pe.Removed, nil
		removed = append(removed, sub)
		if p.ID != o.ID {
			steps = append(steps, step{p, pe.Replaced, withhold}, step{p, pe.Stored, back})
		}
	}
	var out journal.Result
	n := 0
	for k, st := range steps {
		if len(st.entry) == 0 || string(st.entry) == "null" {
			continue
		}
		sub := st.obj
		sub.Entry, sub.Parts = st.entry, nil
		if k == 0 {
			sub.Parts = removed
		}
		res, err := st.act(ctx, tx, env, sub)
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
		return o.Malformed("the entry names no removal, no overwrite and no stored file"), nil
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
		if f.Path == "" || len(f.Path) > repository.MaxPathBytes || !sha256Hex.MatchString(f.SHA256) {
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
	moved   []q.ReplayFilesAtRow // live files with another digest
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
		switch same := hex.EncodeToString(r.BlobSha256) == want[r.Path]; {
		case same && r.Trashed:
			m.trashed = append(m.trashed, r)
		case r.Trashed || r.Generated:
		case same:
			m.live = append(m.live, r)
		default:
			m.moved = append(m.moved, r)
		}
	}
	return m, nil
}

// Withhold replays a removal's entry (artifact.deleted, Q-STOR-792): the files the restored database holds live at the entry's paths with
// its digests go to the trash, in the operation that stands for the journaled deletion, through the removal path with the storage hooks,
// which take the versions and rows hanging on them as the person's removal did; a refusal of a hook leaves everything and is reported
// skipped with its reason. Files the trash already holds with the digests are already in effect, and so is every entry whose act the
// restored database holds ([held.Event]). Applied when it moved a file.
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
	if in, err := held.Event(ctx, qs, o); err != nil || in {
		res.Outcome = journal.AlreadyInEffect // what is live now was stored or restored after the removal (Q-ARCH-1524)
		return res, err
	}
	m, err := s.match(ctx, qs, *repo, e)
	if err != nil {
		return journal.Result{}, err
	}
	lost, err := s.lostPointers(ctx, qs, *repo, e, m)
	if err != nil {
		return journal.Result{}, err
	}
	if m.live = append(m.live, lost...); len(m.live) == 0 {
		if len(m.trashed) > 0 {
			res.Outcome = journal.AlreadyInEffect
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
		if err := asRefusal(s.removeRows(ctx, tx, qs, who{actor: replayActor, trash: op, replay: true}, *repo, rows, scopeOf(rows)), rows[0].Path); err != nil {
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

// Lift replays a restore's entry (artifact.restored, Q-STOR-792): the files the trash holds at the entry's paths with its digests, in the
// deletion the restore names, come back through the restore path, whole units with the format's restore hook, as the person's restore
// brought them back ([liftSeeds] says which). Any other bytes stay. A unit whose path a live file holds, or whose hook refuses, stays in
// the trash and is reported skipped with its code; live files with the digests and nothing left to lift are already in effect, and so is
// an entry whose act the restored database holds ([held.Event]).
func (s *Store) Lift(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	return s.bringBack(ctx, tx, o, true)
}

// Stored replays the entry of a file that a publish, a copy or a move stored (Q-ARCH-1523): the file the trash holds at the entry's path
// with its digest comes back through the restore path with the format's restore hook, and nothing else of its deletion with it, since the
// source served these bytes at this path from then on. Other bytes, and a file the restored database does not hold, stay as they are: a
// file stored after the restore point is lost with it. The entry of a format that journals no stored file is skipped.
func (s *Store) Stored(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	return s.bringBack(ctx, tx, o, false)
}

// liftSeeds picks the trashed files an entry brings back, by id, from what the restored database holds at the entry's paths with its
// digests; whole says that their units come back whole, else each file alone.
//
// A restore's entry (restore) names its deletion: what the deletion's own operation holds, the trash can as the backup had it, and what the
// replay withheld for that deletion. Where neither holds the files, the restored database has one copy of bytes that lay in two
// deletions at the source, and what the replay withheld for the other one comes back. The entry of a stored file names no deletion: the
// copy a replay withheld, else the newest. A path that holds the bytes live already brings nothing back by the bytes alone.
func liftSeeds(m matched, operation string, restore bool) (seeds map[int64]bool, whole bool) {
	seeds = map[int64]bool{}
	if restore {
		for _, r := range m.trashed {
			if r.Operation == operation || r.ReplayOf == operation {
				seeds[r.ID] = true
			}
		}
		if len(seeds) > 0 {
			return seeds, true
		}
	}
	// The copy a replay withheld before a person's, the newest before an older one, one for each path.
	candidates := slices.DeleteFunc(slices.Clone(m.trashed), func(r q.ReplayFilesAtRow) bool {
		return r.Operation == "" || restore && r.ReplayOf == "" // a restore's: a person's deletion the restore does not name
	})
	slices.SortFunc(candidates, func(a, b q.ReplayFilesAtRow) int {
		if (a.ReplayOf == "") != (b.ReplayOf == "") {
			return strings.Compare(b.ReplayOf, a.ReplayOf) // the one that is not empty first
		}
		return cmp.Compare(b.ID, a.ID)
	})
	done := map[string]bool{}
	for _, r := range m.live {
		done[r.Path] = true
	}
	for _, r := range candidates {
		if !done[r.Path] {
			done[r.Path], seeds[r.ID] = true, true
		}
	}
	return seeds, false
}

// bringBack is Lift and Stored: it restores what [liftSeeds] picks for the entry.
func (s *Store) bringBack(ctx context.Context, tx meta.Tx, o journal.Object, restore bool) (journal.Result, error) {
	e, why := decodeEntry(o, restore)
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
	if !restore && (s.stored == nil || !s.stored(repo.Format, e.Files[0].Path, true)) {
		res.Outcome = journal.Skipped
		res.Detail, err = json.Marshal(map[string]string{"reason": "the repository's format journals no such stored file"})
		return res, err
	}
	if in, err := held.Event(ctx, qs, o); err != nil || in {
		res.Outcome = journal.AlreadyInEffect // what lies in the trash can now was removed after the act (Q-ARCH-1524)
		return res, err
	}
	if target, ok := s.pointsAt(*repo, e.Files[0]); !restore && ok {
		return s.linkPointer(ctx, tx, qs, res, *repo, e.Files[0], target)
	}
	m, err := s.match(ctx, qs, *repo, e)
	if err != nil {
		return journal.Result{}, err
	}
	seeds, whole := liftSeeds(m, e.Operation, restore)
	if len(seeds) == 0 {
		if len(m.live) > 0 {
			res.Outcome = journal.AlreadyInEffect
		}
		return res, nil
	}
	var ops []string
	repoOf := map[string]RepoRef{}
	for _, r := range m.trashed {
		if _, ok := repoOf[r.Operation]; seeds[r.ID] && !ok {
			ops, repoOf[r.Operation] = append(ops, r.Operation), *repo
		}
	}
	files, err := qs.TrashedFilesOfOperations(ctx, ops)
	if err != nil {
		return journal.Result{}, err
	}
	if !whole {
		files = slices.DeleteFunc(files, func(f q.TrashedFilesOfOperationsRow) bool { return !seeds[f.ID] })
	}
	return s.liftUnits(ctx, tx, qs, res, *repo, s.cutUnits(files, repoOf, seeds).Units)
}

// liftUnits restores the units, each in a savepoint, and completes the entry's result.
func (s *Store) liftUnits(ctx context.Context, tx meta.Tx, qs *q.Queries, res journal.Result, repo RepoRef, units []TrashUnit) (journal.Result, error) {
	spec := RestoreSpec{Actor: replayActor, replay: true}
	restored, skipped := 0, map[string]string{}
	for _, u := range units {
		var n int
		refusal, err := inUnit(ctx, tx, unitSavepoint{qs}, func() error {
			u, err := s.withNamed(ctx, tx, qs, u)
			if err != nil {
				return err
			}
			back, err := s.restoreUnit(ctx, tx, qs, spec, u, map[string]bool{})
			n = back.files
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
	var err error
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
