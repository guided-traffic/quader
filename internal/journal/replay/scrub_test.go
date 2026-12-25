package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
)

// TestR_OPS_013_WhatAReplayReportsIsScrubbed: a journal entry holds what its producer wrote, so the subject, the detail and the note of
// a result, a further result's too, and the key and the reason of an object left out pass the scrubber before the replay prints them or
// puts them into its summary; a subject without a secret is printed as it is. Unit, bytes, a few milliseconds.
func TestR_OPS_013_WhatAReplayReportsIsScrubbed(t *testing.T) {
	const secret = "0123456789abcdef"
	token := "qdr_pat_" + secret
	journal.Register(journal.Handler{
		Domain: "test", Events: []string{"scrubtest.secret", "scrubtest.plain", "scrubtest.broken"},
		Apply: func(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
			switch o.Event {
			case "scrubtest.plain":
				return o.Result(journal.Applied, "web/npm-local @acme/lib"), nil
			case "scrubtest.broken":
				r := o.Result(journal.Suspended, "web/broken")
				r.Detail = json.RawMessage(`{"name":` + token)
				return r, nil
			}
			r := o.Result(journal.Suspended, "web/"+token)
			r.Detail, _ = json.Marshal(map[string]any{"entry": map[string]any{"names": []string{token}}})
			r.Note = "the name " + token + " is held"
			further := o.Result(journal.Suspended, token)
			further.Detail, _ = json.Marshal(map[string]string{"reason": token})
			r.Also = []journal.Result{further}
			return r, nil
		},
	})
	s := &memStore{objs: map[string][]byte{}}
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	put(t, s, 1, now.Add(time.Second), "scrubtest.secret")
	put(t, s, 2, now.Add(2*time.Second), "scrubtest.plain")
	put(t, s, 3, now.Add(3*time.Second), "scrubtest.broken")
	s.objs[journal.ListPrefix(prefix)+"2026/10/28/"+token+".json"] = []byte("{}")
	var out bytes.Buffer
	sum, err := New(Options{DB: &fakeRunner{}, Reader: reader(s, now)}).Replay(t.Context(), journal.ReplayOptions{RestoredTo: now, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	report, err := json.Marshal(sum)
	if err != nil {
		t.Fatal(err)
	}
	for what, text := range map[string]string{"output": out.String(), "report": string(report)} {
		if strings.Contains(text, secret) {
			t.Errorf("the %s holds the token:\n%s", what, text)
		}
		if n := strings.Count(text, "qdr_pat_"+observability.RedactedValue); n < 6 {
			t.Errorf("the %s names %d redacted values, want the two subjects, the two details, the note and the object's key:\n%s", what, n, text)
		}
	}
	if want := `"scrubtest.plain" "web/npm-local @acme/lib" ` + id(2) + " applied\n"; !strings.Contains(out.String(), want) {
		t.Errorf("the output lacks %q:\n%s", want, out.String())
	}
	if sum.Counts[journal.Suspended] != 3 || sum.Counts[journal.Applied] != 1 || sum.Counts[journal.Skipped] != 1 {
		t.Errorf("counts = %v, want 3 suspended, 1 applied, 1 skipped", sum.Counts)
	}
}
