package items

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// A removal's batch is cut into entries of at most journalFiles files and about journalBytes of paths, each carried by the last file
// of its slice, and together the entries name every file once (storage.md R-STOR-023, Q-STOR-792). A removal the platform does not
// journal carries none.
func TestR_STOR_023_ARemovalsFilesAreCutIntoEntriesOnTheLastFileOfEachSlice(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	files := func(n, pathLen int) []EntryFile {
		out := make([]EntryFile, n)
		for i := range out {
			p := fmt.Sprintf("d/%06d", i)
			out[i] = EntryFile{Path: p + strings.Repeat("x", max(0, pathLen-len(p))), SHA256: digest}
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
		files   []EntryFile
		carrier []int // the indexes whose file carries an entry
	}{
		{"one file", files(1, 0), []int{0}},
		{"2500 short paths", files(2500, 0), []int{999, 1999, 2499}},
		{"600 paths of 1000 bytes", files(600, 1000), []int{242, 485, 599}},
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

// A platform entry is a claim, not a fact (ha-and-helm.md R-HA-054): one that is no {repository, operation, files} with ids and
// digests, that names more files than a removal writes, or a restore's that names no deletion, is skipped as malformed before the
// replay reads anything; a well-formed one passes.
func TestR_HA_054_AMalformedPlatformEntryIsSkippedBeforeAnythingIsRead(t *testing.T) {
	digest := strings.Repeat("0f", 32)
	op := "0192f0c4-0000-7000-8000-000000000001"
	many := make([]EntryFile, journalFiles+1)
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
		{"a path beyond the bound", entry(FilesEntry{Repository: 1, Files: []EntryFile{{Path: strings.Repeat("p", maxEntryPath+1), SHA256: digest}}}), false},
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
}

// The handlers of artifact.deleted and artifact.restored act through the item store the replay is given; a replay given none reports
// the platform's entries skipped with the reason instead of passing over them as applied (R-HA-054, Q-STOR-792).
func TestR_HA_054_AReplayWithoutAnItemStoreSkipsThePlatformsEntries(t *testing.T) {
	for _, event := range []string{audit.EventArtifactDeleted, audit.EventArtifactRestored} {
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
