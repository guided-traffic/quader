package journal

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
)

const id1 = "0192f0c4-7a1e-7c3b-9d2e-5b8f1a2c3d4e"

func row() OutboxRow {
	return OutboxRow{
		ID: id1, At: time.Date(2026, 10, 28, 23, 59, 59, 114_000_000, time.UTC), Event: "token.revoked",
		Entry: json.RawMessage(`{"tokenId":"0192f0a1"}`),
	}
}

type oneKey struct{}

func (oneKey) Active() (string, []byte)     { return "k", []byte("key") }
func (oneKey) Key(id string) ([]byte, bool) { return []byte("key"), id == "k" }

func TestObject(t *testing.T) {
	t.Run("R-HA-054 the key is the UTC day and the entry ID", func(t *testing.T) {
		k := Key("quader", NewObject(row()))
		if k != "quader/_journal/revocations/2026/10/28/"+id1+".json" {
			t.Fatalf("Key = %q", k)
		}
		if got, ok := ParseKey("quader", k); !ok || got != id1 {
			t.Fatalf("ParseKey = %q, %v", got, ok)
		}
		for _, bad := range []string{"quader/_journal/revocations/x.json", "other/_journal/revocations/2026/10/28/" + id1 + ".json", "quader/_journal/revocations/2026/10/28/nope.json"} {
			if _, ok := ParseKey("quader", bad); ok {
				t.Errorf("ParseKey accepted %q", bad)
			}
		}
		if got := Key("", NewObject(row())); !strings.HasPrefix(got, "_journal/revocations/2026/10/28/") {
			t.Fatalf("Key without prefix = %q", got)
		}
	})
	t.Run("R-HA-054 a signed entry of another version is not read", func(t *testing.T) {
		o := NewObject(row())
		o.V, o.Installation = Version+1, "i"
		text, _ := plainJSON(o)
		raw, _ := plainJSON(envelope{KeyID: "k", MAC: mac([]byte("key"), string(text)), Signed: string(text)})
		a, err := NewAuthenticator(oneKey{}, "i")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Open(raw); !errors.Is(err, ErrUnknownVersion) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-HA-054 entries replay in the order of at and id", func(t *testing.T) {
		a := Object{At: time.Unix(10, 0), ID: "b"}
		b := Object{At: time.Unix(10, 0), ID: "c"}
		c := Object{At: time.Unix(11, 0), ID: "a"}
		if !a.Less(b) || !b.Less(c) || c.Less(a) {
			t.Fatal("order")
		}
	})
	t.Run("R-HA-054 DayPrefixes covers the replay window", func(t *testing.T) {
		got := DayPrefixes("quader", time.Date(2026, 10, 28, 23, 58, 0, 0, time.UTC), time.Date(2026, 10, 30, 1, 0, 0, 0, time.UTC))
		if len(got) != 3 || got[0] != "quader/_journal/revocations/2026/10/28/" || got[2] != "quader/_journal/revocations/2026/10/30/" {
			t.Fatalf("DayPrefixes = %v", got)
		}
	})
}

// setCmp is a comparator over sets of strings: after narrows current when it is a subset.
type setCmp struct{}

func (setCmp) Narrows(current, after map[string]bool) bool {
	for k := range after {
		if !current[k] {
			return false
		}
	}
	return true
}

func TestApplyUpdate(t *testing.T) {
	set := func(ks ...string) map[string]bool {
		m := map[string]bool{}
		for _, k := range ks {
			m[k] = true
		}
		return m
	}
	var applied, suspended bool
	act := UpdateActions{
		Apply:   func() error { applied = true; return nil },
		Suspend: func() (json.RawMessage, error) { suspended = true; return json.RawMessage(`{"after":1}`), nil },
	}
	reset := func() { applied, suspended = false, false }
	t.Run("R-HA-054 case 1: the after-state narrows the current state and is applied", func(t *testing.T) {
		reset()
		out, _, err := ApplyUpdate(setCmp{}, set("a", "b"), set("a", "b"), set("a"), act)
		if err != nil || out != Applied || !applied || suspended {
			t.Fatalf("out=%s applied=%v suspended=%v err=%v", out, applied, suspended, err)
		}
	})
	t.Run("R-HA-054 case 2: a change that only added access is skipped", func(t *testing.T) {
		reset()
		out, _, err := ApplyUpdate(setCmp{}, set("a"), set("a"), set("a", "c"), act)
		if err != nil || out != Skipped || applied || suspended {
			t.Fatalf("out=%s applied=%v suspended=%v err=%v", out, applied, suspended, err)
		}
	})
	t.Run("R-HA-054 case 4: a narrowing on top of a broadening is suspended with the after-state", func(t *testing.T) {
		reset()
		// The restored state lacks "x", which the journal says was added and then partly removed: the after-state "y"
		// is not contained in current and does not contain before.
		out, detail, err := ApplyUpdate(setCmp{}, set("a"), set("a", "x"), set("y"), act)
		if err != nil || out != Suspended || !suspended || applied || string(detail) != `{"after":1}` {
			t.Fatalf("out=%s detail=%s applied=%v suspended=%v err=%v", out, detail, applied, suspended, err)
		}
	})
	t.Run("R-HA-054 case 3: an object already within the after-state is in effect, and neither action runs", func(t *testing.T) {
		reset()
		out, detail, err := ApplyUpdate(setCmp{}, set("a"), set("a", "b", "c"), set("a", "b"), act)
		if err != nil || out != AlreadyInEffect || applied || suspended || detail != nil {
			t.Fatalf("out=%s detail=%s applied=%v suspended=%v err=%v", out, detail, applied, suspended, err)
		}
	})
	t.Run("R-HA-054 a narrowing whose after-state lacks something the object grants is suspended", func(t *testing.T) {
		reset()
		out, _, err := ApplyUpdate(setCmp{}, set("a", "x"), set("a", "b", "c"), set("a", "b"), act)
		if err != nil || out != Suspended || applied || !suspended {
			t.Fatalf("out=%s applied=%v suspended=%v err=%v", out, applied, suspended, err)
		}
	})
	t.Run("R-HA-054 case 4 on an object that is switched off already: in effect, and neither action runs", func(t *testing.T) {
		reset()
		off := act
		off.Off = true
		out, detail, err := ApplyUpdate(setCmp{}, set("a", "x"), set("a", "b", "c"), set("a", "b"), off)
		if err != nil || out != AlreadyInEffect || applied || suspended || detail != nil {
			t.Fatalf("out=%s detail=%s applied=%v suspended=%v err=%v", out, detail, applied, suspended, err)
		}
		// The switch decides case 4 alone: what narrows the object's settings is applied to one that is off.
		if out, _, err := ApplyUpdate(setCmp{}, set("a", "b"), set("a", "b"), set("a"), off); err != nil || out != Applied || !applied {
			t.Fatalf("a narrowing of an object that is off: out=%s applied=%v err=%v", out, applied, err)
		}
	})
	t.Run("R-HA-054 a change that only added access is skipped, also when the object is narrower", func(t *testing.T) {
		reset()
		out, _, err := ApplyUpdate(setCmp{}, set("a"), set("a", "b"), set("a", "b", "c"), act)
		if err != nil || out != Skipped || applied || suspended {
			t.Fatalf("out=%s applied=%v suspended=%v err=%v", out, applied, suspended, err)
		}
	})
}

// TestR_HA_054_ASecondPassOverTwoNarrowingsChangesNothing: two narrowings of one object are applied once. Replayed again, or
// replayed once on a database that holds both, they are in effect.
func TestR_HA_054_ASecondPassOverTwoNarrowingsChangesNothing(t *testing.T) {
	type state = map[string]bool
	chain := []state{{"a": true, "b": true, "c": true}, {"a": true, "b": true}, {"a": true}}
	pass := func(object *state) []Outcome {
		var got []Outcome
		for i := 1; i < len(chain); i++ {
			if maps.Equal(*object, chain[i]) { // the domains answer an equal state before they ask the rule (Q-EP-77)
				got = append(got, AlreadyInEffect)
				continue
			}
			out, _, err := ApplyUpdate(setCmp{}, *object, chain[i-1], chain[i], UpdateActions{
				Apply:   func() error { *object = chain[i]; return nil },
				Suspend: func() (json.RawMessage, error) { *object = state{}; return nil, nil },
			})
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, out)
		}
		return got
	}
	last := chain[len(chain)-1]
	restored, holdsBoth := chain[0], last
	if got := pass(&restored); !slices.Equal(got, []Outcome{Applied, Applied}) || !maps.Equal(restored, last) {
		t.Fatalf("first pass: %v, object %v", got, restored)
	}
	want := []Outcome{AlreadyInEffect, AlreadyInEffect}
	if got := pass(&restored); !slices.Equal(got, want) || !maps.Equal(restored, last) {
		t.Errorf("second pass: %v, object %v, want %v and the object unchanged", got, restored, want)
	}
	if got := pass(&holdsBoth); !slices.Equal(got, want) || !maps.Equal(holdsBoth, last) {
		t.Errorf("one pass on the last state: %v, object %v, want %v and the object unchanged", got, holdsBoth, want)
	}
}

func TestRegistry(t *testing.T) {
	// The process-wide registry is filled once; the test registers events no real domain uses.
	h := Handler{
		Domain: "test", Events: []string{"test.one", "test.two"},
		Apply: func(context.Context, meta.Tx, Env, Object) (Result, error) { return Result{Outcome: Applied}, nil },
	}
	Register(h)
	t.Run("R-HA-054 a handler is found by each of its events", func(t *testing.T) {
		for _, e := range []string{"test.one", "test.two"} {
			if got, ok := HandlerFor(e); !ok || got.Domain != "test" {
				t.Errorf("HandlerFor(%s) = %+v, %v", e, got, ok)
			}
		}
		if _, ok := HandlerFor("test.three"); ok {
			t.Error("unknown event has a handler")
		}
	})
	t.Run("R-HA-054 two handlers for one event are a programming error", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		Register(Handler{Domain: "other", Events: []string{"test.two"}, Apply: h.Apply})
	})
	t.Run("R-HA-054 a handler applies an entry or only records it, never neither and never both", func(t *testing.T) {
		Register(Handler{Domain: "test", Events: []string{"test.record"}, Record: true})
		if got, ok := HandlerFor("test.record"); !ok || !got.Record {
			t.Errorf("HandlerFor(test.record) = %+v, %v", got, ok)
		}
		for name, bad := range map[string]Handler{
			"neither": {Domain: "test", Events: []string{"test.neither"}},
			"both":    {Domain: "test", Events: []string{"test.both"}, Record: true, Apply: h.Apply},
		} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("%s: no panic", name)
					}
				}()
				Register(bad)
			}()
		}
	})
}

func TestSummary(t *testing.T) {
	var s Summary
	s.Add(Result{ID: id1, Event: "token.revoked", Outcome: Applied})
	s.Add(Result{ID: id1, Event: "token.revoked", Outcome: Applied})
	s.Add(Result{ID: id1, Event: "npm.unpublish", Outcome: Skipped, Subject: "@a/b@1"})
	if s.Counts[Applied] != 2 || s.Counts[Skipped] != 1 || !strings.Contains(s.Results[2].Line(), "skipped") {
		t.Fatalf("Summary = %+v", s)
	}
}
