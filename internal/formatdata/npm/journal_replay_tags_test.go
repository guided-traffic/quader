package npm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// What the replay does with a dist-tag and a deprecation, by what the restored database holds of the version: it repeats an act only on a
// version that is served with the entry's bytes, and a repeat of what is there already changes nothing.
func TestR_NPM_047_ATagAndADeprecationAreRepeatedOnlyOnTheEntrysBytes(t *testing.T) {
	const a, b = "sha512-AAAA", "sha512-BBBB"
	message, none := "do not use", ""
	set := packageEntry{Version: "1.1.0", Integrity: a, Tag: "latest"}
	deprecate, clear := packageEntry{Integrity: a, Message: &message}, packageEntry{Integrity: a, Message: &none}
	for _, c := range []struct {
		name                  string
		has                   holding
		tag                   string
		message               string
		set, deprecate, clear journal.Outcome
	}{
		{"served, the tag elsewhere", holding{stored: a}, "1.2.0", "", journal.Applied, journal.Applied, journal.AlreadyInEffect},
		{"served, no such tag", holding{stored: a}, "", "old", journal.Applied, journal.Applied, journal.Applied},
		{"served, as the entry says", holding{stored: a}, "1.1.0", message, journal.AlreadyInEffect, journal.AlreadyInEffect, journal.Applied},
		{"other bytes", holding{stored: b}, "1.2.0", "", journal.SubjectUnknown, journal.SubjectUnknown, journal.SubjectUnknown},
		{"not stored", holding{}, "1.2.0", "", journal.SubjectUnknown, journal.SubjectUnknown, journal.SubjectUnknown},
		{"withheld by its tombstone", holding{stored: a, tombstone: a}, "1.2.0", "", journal.SubjectUnknown, journal.SubjectUnknown, journal.SubjectUnknown},
	} {
		if got := c.has.tagSet(set, c.tag); got != c.set {
			t.Errorf("%s: npm.dist_tag.set is %v, want %v", c.name, got, c.set)
		}
		if got := c.has.deprecated(deprecate, c.message); got != c.deprecate {
			t.Errorf("%s: npm.deprecate is %v, want %v", c.name, got, c.deprecate)
		}
		if got := c.has.deprecated(clear, c.message); got != c.clear {
			t.Errorf("%s: npm.deprecate that clears is %v, want %v", c.name, got, c.clear)
		}
	}
}

// An entry no act could have written is skipped before the replay reads the database.
func TestR_NPM_047_AnEntryOfNoTagAndNoMessageIsSkipped(t *testing.T) {
	const version = `"repositoryId":7,"package":"a","version":"1.0.0","integrity":"sha512-AAAA"`
	for _, c := range []struct{ event, entry string }{
		{audit.EventNPMDistTagSet, `{` + version + `}`},
		{audit.EventNPMDistTagSet, `{` + version + `,"tag":"1.x"}`},
		{audit.EventNPMDistTagSet, `{` + version + `,"tag":"` + strings.Repeat("a", 129) + `"}`},
		{audit.EventNPMDistTagSet, `{"repositoryId":7,"package":"a","version":"1.0.0","tag":"beta"}`},
		{audit.EventNPMDistTagSet, `{"repositoryId":7,"package":"a","integrity":"sha512-AAAA","tag":"beta"}`},
		{audit.EventNPMDistTagDelete, `{"repositoryId":7,"package":"a"}`},
		{audit.EventNPMDistTagDelete, `{"repositoryId":7,"package":"a","tag":"latest"}`},
		{audit.EventNPMDistTagDelete, `{"repositoryId":0,"package":"a","tag":"beta"}`},
		{audit.EventNPMDeprecate, `{` + version + `}`},
		{audit.EventNPMDeprecate, `{` + version + `,"message":7}`},
		{audit.EventNPMDeprecate, `{` + version + `,"message":"` + strings.Repeat("ä", maxMessage+1) + `"}`},
		{audit.EventNPMDeprecate, `{"repositoryId":7,"package":"a","version":"1.0.0","message":"x"}`},
	} {
		h, ok := journal.HandlerFor(c.event)
		if !ok {
			t.Fatalf("%s has no handler", c.event)
		}
		res, err := h.Apply(context.Background(), nil, journal.Env{Now: time.Now()},
			journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000003", At: time.Now(), Event: c.event, Entry: json.RawMessage(c.entry)})
		if err != nil || res.Outcome != journal.Skipped {
			t.Errorf("%s %.80s: result %+v, error %v", c.event, c.entry, res, err)
		}
	}
	// The longest message and a cleared one are entries.
	for _, m := range []string{strings.Repeat("ä", maxMessage), ""} {
		if _, why := decodeEntry(json.RawMessage(`{`+version+`,"message":"`+m+`"}`), audit.EventNPMDeprecate); why != "" {
			t.Errorf("a message of %d bytes: %s", len(m), why)
		}
	}
}
