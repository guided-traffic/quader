package items

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/replay"
	"github.com/guided-traffic/quader/internal/meta"
)

// A version too large for one entry is cut into parts that name each other, and the replay withholds them together (storage.md
// R-STOR-022, Q-STOR-805; backup-and-restore.md Q-BAK-138): with the bounds lowered to 3 files, a version of 7 files between two versions
// of one file each is cut into three parts, the first holding the version before it, and the version after stands alone. The replayer
// hands the item store the three parts once, whatever order the journal lists them in, as one entry of 8 files, and gives each part a
// line; a move whose source's removal is cut so is withheld the same way. A group the journal does not hold whole is reported skipped
// and withholds nothing, and a part whose files are not its sum joins no group. Unit, milliseconds, 9 paths of a few bytes.
func TestR_STOR_022_AVersionCutIntoPartsIsReplayedWhole(t *testing.T) {
	digest := strings.Repeat("cd", 32)
	var files []entryFile
	add := func(version int64, n int) {
		for range n {
			files = append(files, entryFile{EntryFile: EntryFile{Path: fmt.Sprintf("m/%02d", len(files)), SHA256: digest}, version: version})
		}
	}
	add(4, 1)
	add(9, 7)
	add(5, 1)
	base := FilesEntry{Repository: 3, ActorID: "0192f0c4-0000-7000-8000-0000000000dd"}
	out, err := cutWithin(entryBounds{files: 2, bytes: 1 << 20, maxFiles: 3, maxBytes: 1 << 20}, true, base, files)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	var objs []journal.Object
	var parts []int
	for i, raw := range out {
		if raw == nil {
			continue
		}
		var e FilesEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		if len(e.Files) > 3 {
			t.Errorf("an entry of %d files passes the bound of 3", len(e.Files))
		}
		if e.Part != nil {
			parts = append(parts, e.Part.I)
			if len(e.Part.Sums) != 3 || e.Part.Sums[e.Part.I-1] != filesSum(e.Files) {
				t.Errorf("part %d names the sums %v", e.Part.I, e.Part.Sums)
			}
		}
		objs = append(objs, journal.Object{V: 1, ID: fmt.Sprintf("0192f0c4-0000-7000-8000-%012d", i), At: at, Event: audit.EventArtifactDeleted, Entry: raw})
	}
	if fmt.Sprint(parts) != "[1 2 3]" || len(objs) != 4 {
		t.Fatalf("%d entries with the parts %v, want three parts and one entry alone", len(objs), parts)
	}
	run := func(t *testing.T, objs []journal.Object) (*partsContent, *journal.Summary) {
		t.Helper()
		c := &partsContent{}
		sum, err := replay.New(replay.Options{
			DB: txRunner{}, Reader: listReader(objs), Content: c,
			Newest: func(context.Context) (time.Time, bool, error) { return at, false, nil },
		}).Replay(context.Background(), journal.ReplayOptions{RestoredTo: at.Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		return c, sum
	}

	t.Run("the parts are withheld once, together", func(t *testing.T) {
		// The parts of one removal come in the order their carriers' events were recorded, not by place: the group waits for its last.
		c, sum := run(t, []journal.Object{objs[2], objs[3], objs[0], objs[1]})
		if fmt.Sprint(c.sizes) != "[1 8]" {
			t.Errorf("Withhold was handed entries of %v files, want the version alone, then the group's 8 once", c.sizes)
		}
		if sum.Counts[journal.Applied] != 4 || len(sum.Results) != 4 {
			t.Errorf("results %+v, want a line per entry", sum.Results)
		}
	})
	t.Run("a group the journal does not hold whole is skipped", func(t *testing.T) {
		c, sum := run(t, []journal.Object{objs[0], objs[2], objs[3]})
		if fmt.Sprint(c.sizes) != "[1]" || sum.Counts[journal.Skipped] != 2 || sum.Counts[journal.Applied] != 1 {
			t.Errorf("Withhold handed %v, counts %v", c.sizes, sum.Counts)
		}
	})
	t.Run("a part whose files are not its sum joins no group", func(t *testing.T) {
		var e FilesEntry
		if err := json.Unmarshal(objs[1].Entry, &e); err != nil {
			t.Fatal(err)
		}
		e.Files[0].Path = "m/other" // a forged copy of the second place, beside the genuine one
		forged := objs[1]
		forged.ID = "0192f0c4-0000-7000-8000-0000000000ff"
		forged.Entry, _ = json.Marshal(e)
		c, _ := run(t, append(slices.Clone(objs), forged))
		if fmt.Sprint(c.sizes) != "[8 1 3]" {
			t.Errorf("Withhold was handed entries of %v files, want the genuine group's 8, then each entry alone", c.sizes)
		}
	})
	t.Run("a move's removal cut into parts is withheld together", func(t *testing.T) {
		var moved []journal.Object
		for _, o := range objs[:3] {
			m := o
			m.Event = audit.EventArtifactMoved
			m.Entry, _ = ChangeEntry{Removed: o.Entry}.raw()
			moved = append(moved, m)
		}
		c, sum := run(t, moved)
		if fmt.Sprint(c.sizes) != "[8]" || sum.Counts[journal.Applied] != 3 {
			t.Errorf("Withhold was handed entries of %v files, counts %v", c.sizes, sum.Counts)
		}
	})
}

// partsContent is a journal.Content that records the number of files of each entry Withhold was handed, a group's parts together.
type partsContent struct{ sizes []int }

func (c *partsContent) Withhold(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	e, why := decodeEntry(o, false)
	if why != "" {
		return o.Malformed(why), nil
	}
	c.sizes = append(c.sizes, len(e.Files))
	return o.Result(journal.Applied, ""), nil
}

func (c *partsContent) Stored(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	return o.Result(journal.Applied, ""), nil
}

func (c *partsContent) Lift(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	return o.Result(journal.Applied, ""), nil
}

// listReader is a journal.Reader of the objects given, in their order.
type listReader []journal.Object

func (l listReader) Entries(context.Context, time.Time) ([]journal.Object, []journal.Unreadable, error) {
	return l, nil, nil
}

// txRunner runs a transaction function without a database.
type txRunner struct{}

func (txRunner) InTx(_ context.Context, fn func(meta.Tx) error) error { return fn(nil) }
