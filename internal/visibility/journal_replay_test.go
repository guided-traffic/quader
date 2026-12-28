package visibility

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/journal"
)

func rules(level string, restricted ...string) Rules {
	return Rules{Default: level, Restricted: restricted}
}

// TestR_AUTHZ_036_OnlyWhatNarrowsTheVisibilitySettingsIsJournaled: the entry names a lowered default and a level restricted by the
// change; a raised default and a lifted restriction are named by none (Q-AUTHZ-9160).
func TestR_AUTHZ_036_OnlyWhatNarrowsTheVisibilitySettingsIsJournaled(t *testing.T) {
	for _, c := range []struct {
		name          string
		before, after Rules
		entry         string
	}{
		{"a lowered default", rules(Public), rules(Internal), `{"defaultLowered":"internal"}`},
		{"a raised default", rules(Private), rules(Public), ``},
		{"a level restricted beside one that was", rules(Private, Public), rules(Private, Internal, Public), `{"levelsRestricted":["internal"]}`},
		{"a lifted restriction", rules(Private, Internal, Public), rules(Private, Public), ``},
		{"both", rules(Public), rules(Private, Internal, Public), `{"defaultLowered":"private","levelsRestricted":["internal","public"]}`},
		{"a lowered default and a lifted restriction", rules(Internal, Private), rules(Private), `{"defaultLowered":"private"}`},
	} {
		if got := string(ChangedEvent(Caller{}, c.before, c.after).Journal); got != c.entry {
			t.Errorf("%s: entry %s, want %s", c.name, got, c.entry)
		}
	}
}

// TestR_AUTHZ_036_AReplayedVisibilitySettingOnlyNarrows: what an entry makes of the restored settings. The default never goes up, no
// restriction is lifted but that of private when private has to be the default, and the default is never restricted (Q-AUTHZ-284).
func TestR_AUTHZ_036_AReplayedVisibilitySettingOnlyNarrows(t *testing.T) {
	for _, c := range []struct {
		name  string
		cur   Rules
		entry string
		want  string
		open  bool
	}{
		{"the default goes down", rules(Public), `{"defaultLowered":"internal"}`, "internal []", false},
		{"the default is lower already", rules(Private), `{"defaultLowered":"internal"}`, "private []", false},
		{"a restriction joins the restored ones", rules(Private, Internal), `{"levelsRestricted":["public"]}`, "private [internal public]", false},
		{"the restored default is restricted", rules(Public), `{"levelsRestricted":["public"]}`, "internal [public]", false},
		{"the lowered default is restricted in the restored settings", rules(Public, Internal), `{"defaultLowered":"internal"}`, "private [internal]", false},
		{"private is the default and stays open", rules(Private), `{"levelsRestricted":["private","public"]}`, "private [public]", true},
		{"no level is left for the default", rules(Internal, Private), `{"levelsRestricted":["internal"]}`, "private [internal]", true},
	} {
		var n narrowing
		if err := json.Unmarshal([]byte(c.entry), &n); err != nil || !n.valid() {
			t.Fatalf("%s: %v", c.name, err)
		}
		next, open := n.apply(c.cur)
		if got := fmt.Sprint(next.Default, " ", next.Restricted); got != c.want || open != c.open {
			t.Errorf("%s: %s, private open %v; want %s, %v", c.name, got, open, c.want, c.open)
		}
		if Above(next.Default, c.cur.Default) || next.IsRestricted(next.Default) {
			t.Errorf("%s: %v of %v", c.name, next, c.cur)
		}
		if again, _ := n.apply(next); fmt.Sprint(again) != fmt.Sprint(next) {
			t.Errorf("%s: a second replay changes %v to %v", c.name, next, again)
		}
	}
	for _, entry := range []string{`{}`, `{"defaultLowered":"open"}`, `{"levelsRestricted":["public","x"]}`, `{"defaultLowered":"x","levelsRestricted":["public"]}`, `{"levelsRestricted":"public"}`} {
		o := journal.Object{Entry: json.RawMessage(entry)}
		if r, err := replaySettings(t.Context(), nil, journal.Env{}, o); err != nil || r.Outcome != journal.Skipped {
			t.Errorf("%s: %v %v, want skipped as malformed", entry, r, err)
		}
	}
}
