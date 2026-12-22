package journal_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/journaltest"
)

// The tests of this file run in memory with entries of a few bytes, all of them together in about 0.01 s.

const entryID = "0192f0c4-7a1e-7c3b-9d2e-5b8f1a2c3d4e"

func object() journal.Object {
	return journal.NewObject(journal.OutboxRow{
		ID: entryID, At: time.Date(2026, 10, 28, 23, 59, 59, 114_000_000, time.UTC), Event: "token.revoked",
		Entry: json.RawMessage(`{"tokenId":"0192f0a1","path":"a&b<c>"}`),
	})
}

func TestR_HA_054_AnEntryIsSignedAndOpened(t *testing.T) {
	a := journaltest.Auth()
	raw := journaltest.Sign(t, a, object())
	if !bytes.Equal(raw, journaltest.Sign(t, a, object())) {
		t.Error("a row shipped twice under one key must give the same bytes")
	}
	got, err := a.Open(raw)
	if err != nil || !got.Same(object()) || got.V != journal.Version || got.Installation != journaltest.Installation || got.KeyID != "2026-10" {
		t.Fatalf("Open = %+v, %v", got, err)
	}
}

// TestR_HA_054_AChangedObjectDoesNotOpen changes every part of a stored object, and takes its signature away.
func TestR_HA_054_AChangedObjectDoesNotOpen(t *testing.T) {
	a := journaltest.Auth("2026-10", "2026-04")
	raw := journaltest.Sign(t, a, object())
	edit := func(old, repl string) []byte {
		if !bytes.Contains(raw, []byte(old)) {
			t.Fatalf("the object lacks %s: %s", old, raw)
		}
		return bytes.Replace(raw, []byte(old), []byte(repl), 1)
	}
	var env struct {
		KeyID, Signed string
		MAC           []byte
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		body []byte
		want journal.Refusal
	}{
		"version":                    {edit(`\"v\":2`, `\"v\":3`), journal.RefusedMismatch},
		"installation":               {edit(journaltest.Installation, "0192f0a1-0000-4000-8000-00000000000b"), journal.RefusedMismatch},
		"id":                         {edit(entryID, strings.Replace(entryID, "4e", "4f", 1)), journal.RefusedMismatch},
		"time":                       {edit("23:59:59.114", "23:59:59.115"), journal.RefusedMismatch},
		"event":                      {edit("token.revoked", "token.created"), journal.RefusedMismatch},
		"entry":                      {edit("0192f0a1\\\"", "0192f0a2\\\""), journal.RefusedMismatch},
		"white space":                {edit(`\"event\":`, `\"event\": `), journal.RefusedMismatch},
		"another key of the ring":    {edit(`"keyId":"2026-10"`, `"keyId":"2026-04"`), journal.RefusedMismatch},
		"a key the ring lacks":       {edit(`"keyId":"2026-10"`, `"keyId":"2025-10"`), journal.RefusedUnknownKey},
		"a key ID no ring can hold":  {edit(`"keyId":"2026-10"`, `"keyId":"../x"`), journal.RefusedUnsigned},
		"no signature":               {edit(`"mac":"`, `"cam":"`), journal.RefusedUnsigned},
		"the signed text alone":      {[]byte(env.Signed), journal.RefusedUnsigned},
		"nothing signed":             {[]byte(`{"keyId":"2026-10","mac":"AAAA","signed":""}`), journal.RefusedUnsigned},
		"not JSON":                   {[]byte("{"), journal.RefusedUnsigned},
		"an object of the form v: 1": {[]byte(`{"v":1,"id":"` + entryID + `","at":"2026-10-28T00:00:00Z","event":"a.b","entry":{}}`), journal.RefusedUnsigned},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := a.Open(c.body)
			var re *journal.RefusedError
			if !errors.As(err, &re) || re.Refusal != c.want || got.ID != "" {
				t.Fatalf("Open = %+v, %v; want %s", got, err, c.want)
			}
		})
	}
	t.Run("the entry of another installation with the same key ring", func(t *testing.T) {
		b, err := journal.NewAuthenticator(journaltest.Ring{"2026-10"}, "0192f0a1-0000-4000-8000-00000000000b")
		if err != nil {
			t.Fatal(err)
		}
		var re *journal.RefusedError
		if _, err := b.Open(raw); !errors.As(err, &re) || re.Refusal != journal.RefusedInstallation {
			t.Fatalf("Open = %v", err)
		}
	})
}

func TestR_HA_054_ARotatedRingOpensTheEntriesOfItsRetiredKey(t *testing.T) {
	raw := journaltest.Sign(t, journaltest.Auth("2026-04"), object())
	if o, err := journaltest.Auth("2026-10", "2026-04").Open(raw); err != nil || o.KeyID != "2026-04" {
		t.Fatalf("with the retired key in the ring: %+v, %v", o, err)
	}
	var re *journal.RefusedError
	if _, err := journaltest.Auth("2026-10").Open(raw); !errors.As(err, &re) || re.Refusal != journal.RefusedUnknownKey || re.KeyID != "2026-04" {
		t.Fatalf("without it: %v", err)
	}
}

func TestR_HA_054_AnEntryThatIsNoEntryIsNotSigned(t *testing.T) {
	for name, change := range map[string]func(*journal.Object){
		"an ID that is no UUID":     func(o *journal.Object) { o.ID = "x" },
		"no time":                   func(o *journal.Object) { o.At = time.Time{} },
		"no event":                  func(o *journal.Object) { o.Event = "" },
		"content that is no object": func(o *journal.Object) { o.Entry = json.RawMessage(`[]`) },
		"content that is not UTF-8": func(o *journal.Object) { o.Entry = json.RawMessage("{\"a\":\"\xff\"}") },
	} {
		t.Run(name, func(t *testing.T) {
			o := object()
			change(&o)
			if _, _, err := journaltest.Auth().Sign(o); err == nil {
				t.Fatal("it was signed")
			}
		})
	}
}

func TestR_HA_054_TheClosingWarningCountsWhatIsMissing(t *testing.T) {
	forged := journal.Unreadable{Key: "k1", Refusal: journal.RefusedMismatch, KeyID: "2026-10"}
	found := forged
	found.EntryFound = true
	for name, c := range map[string]struct {
		list      []journal.Unreadable
		has, lack string
	}{
		"nothing left out":                      {nil, "", "WARNING"},
		"every forged object had its entry":     {[]journal.Unreadable{found}, "1 signature_mismatch", "no signed entry"},
		"one had none":                          {[]journal.Unreadable{found, forged}, "For 1 no signed entry was found", ""},
		"an object that could not be read":      {[]journal.Unreadable{{Key: "k", Reason: "read: denied"}}, "1 object of the revocation journal not readable", ""},
		"unreadable, but the entry was found":   {[]journal.Unreadable{{Key: "k", EntryFound: true}}, "", "WARNING"},
		"entries of a key that was given up on": {[]journal.Unreadable{{Key: "k", Refusal: journal.RefusedUnknownKey, KeyID: "2026-04"}}, "the key 2026-04", "somebody"},
	} {
		t.Run(name, func(t *testing.T) {
			got := journal.ClosingWarning(c.list)
			if !strings.Contains(got, c.has) || (c.lack != "" && strings.Contains(got, c.lack)) {
				t.Errorf("ClosingWarning = %q, want %q and not %q", got, c.has, c.lack)
			}
		})
	}
}
