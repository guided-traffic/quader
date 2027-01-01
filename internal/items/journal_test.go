package items

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// A removal's batch of files of no version is cut into entries of at most journalFiles files and about journalBytes of paths, each
// carried by the last file of its slice, and together the entries name every file once (storage.md R-STOR-023, Q-STOR-792). A removal
// the platform does not journal carries none. Unit, milliseconds.
func TestR_STOR_023_ARemovalsFilesAreCutIntoEntriesOnTheLastFileOfEachSlice(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	files := func(n, pathLen int) []entryFile {
		out := make([]entryFile, n)
		for i := range out {
			p := fmt.Sprintf("d/%06d", i)
			out[i] = entryFile{EntryFile: EntryFile{Path: p + strings.Repeat("x", max(0, pathLen-len(p))), SHA256: digest}}
		}
		return out
	}
	base := FilesEntry{Repository: 7, Operation: "0192f0c4-0000-7000-8000-000000000001"}

	off, err := cutEntries(false, base, files(3, 0))
	if err != nil {
		t.Fatal(err)
	}
	for i, raw := range off {
		if raw != nil {
			t.Errorf("file %d of a removal that is not journaled carries an entry", i)
		}
	}

	for _, c := range []struct {
		name    string
		files   []entryFile
		carrier []int // the indexes whose file carries an entry
	}{
		{"one file", files(1, 0), []int{0}},
		{"2500 short paths", files(2500, 0), []int{999, 1999, 2499}},
		{"600 paths of 1000 bytes", files(600, 1000), []int{240, 481, 599}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := cutEntries(true, base, c.files)
			if err != nil {
				t.Fatal(err)
			}
			var carriers []int
			seen := 0
			for i, raw := range out {
				if raw == nil {
					continue
				}
				carriers = append(carriers, i)
				if len(raw) > journalBytes+64<<10 {
					t.Errorf("the entry on file %d is %d bytes", i, len(raw))
				}
				var e FilesEntry
				if err := json.Unmarshal(raw, &e); err != nil {
					t.Fatal(err)
				}
				if e.Repository != base.Repository || e.Operation != base.Operation {
					t.Errorf("entry on file %d: %+v", i, e)
				}
				if got, want := e.Files[len(e.Files)-1].Path, c.files[i].Path; got != want {
					t.Errorf("the entry on file %d ends with %s", i, got)
				}
				if e.Files[0].Path != c.files[seen].Path {
					t.Errorf("the entry on file %d starts with %s, not %s", i, e.Files[0].Path, c.files[seen].Path)
				}
				seen += len(e.Files)
			}
			if fmt.Sprint(carriers) != fmt.Sprint(c.carrier) {
				t.Errorf("entries on %v, want %v", carriers, c.carrier)
			}
			if seen != len(c.files) {
				t.Errorf("the entries name %d files of %d", seen, len(c.files))
			}
		})
	}
}

// The bounds of an entry count a path as JSON writes it, so the entries of a version stay within what the audit writer takes whatever
// characters its paths hold (storage.md R-STOR-023, Q-STOR-805), and pathBytes is that length. Unit, 400 KB in memory, milliseconds.
func TestR_STOR_023_AnEntryIsBoundedByTheBytesItIsWrittenWith(t *testing.T) {
	files := make([]entryFile, 400)
	for i := range files {
		p := fmt.Sprintf("d/%04d", i)
		p += strings.Repeat("&", 500) + strings.Repeat("x", 500-len(p))
		files[i] = entryFile{EntryFile: EntryFile{Path: p, SHA256: strings.Repeat("ab", 32)}, version: 1}
	}
	out, err := cutEntries(true, FilesEntry{Repository: 7}, files)
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for i, raw := range out {
		if len(raw) > audit.MaxDocument {
			t.Errorf("the entry on file %d is %d bytes, the audit writer takes %d", i, len(raw), audit.MaxDocument)
		}
		var e FilesEntry
		if raw != nil && json.Unmarshal(raw, &e) != nil {
			t.Fatalf("the entry on file %d is no entry", i)
		}
		named += len(e.Files)
	}
	if named != len(files) {
		t.Errorf("the entries name %d files of %d", named, len(files))
	}

	for _, p := range []string{
		"", "a/b-1.0.tgz", "a&b", "a<b>c", `a"b\c`, "a\u2028b\u2029c", "\u00e4\u00f6\u00fc/\u20ac/\U0001F4E6", "a\u2027b", "a\nb\tc\rd\be\ff", "a\x01\x1f\x7f", "a\xe9\xff",
	} {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := pathBytes(p), len(raw)-2; got != want {
			t.Errorf("pathBytes(%q) = %d, JSON writes %d", p, got, want)
		}
	}
}

// A platform entry is a claim, not a fact (ha-and-helm.md R-HA-054): one that is no {repository, operation, files} with ids and
// digests, that names more files than a removal writes, or a restore's that names no deletion, is skipped as malformed before the
// replay reads anything; a well-formed one passes.
func TestR_HA_054_AMalformedPlatformEntryIsSkippedBeforeAnythingIsRead(t *testing.T) {
	digest := strings.Repeat("0f", 32)
	op := "0192f0c4-0000-7000-8000-000000000001"
	many := make([]EntryFile, maxEntryFiles+1)
	for i := range many {
		many[i] = EntryFile{Path: fmt.Sprintf("f%d", i), SHA256: digest}
	}
	entry := func(e any) json.RawMessage {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	file := []EntryFile{{Path: "a/b.bin", SHA256: digest}}
	for _, c := range []struct {
		name    string
		entry   json.RawMessage
		restore bool
	}{
		{"not an object", json.RawMessage(`[1]`), false},
		{"no repository", entry(FilesEntry{Operation: op, Files: file}), false},
		{"no file", entry(FilesEntry{Repository: 1, Operation: op}), false},
		{"too many files", entry(FilesEntry{Repository: 1, Operation: op, Files: many}), false},
		{"an operation that is no id", entry(FilesEntry{Repository: 1, Operation: "x'; --", Files: file}), false},
		{"a principal that is no id", entry(FilesEntry{Repository: 1, ActorID: "root", Files: file}), false},
		{"a file without a path", entry(FilesEntry{Repository: 1, Files: []EntryFile{{SHA256: digest}}}), false},
		{"a path beyond the bound", entry(FilesEntry{Repository: 1, Files: []EntryFile{{Path: strings.Repeat("p", repository.MaxPathBytes+1), SHA256: digest}}}), false},
		{"a digest that is no sha256", entry(FilesEntry{Repository: 1, Files: []EntryFile{{Path: "a", SHA256: strings.ToUpper(digest)}}}), false},
		{"a restore that names no deletion", entry(FilesEntry{Repository: 1, Files: file}), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &Store{}
			o := journal.Object{V: journal.Version, ID: "0192f0c4-0000-7000-8000-0000000000aa", Event: audit.EventArtifactDeleted, Entry: c.entry}
			apply := s.Withhold
			if c.restore {
				o.Event, apply = audit.EventArtifactRestored, s.Lift
			}
			// A nil transaction: a malformed entry must be refused before the replay touches the database.
			res, err := apply(context.Background(), nil, journal.Env{}, o)
			if err != nil {
				t.Fatal(err)
			}
			if res.Outcome != journal.Skipped || !strings.Contains(string(res.Detail), "malformed") {
				t.Errorf("outcome %s, detail %s", res.Outcome, res.Detail)
			}
		})
	}
	if _, why := decodeEntry(journal.Object{Entry: entry(FilesEntry{Repository: 1, Operation: op, Files: file})}, true); why != "" {
		t.Errorf("a well-formed restore entry is refused: %s", why)
	}
	if _, why := decodeEntry(journal.Object{Entry: entry(FilesEntry{Repository: 1, Files: file})}, false); why != "" {
		t.Errorf("a well-formed entry of a removal for good is refused: %s", why)
	}
	// The longest path the store holds, beside another file: the entry is refused whole or not at all (R-STOR-022).
	longest := append([]EntryFile{{Path: strings.Repeat("p", repository.MaxPathBytes), SHA256: digest}}, file...)
	if e, why := decodeEntry(journal.Object{Entry: entry(FilesEntry{Repository: 1, Operation: op, Files: longest})}, true); why != "" || len(e.Files) != 2 {
		t.Errorf("an entry with the longest path the store holds: %d files, %q", len(e.Files), why)
	}
}

// The handlers of the platform's events act through the item store the replay is given; a replay given
// none reports the platform's entries skipped with the reason instead of passing over them as applied (R-HA-054, Q-STOR-792, Q-STOR-801).
func TestR_HA_054_AReplayWithoutAnItemStoreSkipsThePlatformsEntries(t *testing.T) {
	for _, event := range []string{
		audit.EventArtifactDeleted, audit.EventArtifactDeployed, audit.EventArtifactCopied, audit.EventArtifactMoved, audit.EventArtifactRestored,
	} {
		h, ok := journal.HandlerFor(event)
		if !ok {
			t.Fatalf("%s has no replay handler", event)
		}
		res, err := h.Apply(context.Background(), nil, journal.Env{}, journal.Object{Event: event, Entry: json.RawMessage(`{}`)})
		if err != nil {
			t.Fatal(err)
		}
		if res.Outcome != journal.Skipped || !strings.Contains(string(res.Detail), "no item store") {
			t.Errorf("%s: outcome %s, detail %s", event, res.Outcome, res.Detail)
		}
	}
}

// A version's files go together into one entry, so that the replay hands a format's storage hook a version's files as the removal did
// (storage.md Q-STOR-800, formats/huggingface.md R-HF-036): a Hugging Face commit whose files straddle the bound of journalFiles, or a
// removal job's batch, is journaled whole; only a version beyond the hard bounds is cut inside, into the parts of one group (Q-STOR-805). The chunks of a removal's statements and
// the delete job's batches keep a version whole the same way. Unit, milliseconds, no database.
func TestR_HF_036_ACommitsFilesAreJournaledInOneEntryAndOneBatch(t *testing.T) {
	digest := strings.Repeat("cd", 32)
	file := func(i int, version int64) entryFile {
		return entryFile{EntryFile: EntryFile{Path: fmt.Sprintf("models/acme/tiny/%06d", i), SHA256: digest}, version: version}
	}
	decode := func(t *testing.T, raw json.RawMessage) FilesEntry {
		t.Helper()
		var e FilesEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	t.Run("a commit across the bound of an entry", func(t *testing.T) {
		// 998 files of no version, then a commit of five files, two of them listed after a file of no version, then one more file.
		var files []entryFile
		for i := range 998 {
			files = append(files, file(i, 0))
		}
		files = append(files, file(998, 7), file(999, 7), file(1000, 7), file(1001, 0), file(1002, 7), file(1003, 7))
		out, err := cutEntries(true, FilesEntry{Repository: 3}, files)
		if err != nil {
			t.Fatal(err)
		}
		// The commit's group stands where its first file stood, so the entry of the files before it closes on its last file (1003) and
		// the file of no version listed amid it follows in an entry of its own (on 1001).
		n := 0
		for _, raw := range out {
			if raw != nil {
				n++
			}
		}
		if n != 2 || out[1003] == nil || out[1001] == nil {
			t.Fatalf("%d entries, on 1003 %v and on 1001 %v", n, out[1003] != nil, out[1001] != nil)
		}
		first, second := decode(t, out[1003]), decode(t, out[1001])
		commit := 0
		for _, f := range first.Files {
			if f.Path >= "models/acme/tiny/000998" {
				commit++
			}
		}
		if len(first.Files) != 1003 || commit != 5 || len(second.Files) != 1 || second.Files[0].Path != "models/acme/tiny/001001" {
			t.Errorf("first entry %d files with %d of the commit, second %v", len(first.Files), commit, second.Files)
		}
	})
	t.Run("a version beyond the hard bound is cut inside", func(t *testing.T) {
		files := make([]entryFile, maxEntryFiles+5)
		for i := range files {
			files[i] = file(i, 9)
		}
		out, err := cutEntries(true, FilesEntry{Repository: 3}, files)
		if err != nil {
			t.Fatal(err)
		}
		named, place := 0, 0
		for _, raw := range out {
			if raw == nil {
				continue
			}
			if len(raw) > 1<<20 {
				t.Errorf("an entry of %d bytes passes the audit writer's limit", len(raw))
			}
			e := decode(t, raw)
			if len(e.Files) > maxEntryFiles {
				t.Errorf("an entry of %d files", len(e.Files))
			}
			if place++; e.Part == nil || len(e.Part.Sums) != 2 || e.Part.I != place {
				t.Errorf("entry %d is no part of two in its place: %+v", place, e.Part)
			}
			named += len(e.Files)
		}
		if named != len(files) || out[len(out)-1] == nil {
			t.Errorf("the entries name %d files of %d", named, len(files))
		}
	})
	t.Run("the removal's chunks keep a version whole", func(t *testing.T) {
		rows := []subtreeRow{{ID: 1, VersionID: 4}, {ID: 2, VersionID: 4}, {ID: 3}, {ID: 4, VersionID: 5}, {ID: 5, VersionID: 4}, {ID: 6, VersionID: 5}, {ID: 7}}
		got := versionChunks(rows, []int64{1, 2, 3, 4, 5, 6, 7}, 2)
		if fmt.Sprint(got) != "[[1 2 5] [3 4 6] [7]]" {
			t.Errorf("chunks %v, want [[1 2 5] [3 4 6] [7]]", got)
		}
	})
	t.Run("a full batch of the delete job takes along the rest of its versions", func(t *testing.T) {
		batch := []subtreeRow{{ID: 1, Path: "models/acme/tiny/c1/a", VersionID: 4}, {ID: 2, Path: "models/acme/tiny/c2/a", VersionID: 5}}
		var asked []int64
		var after string
		more := func(_ context.Context, versions []int64, from string) ([]subtreeRow, error) {
			asked, after = versions, from
			return []subtreeRow{{ID: 3, Path: "models/acme/tiny/c2/b", VersionID: 5}}, nil
		}
		got, err := wholeVersions(context.Background(), batch, 2, more)
		if err != nil || len(got) != 3 || got[2].ID != 3 || fmt.Sprint(asked) != "[4 5]" || after != "models/acme/tiny/c2/a" {
			t.Fatalf("batch %+v, %v; asked %v after %q", got, err, asked, after)
		}
		asked = nil
		if got, _ := wholeVersions(context.Background(), batch[:1], 2, more); len(got) != 1 || asked != nil {
			t.Errorf("a batch that is not full asked for more: %+v", got)
		}
	})
}

// A person's overwrite is journaled on its own event with the content it replaced (storage.md R-STOR-022, Q-STOR-800): the entry names the
// path, the replaced digest and the trash operation that keeps it, decodes as a removal's entry, and the replay hands artifact.deployed,
// artifact.copied and artifact.moved to Withhold as the replaced part of their entry, artifact.deleted to Withhold and artifact.restored to Lift. A remote's write and a write that
// did not ask for the trash can get none. Unit, milliseconds, no database.
func TestR_STOR_022_AnOverwriteIsJournaledWithTheContentItReplaced(t *testing.T) {
	op, actor := "0192f0c4-0000-7000-8000-000000000002", audit.Actor{Kind: "user", ID: "0192f0c4-0000-7000-8000-0000000000bb", Name: "bob"}
	replaced := []byte(strings.Repeat("\x5a", 32))
	local := RepoRef{ID: 11, Class: "local", Format: "generic"}
	s := &Store{}
	raw, err := s.overwriteEntry(local, true, op, "docs/a.txt", replaced, actor)
	if err != nil {
		t.Fatal(err)
	}
	e, why := decodeEntry(journal.Object{Entry: raw}, false)
	if why != "" || e.Repository != 11 || e.Operation != op || e.ActorID != actor.ID || len(e.Files) != 1 ||
		e.Files[0].Path != "docs/a.txt" || e.Files[0].SHA256 != strings.Repeat("5a", 32) {
		t.Fatalf("entry %s: %+v %q", raw, e, why)
	}
	for name, c := range map[string]struct {
		repo  RepoRef
		asked bool
	}{
		"a remote's fill":             {RepoRef{ID: 11, Class: "remote", Format: "generic"}, true},
		"a write that asked no trash": {local, false},
	} {
		if raw, err := s.overwriteEntry(c.repo, c.asked, op, "a", replaced, actor); raw != nil || err != nil {
			t.Errorf("%s: entry %s, %v", name, raw, err)
		}
	}
	for spec, want := range map[*CommitSpec]bool{
		{TrashReplaced: true, Origin: OriginUpload}:                  true,
		{TrashReplaced: false, Origin: OriginUpload}:                 false,
		{TrashReplaced: true, Origin: OriginFill}:                    false,
		{TrashReplaced: true, Origin: OriginUpload, generated: true}: false,
	} {
		if got := spec.journalsOverwrite(); got != want {
			t.Errorf("journalsOverwrite of %+v = %v", *spec, got)
		}
	}
	changed, err := ChangeEntry{Replaced: raw}.raw()
	if err != nil {
		t.Fatal(err)
	}
	for event, withhold := range map[string]bool{
		audit.EventArtifactDeployed: true, audit.EventArtifactCopied: true, audit.EventArtifactMoved: true,
		audit.EventArtifactDeleted: true, audit.EventArtifactRestored: false,
	} {
		h, ok := journal.HandlerFor(event)
		if !ok {
			t.Fatalf("%s has no replay handler", event)
		}
		c := &recordingContent{}
		entry := raw
		if event != audit.EventArtifactDeleted && event != audit.EventArtifactRestored {
			entry = changed // an event that stored a file carries the overwrite as the replaced part of its ChangeEntry
		}
		if _, err := h.Apply(context.Background(), nil, journal.Env{Content: c}, journal.Object{Event: event, Entry: entry}); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: "withhold", false: "lift"}[withhold]; c.called != want {
			t.Errorf("%s: the replay called %q, want %q", event, c.called, want)
		}
	}
}

// A move journals the removal of its source as a person's removal for good (storage.md R-STOR-022, Q-STOR-801): the source's
// artifact.moved carries a ChangeEntry whose removed part names the source's repository, each path and digest, a version's files in one
// entry on its last file, beside the replaced part of an overwrite of the target; the replay withholds both parts, the source's first, and
// reports the second as the first's Also. A remote source journals no removal, and an entry with
// neither part is malformed. Unit, milliseconds, no database.
func TestR_STOR_022_AMoveJournalsTheRemovalOfItsSource(t *testing.T) {
	actor := audit.Actor{Kind: "user", ID: "0192f0c4-0000-7000-8000-0000000000cc", Name: "carol"}
	op := "0192f0c4-0000-7000-8000-000000000003"
	from, to := RepoRef{ID: 21, Class: "local", Format: "huggingface"}, RepoRef{ID: 22, Class: "local", Format: "huggingface"}
	s := &Store{}
	digest := func(b byte) []byte { return []byte(strings.Repeat(string(rune(b)), 32)) }
	removed := []takenFile{
		{row: q.DeleteItemsByIDRow{Path: "models/acme/tiny/c1/config.json", BlobSha256: digest('a'), VersionID: 4}},
		{row: q.DeleteItemsByIDRow{Path: "models/acme/tiny/c1/model.gguf", BlobSha256: digest('b'), VersionID: 4}},
	}
	entries, err := s.removalEntries(who{actor: actor, reason: reasonMove, journal: s.journals(from, true)}, from, removed)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0] != nil || entries[1] == nil {
		t.Fatalf("the version's entry is not on its last file alone: %q", entries)
	}
	replaced, err := s.overwriteEntry(to, true, op, "models/acme/tiny/c1/model.gguf", digest('z'), actor)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ChangeEntry{Removed: entries[1], Replaced: replaced}.raw()
	if err != nil {
		t.Fatal(err)
	}
	var e ChangeEntry
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	src, why := decodeEntry(journal.Object{Entry: e.Removed}, false)
	if why != "" || src.Repository != from.ID || src.Operation != "" || src.ActorID != actor.ID || len(src.Files) != 2 ||
		src.Files[0] != (EntryFile{Path: removed[0].row.Path, SHA256: strings.Repeat("61", 32)}) ||
		src.Files[1] != (EntryFile{Path: removed[1].row.Path, SHA256: strings.Repeat("62", 32)}) {
		t.Fatalf("the source's removal %s: %+v %q", e.Removed, src, why)
	}
	if string(e.Replaced) != string(replaced) {
		t.Errorf("the target's overwrite %s, want %s", e.Replaced, replaced)
	}
	if none, err := (ChangeEntry{}).raw(); none != nil || err != nil {
		t.Errorf("a move with nothing journaled carries %s, %v", none, err)
	}

	h, ok := journal.HandlerFor(audit.EventArtifactMoved)
	if !ok {
		t.Fatal("artifact.moved has no replay handler")
	}
	c := &recordingContent{}
	res, err := h.Apply(context.Background(), nil, journal.Env{Content: c}, journal.Object{Event: audit.EventArtifactMoved, Entry: raw})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.withheld) != 2 || string(c.withheld[0]) != string(e.Removed) || string(c.withheld[1]) != string(replaced) || len(res.Also) != 1 {
		t.Errorf("the replay withheld %q with %d more lines, want the source's removal, then the target's overwrite", c.withheld, len(res.Also))
	}
	for _, entry := range []string{`{}`, `{"removed":null}`, `[1]`} {
		c := &recordingContent{}
		res, err := h.Apply(context.Background(), nil, journal.Env{Content: c}, journal.Object{Event: audit.EventArtifactMoved, Entry: json.RawMessage(entry)})
		if err != nil || res.Outcome != journal.Skipped || !strings.Contains(string(res.Detail), "malformed") || c.called != "" {
			t.Errorf("%s: outcome %s, detail %s, called %q", entry, res.Outcome, res.Detail, c.called)
		}
	}

	remote := RepoRef{ID: 23, Class: "remote", Format: "huggingface"}
	out, err := s.removalEntries(who{actor: actor, reason: reasonMove, journal: s.journals(remote, true)}, remote, removed)
	if err != nil || out[0] != nil || out[1] != nil {
		t.Errorf("a move out of a remote journaled its removal: %q, %v", out, err)
	}
}

// A file that is stored in a local repository of a format that asks for it is journaled on its own event with its path and digest
// (architecture.md Q-ARCH-1523), beside what a move removed and an overwrite replaced; the replay withholds these two first and brings
// the stored file back last. A format that does not ask and a remote's cache journal no stored file.
// Unit, milliseconds, no database.
func TestR_HA_054_AStoredFileIsJournaledForAFormatThatAsksForIt(t *testing.T) {
	actor := audit.Actor{Kind: "user", ID: "0192f0c4-0000-7000-8000-0000000000dd", Name: "dora"}
	digest := []byte(strings.Repeat("\x5a", 32))
	s := &Store{stored: func(f, path string, lead bool) bool { return f == "ansible" || f == "oci" && lead }}
	raw, err := s.storedEntry(RepoRef{ID: 31, Class: "local", Format: "ansible"}, "collections/acme/tools/a.tar.gz", true, digest, actor)
	if err != nil {
		t.Fatal(err)
	}
	e, why := decodeEntry(journal.Object{Entry: raw}, false)
	if why != "" || e.Repository != 31 || e.Operation != "" || e.ActorID != actor.ID || len(e.Files) != 1 ||
		e.Files[0] != (EntryFile{Path: "collections/acme/tools/a.tar.gz", SHA256: strings.Repeat("5a", 32)}) {
		t.Fatalf("entry %s: %+v %q", raw, e, why)
	}
	for name, c := range map[string]struct {
		repo RepoRef
		lead bool
	}{
		"a format that does not ask":                 {RepoRef{ID: 32, Class: "local", Format: "generic"}, true},
		"a remote's cache":                           {RepoRef{ID: 33, Class: "remote", Format: "ansible"}, true},
		"a file its commit's lead names (R-OCI-033)": {RepoRef{ID: 35, Class: "local", Format: "oci"}, false},
	} {
		if raw, err := s.storedEntry(c.repo, "a", c.lead, digest, actor); raw != nil || err != nil {
			t.Errorf("%s: entry %s, %v", name, raw, err)
		}
	}
	removed, replaced := json.RawMessage(`{"repository":1}`), json.RawMessage(`{"repository":2}`)
	whole, err := ChangeEntry{Removed: removed, Replaced: replaced, Stored: raw}.raw()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := journal.HandlerFor(audit.EventArtifactMoved)
	c := &recordingContent{}
	res, err := h.Apply(context.Background(), nil, journal.Env{Content: c}, journal.Object{Event: audit.EventArtifactMoved, Entry: whole})
	if err != nil {
		t.Fatal(err)
	}
	if c.called != "stored" || len(c.withheld) != 2 || len(c.stored) != 1 || string(c.stored[0]) != string(raw) || len(res.Also) != 2 {
		t.Errorf("the replay withheld %q and brought back %q, the last call %q, with %d more lines", c.withheld, c.stored, c.called, len(res.Also))
	}
}

// The files an entry brings back from the trash can (storage.md Q-STOR-792, architecture.md Q-ARCH-1522): a restore's entry takes what its
// own deletion holds, as the backup had it or as the replay withheld it, whole units; where the restored database holds the bytes for
// another deletion the replay withheld, that file alone; never what a person deleted otherwise. A stored file's entry takes one file of
// its path, one the replay withheld before a person's, the newest first, and nothing where the path holds the bytes live. Unit,
// microseconds, no data.
func TestR_HA_054_AnEntryBringsBackWhatItsDeletionHolds(t *testing.T) {
	const opA, opB, opR = "op-a", "op-b", "op-r"
	row := func(id int64, op, of string) q.ReplayFilesAtRow {
		return q.ReplayFilesAtRow{ID: id, Path: "p", Operation: op, ReplayOf: of}
	}
	live := []q.ReplayFilesAtRow{{ID: 9, Path: "p"}}
	for _, c := range []struct {
		name    string
		m       matched
		restore bool
		want    []int64
		whole   bool
	}{
		{"a restore, the deletion is in the backup", matched{trashed: []q.ReplayFilesAtRow{row(1, opA, "")}}, true, []int64{1}, true},
		{"a restore, the replay withheld the deletion", matched{trashed: []q.ReplayFilesAtRow{row(1, opR, opA)}}, true, []int64{1}, true},
		{"a restore, the replay withheld the bytes for another deletion", matched{trashed: []q.ReplayFilesAtRow{row(1, opR, opB)}}, true, []int64{1}, false},
		{"a restore, a person's other deletion holds the bytes", matched{trashed: []q.ReplayFilesAtRow{row(1, opB, "")}}, true, nil, false},
		{"a restore, its own deletion beside another", matched{trashed: []q.ReplayFilesAtRow{row(1, opA, ""), row(2, opR, opB)}}, true, []int64{1}, true},
		{"a restore, the bytes are live", matched{live: live, trashed: []q.ReplayFilesAtRow{row(1, opR, opB)}}, true, nil, false},
		{"a stored file the replay withheld", matched{trashed: []q.ReplayFilesAtRow{row(1, opR, opA), row(2, opB, "")}}, false, []int64{1}, false},
		{"a stored file a person deleted twice", matched{trashed: []q.ReplayFilesAtRow{row(1, opA, ""), row(2, opB, "")}}, false, []int64{2}, false},
		{"a stored file that is live", matched{live: live, trashed: []q.ReplayFilesAtRow{row(1, opA, "")}}, false, nil, false},
		{"a stored file the database does not hold", matched{}, false, nil, false},
	} {
		op := ""
		if c.restore {
			op = opA
		}
		seeds, whole := liftSeeds(c.m, op, c.restore)
		if got := slices.Sorted(maps.Keys(seeds)); !slices.Equal(got, c.want) || whole != c.whole {
			t.Errorf("%s: files %v, whole %t; want %v, %t", c.name, got, whole, c.want, c.whole)
		}
	}
}

// recordingContent is a journal.Content that records which of its methods the replay called last, and the entries Withhold and Stored were
// handed.
type recordingContent struct {
	called           string
	withheld, stored []json.RawMessage
}

func (c *recordingContent) Stored(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	c.called = "stored"
	c.stored = append(c.stored, o.Entry)
	return o.Result(journal.Applied, ""), nil
}

func (c *recordingContent) Withhold(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	c.called = "withhold"
	c.withheld = append(c.withheld, o.Entry)
	return o.Result(journal.Applied, ""), nil
}

func (c *recordingContent) Lift(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	c.called = "lift"
	return o.Result(journal.Applied, ""), nil
}
