package audit

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

func TestR_OPS_014_RegistryRules(t *testing.T) {
	good := EventType{Name: "rtest.thing.created", Category: CategorySystem, Mode: Transactional, Schema: `{"type":"object"}`}
	cases := []struct {
		name string
		mut  func(*EventType)
	}{
		{"entry rule without the journal flag", func(e *EventType) { e.Entry = EntryRequired }},
		{"optional entry outside the shared types", func(e *EventType) { e.Journal = JournalRevocation; e.Entry = EntryOptional }},
		{"schema is not JSON", func(e *EventType) { e.Schema = `{` }},
		{"schema is not an object", func(e *EventType) { e.Schema = `[]` }},
		{"array without maxItems", func(e *EventType) {
			e.Schema = `{"type":"object","properties":{"files":{"type":"array","items":{"type":"string"}}}}`
		}},
		{"array above 1000 items", func(e *EventType) {
			e.Schema = `{"type":"object","properties":{"files":{"type":"array","maxItems":1001}}}`
		}},
		{"nested array without maxItems", func(e *EventType) {
			e.Schema = `{"type":"object","properties":{"a":{"type":"object","properties":{"b":{"type":["null","array"]}}}}}`
		}},
	}
	for _, c := range cases {
		t.Run("R-OPS-014 "+c.name, func(t *testing.T) {
			e := good
			c.mut(&e)
			defer func() {
				if recover() == nil {
					t.Fatal("Register did not panic")
				}
			}()
			Register(e)
		})
	}
	t.Run("R-OPS-014 a flagged type defaults to a required entry and bounded arrays pass", func(t *testing.T) {
		t.Cleanup(func() { unregister("rtest.access.revoked") }) // a repeated run registers it again (F-106)
		Register(EventType{
			Name: "rtest.access.revoked", Category: CategoryToken, Mode: Transactional, Journal: JournalRevocation,
			Schema: `{"type":"object","properties":{"ids":{"type":"array","maxItems":1000}}}`,
		})
		got, ok := Lookup("rtest.access.revoked")
		if !ok || got.Entry != EntryRequired {
			t.Fatalf("entry rule = %q", got.Entry)
		}
	})
	t.Run("R-OPS-016 the audit.* types are registered", func(t *testing.T) {
		got, ok := Lookup(AuditExported)
		if !ok || got.Mode != Transactional || got.Journal != NoJournal {
			t.Fatalf("audit.exported = %+v", got)
		}
	})
}

func TestR_OPS_014_JournalEntryRules(t *testing.T) {
	required := EventType{Name: "x.y", Journal: JournalRevocation, Entry: EntryRequired}
	optional := EventType{Name: "package.published", Journal: JournalRevocation, Entry: EntryOptional}
	plain := EventType{Name: "x.z"}
	entry := json.RawMessage(`{"token":"01"}`)

	if _, err := journalEntry(required, Event{}); !errors.Is(err, ErrJournalEntryRequired) {
		t.Errorf("required without entry: %v", err)
	}
	if e, err := journalEntry(required, Event{Journal: entry}); err != nil || string(e) != string(entry) {
		t.Errorf("required with entry: %s, %v", e, err)
	}
	if e, err := journalEntry(optional, Event{}); err != nil || e != nil {
		t.Errorf("optional without entry: %s, %v", e, err)
	}
	if e, err := journalEntry(optional, Event{Journal: entry}); err != nil || e == nil {
		t.Errorf("optional with entry: %s, %v", e, err)
	}
	if _, err := journalEntry(plain, Event{Journal: entry}); !errors.Is(err, ErrJournalNotAllowed) {
		t.Errorf("entry on an unflagged type: %v", err)
	}
	if e, err := journalEntry(plain, Event{}); err != nil || e != nil {
		t.Errorf("unflagged without entry: %s, %v", e, err)
	}
	if _, err := journalEntry(required, Event{Journal: json.RawMessage(`"x"`)}); !errors.Is(err, ErrInvalidEvent) {
		t.Errorf("entry that is no object: %v", err)
	}
}

func TestR_OPS_015_RowMapping(t *testing.T) {
	typ := EventType{Name: "repository.created", Category: CategoryRepository}
	at := time.Date(2026, 10, 29, 12, 0, 0, 123_000_000, time.UTC)
	ev := Event{
		Type: "repository.created", Actor: Actor{Kind: "break_glass", ID: "5F0E1111-2222-4333-8444-555566667777", Name: "root", TokenID: "not-a-uuid", AuthMethod: "basic"},
		Source:  Source{ClientAddr: "[2001:db8::1]:443", UserAgent: "npm/11", TraceID: "abc"},
		Subject: Subject{Kind: "repository", Name: "npm-local"},
	}
	r, err := toRow(typ, ev, "id", at, "pod-1")
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case r.ActorType != "breakglass", r.ActorID != "5f0e1111-2222-4333-8444-555566667777", r.TokenID != "":
		t.Errorf("actor = %+v", r)
	case r.SourceIP != "2001:db8::1", r.Repository != "npm-local", r.ResourceID != "npm-local", r.Outcome != "success":
		t.Errorf("row = %+v", r)
	case string(r.Details) != "{}", r.At != "2026-10-29T12:00:00.123Z", r.Replica != "pod-1":
		t.Errorf("row = %+v", r)
	}
	if r, _ := toRow(typ, ev, "id", time.Time{}, ""); r.At != "" {
		t.Errorf("a zero time must stay empty so that the database decides: %q", r.At)
	}
	if _, err := toRow(typ, Event{Type: typ.Name}, "id", at, ""); !errors.Is(err, ErrInvalidEvent) {
		t.Errorf("missing actor kind: %v", err)
	}
	if _, err := toRow(typ, Event{Actor: Actor{Kind: "user"}, Outcome: "weird"}, "id", at, ""); !errors.Is(err, ErrInvalidEvent) {
		t.Errorf("bad outcome: %v", err)
	}
	// Q-AUTH-402: a warning is an outcome of its own, stored as written.
	if r, err := toRow(typ, Event{Actor: Actor{Kind: "user"}, Outcome: Warning}, "id", at, ""); err != nil || r.Outcome != "warning" {
		t.Errorf("warning: %q %v", r.Outcome, err)
	}
	if _, err := toRow(typ, Event{Actor: Actor{Kind: "user"}, Details: json.RawMessage(`"s"`)}, "id", at, ""); !errors.Is(err, ErrInvalidEvent) {
		t.Errorf("details that are no object: %v", err)
	}
}

func TestR_OPS_015_TextIsBoundedAndHasNoNUL(t *testing.T) {
	typ := EventType{Name: "a.b", Category: CategorySystem}
	r, err := toRow(typ, Event{Actor: Actor{Kind: "user", Name: "a\x00b"}, Source: Source{UserAgent: strings.Repeat("é", 5000)}}, "id", time.Now(), "")
	if err != nil {
		t.Fatal(err)
	}
	if r.ActorName != "ab" || len(r.UserAgent) > maxLongTxt || !strings.HasSuffix(r.UserAgent, "é") {
		t.Errorf("name %q, user agent of %d bytes", r.ActorName, len(r.UserAgent))
	}
}

// TestR_OPS_015_DetailsAreCleanedAndAJournalEntryIsRefused: text the table refuses becomes U+FFFD in an event's details, also where the
// scrubber wrote them anew and within the bound of the cleaned bytes; a journal entry with such text fails its change as an invalid event.
// Unit, bytes and one document of 1 MiB, a few milliseconds.
func TestR_OPS_015_DetailsAreCleanedAndAJournalEntryIsRefused(t *testing.T) {
	typ := EventType{Name: "rtest.x", Category: CategorySystem, Journal: JournalRevocation}
	details := func(doc string) (string, error) {
		r, err := toRow(typ, Event{Actor: Actor{Kind: "user"}, Details: json.RawMessage(doc)}, "id", time.Now(), "")
		return string(r.Details), err
	}
	for in, want := range map[string]string{
		`{"path":"a\u0000b"}`:                                `{"path":"a\ufffdb"}`,
		`{"path":"a\u0000b","t":"qdr_pat_0123456789abcdef"}`: `{"path":"a\ufffdb","t":"qdr_pat_[REDACTED]"}`,
		`{"path":"a\ud83d"}`:                                 `{"path":"a\ufffd"}`,
		`{"path":"a\nb"}`:                                    `{"path":"a\nb"}`,
	} {
		if got, err := details(in); err != nil || got != want {
			t.Errorf("details %s are stored as %s (%v), want %s", in, got, err, want)
		}
	}
	if _, err := details(`{"p":"` + strings.Repeat("a\xff", MaxDocument/2-8) + `"}`); !errors.Is(err, ErrInvalidEvent) {
		t.Errorf("details above the bound once cleaned: %v, want ErrInvalidEvent", err)
	}
	if e, err := journalEntry(typ, Event{Journal: json.RawMessage(`{"path":"a\u0000b"}`)}); !errors.Is(err, ErrInvalidEvent) || e != nil {
		t.Errorf("a journal entry the database cannot store: %s, %v, want ErrInvalidEvent", e, err)
	}
}

func TestR_OPS_015_IDsAreUUIDv7AndCarryTheirTime(t *testing.T) {
	at := time.Date(2026, 10, 29, 12, 0, 0, 5_000_000, time.UTC)
	id := newID(at)
	got, ok := idTime(id)
	if !ok || !got.Equal(at) {
		t.Fatalf("idTime(%s) = %v, %v", id, got, ok)
	}
	if _, ok := idTime("5f0e1111-2222-4333-8444-555566667777"); ok {
		t.Error("a version 4 UUID carries no time")
	}
	if _, ok := idTime("nope"); ok {
		t.Error("a malformed id carries no time")
	}
	if a, b := newID(at), newID(at); a == b {
		t.Error("two IDs collide")
	}
}

func TestR_OPS_017_ExportRange(t *testing.T) {
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		from, to time.Time
		ok       bool
	}{
		"both bounds":    {from, from.Add(24 * time.Hour), true},
		"400 days":       {from, from.Add(MaxExportRange), true},
		"401 days":       {from, from.Add(MaxExportRange + time.Hour), false},
		"missing to":     {from, time.Time{}, false},
		"missing from":   {time.Time{}, from, false},
		"to before from": {from, from.Add(-time.Hour), false},
		"empty range":    {from, from, false},
	} {
		t.Run("R-OPS-017 "+name, func(t *testing.T) {
			err := CheckExportRange(c.from, c.to)
			if (err == nil) != c.ok {
				t.Fatalf("err = %v", err)
			}
			if err != nil && errs.KindOf(err) != errs.Invalid {
				t.Errorf("kind = %v", errs.KindOf(err))
			}
		})
	}
}

// The events of one operation share the transaction's occurred_at, so their order in the listing and the export is
// the order of their IDs (R-OPS-017): IDs created in one millisecond sort in creation order.
func TestR_OPS_017_IDsOfOneProcessSortInCreationOrder(t *testing.T) {
	at := time.Date(2026, 10, 29, 12, 0, 0, 5_000_000, time.UTC)
	idStream.mu.Lock()
	idStream.ms, idStream.counter = 0, 0 // other tests built IDs for clocks of their own
	idStream.mu.Unlock()
	prev := newID(at)
	for i := 0; i < 20000; i++ {
		next := newID(at)
		if next <= prev {
			t.Fatalf("id %d (%s) does not sort after its predecessor (%s)", i, next, prev)
		}
		got, ok := idTime(next)
		if !ok || got.Before(at) || got.After(at.Add(time.Minute)) {
			t.Fatalf("id %s carries %v, asked for %v", next, got, at)
		}
		prev = next
	}
	old := at.Add(-time.Hour)
	if got, ok := idTime(newID(old)); !ok || !got.Equal(old) {
		t.Errorf("an event of an hour ago carries %v, want %v", got, old)
	}
}

// unregister removes a type a test registered, so the test can run again in the same process.
func unregister(name string) {
	reg.mu.Lock()
	delete(reg.by, name)
	reg.mu.Unlock()
}

// TestR_OPS_013_DetailsAreScrubbed: a Quader token, an Authorization value, the user information and a signed query value in an event's
// details are replaced before the row is built, at any depth; numbers keep their text, and details without a trigger are stored byte for
// byte.
func TestR_OPS_013_DetailsAreScrubbed(t *testing.T) {
	stored := func(doc string) string {
		t.Helper()
		r, err := toRow(EventType{Name: "rtest.x"}, Event{Actor: Actor{Kind: "user"}, Details: json.RawMessage(doc)}, "id", time.Now(), "")
		if err != nil {
			t.Fatal(err)
		}
		return string(r.Details)
	}
	got := stored(`{"n":12345678901234567890,"a":{"b":["Bearer abcdefghijklmn","x"]},"t":"qdr_pat_0123456789abcdef","u":"https://u:pw@host/p?token=s3cret&q=npm","h":"<a&b>"}`)
	for _, secret := range []string{"abcdefghijklmn", "0123456789abcdef", "u:pw", "s3cret"} {
		if strings.Contains(got, secret) {
			t.Errorf("the details keep %q: %s", secret, got)
		}
	}
	for _, kept := range []string{`12345678901234567890`, `q=npm`, `<a&b>`, `"x"`} {
		if !strings.Contains(got, kept) {
			t.Errorf("the details lost %q: %s", kept, got)
		}
	}
	if plain := `{"tokenId":"7f0c", "credential":"pat"}`; stored(plain) != plain {
		t.Errorf("details without a trigger = %s, want them as written", stored(plain))
	}
}

// TestR_HA_054_AJournalEntryIsStoredAsItsProducerWroteIt: the writer returns every string of an entry as it came, one for each rule of
// the scrubber among them (R-OPS-013 rule 3), in a member, in an object and in a list, while the details of the same document are
// scrubbed; an entry above the bound fails its change. Unit, bytes and one document of 1 MiB, a few milliseconds.
func TestR_HA_054_AJournalEntryIsStoredAsItsProducerWroteIt(t *testing.T) {
	typ := EventType{Name: "rtest.x", Category: CategorySystem, Journal: JournalRevocation}
	for rule, s := range map[string]string{
		"token":           "qdr_pat_" + "0123456789abcdef",
		"hub token":       "hf_" + "qdrpat0123456789abcdef",
		"bearer":          "Bearer abcdefghijklmn",
		"basic":           "Basic dXNlcjpwYXNzd29yZA==",
		"provider token":  "glpat" + "-0123456789abcdefghij",
		"user info":       "https://u:pw@host.example/p",
		"address":         "https://host.example/p?key=value",
		"query parameter": "/p?token=value",
		"download grant":  "/p?qdr_sig=value",
		"login poll":      "/auth/cli/0123456789abcdef",
		"login callback":  "/auth/oidc/idp/callback?code=value",
		"logout hint":     "/logout?id_token_hint=value",
		"handover":        "Quader-Bastion-Handover: 0123456789abcdef",
	} {
		if observability.Scrub(s) == s {
			t.Errorf("%s: the scrubber leaves %q, so the case shows nothing", rule, s)
		}
		doc, err := json.Marshal(map[string]any{"name": s, "after": map[string]any{"names": []string{"plain", s}}, "n": json.Number("12345678901234567890")})
		if err != nil {
			t.Fatal(err)
		}
		ev := Event{Actor: Actor{Kind: "user"}, Details: doc, Journal: doc}
		if e, err := journalEntry(typ, ev); err != nil || string(e) != string(doc) {
			t.Errorf("%s: the entry is stored as %s (%v), want %s", rule, e, err, doc)
		}
		if r, err := toRow(typ, ev, "id", time.Now(), ""); err != nil || strings.Count(string(r.Details), observability.RedactedValue) != 2 {
			t.Errorf("%s: the details are stored as %s (%v), want both strings scrubbed", rule, r.Details, err)
		}
	}
	big := json.RawMessage(`{"p":"` + strings.Repeat("a", MaxDocument) + `"}`)
	if e, err := journalEntry(typ, Event{Journal: big}); !errors.Is(err, ErrInvalidEvent) || e != nil {
		t.Errorf("an entry above the bound: %d bytes, %v, want ErrInvalidEvent", len(e), err)
	}
}
