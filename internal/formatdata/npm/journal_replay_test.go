package npm

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// The events that take and free a number, move a tag and deprecate a version are replayed by npm's handlers; the files follow the
// platform's (Q-NPM-134).
func TestR_NPM_047_TheHandlersAreRegistered(t *testing.T) {
	for _, ev := range []string{
		audit.EventNPMUnpublish, audit.EventNPMVersionRestored, audit.EventNPMDistTagSet, audit.EventNPMDistTagDelete, audit.EventNPMDeprecate,
	} {
		if h, ok := journal.HandlerFor(ev); !ok || h.Domain != "npm" {
			t.Errorf("%s: handler = %+v, %v", ev, h, ok)
		}
	}
}

// What the replay does with a number, by what the restored database holds of it: the unpublish takes every number but one that is taken
// already or whose stored bytes are others, and the restore frees only the number whose tombstone holds the bytes that came back. A
// number the database never held is taken too: the source keeps it taken.
func TestR_NPM_047_TheReplayTakesAndFreesANumberByWhatIsStored(t *testing.T) {
	const a, b = "sha512-AAAA", "sha512-BBBB"
	for _, c := range []struct {
		name                string
		has                 holding
		unpublish, restored journal.Outcome
	}{
		{"nothing of the number", holding{}, journal.Applied, journal.AlreadyInEffect},
		{"stored with the entry's bytes", holding{stored: a}, journal.Applied, journal.AlreadyInEffect},
		{"stored with other bytes", holding{stored: b}, journal.SubjectUnknown, journal.AlreadyInEffect},
		{"taken by the entry's bytes", holding{tombstone: a}, journal.AlreadyInEffect, journal.Applied},
		{"taken by other bytes", holding{tombstone: b}, journal.AlreadyInEffect, journal.SubjectUnknown},
		{"stored and taken", holding{stored: a, tombstone: a}, journal.AlreadyInEffect, journal.Applied},
	} {
		if got := c.has.unpublished(a); got != c.unpublish {
			t.Errorf("%s: npm.unpublish is %v, want %v", c.name, got, c.unpublish)
		}
		if got := c.has.restored(a); got != c.restored {
			t.Errorf("%s: npm.version.restored is %v, want %v", c.name, got, c.restored)
		}
	}
}

// An entry that is not complete is a claim that names nothing; the replay skips it before it reads the database, so a
// forged object cannot reach a statement with an empty or oversized value.
func TestR_NPM_047_AnIncompleteEntryIsSkipped(t *testing.T) {
	long := string(make([]byte, maxEntryText+1))
	good := map[string]any{"repositoryId": 7, "package": "@acme/ui", "version": "1.4.0", "integrity": "sha512-AAAA", "source": "unpublish", "actorId": noActor}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for kk, vv := range good {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	for name, entry := range map[string]any{
		"no repository":    with("repositoryId", 0),
		"negative":         with("repositoryId", -3),
		"no package":       with("package", ""),
		"long package":     with("package", long),
		"no version":       with("version", ""),
		"no integrity":     with("integrity", ""),
		"weak integrity":   with("integrity", "sha1-AAAA"),
		"not an object":    []int{1},
		"wrong type":       with("repositoryId", "seven"),
		"long integrity":   with("integrity", "sha512-"+long),
		"empty":            map[string]any{},
		"integrity as int": with("integrity", 5),
		"no source":        with("source", ""),
		"unknown source":   with("source", "delete"),
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(entry)
			if err != nil {
				t.Fatal(err)
			}
			res, err := replayUnpublish(context.Background(), nil, journal.Env{Now: time.Now()},
				journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000001", At: time.Now(), Event: audit.EventNPMUnpublish, Entry: raw})
			if err != nil || res.Outcome != journal.Skipped {
				t.Fatalf("result %+v, error %v", res, err)
			}
		})
	}
}

// TestR_STOR_023_TheRestoreHandlerIsRegisteredAndChecksItsEntry: npm.version.restored is replayed, and an entry that names
// no repository or an integrity of another kind is skipped before a statement reads it.
func TestR_STOR_023_TheRestoreHandlerIsRegisteredAndChecksItsEntry(t *testing.T) {
	if h, ok := journal.HandlerFor(audit.EventNPMVersionRestored); !ok || h.Domain != "npm" {
		t.Fatalf("handler = %+v, %v", h, ok)
	}
	for _, raw := range []string{
		`{"repositoryId":0,"package":"a","version":"1.0.0","integrity":"sha512-AAAA"}`,
		`{"repositoryId":7,"package":"a","version":"1.0.0","integrity":"sha1-AAAA"}`, `[]`,
	} {
		res, err := replayRestored(context.Background(), nil, journal.Env{Now: time.Now()},
			journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000002", At: time.Now(), Event: audit.EventNPMVersionRestored, Entry: json.RawMessage(raw)})
		if err != nil || res.Outcome != journal.Skipped {
			t.Fatalf("%s: result %+v, error %v", raw, res, err)
		}
	}
}
