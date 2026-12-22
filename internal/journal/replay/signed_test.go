package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/journaltest"
	"github.com/guided-traffic/quader/internal/meta"
)

// The tests of this file run in memory with entries of a few bytes, all of them together in about 0.01 s.

// noon is the point in time they replay from.
var noon = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

func entry(n int) journal.Object {
	return journal.Object{ID: id(n), At: noon.Add(time.Duration(n) * time.Second), Event: "a.b", Entry: []byte(`{}`)}
}

// TestR_HA_054_AnObjectThatDoesNotAuthenticateIsReportedAndNotReplayed: whatever somebody with write access to the bucket puts below
// the journal's prefix is refused with its reason, and the signed entry beside it is replayed.
func TestR_HA_054_AnObjectThatDoesNotAuthenticateIsReportedAndNotReplayed(t *testing.T) {
	signed := journaltest.Sign(t, journaltest.Auth(), entry(1))
	other, err := journal.NewAuthenticator(journaltest.Ring{"2026-10"}, "0192f0a1-0000-4000-8000-00000000000b")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		body []byte
		want journal.Refusal
	}{
		"no signature":                      {[]byte(`{"v":1,"id":"` + id(2) + `","at":"2026-10-28T12:00:02Z","event":"a.b","entry":{}}`), journal.RefusedUnsigned},
		"not JSON":                          {[]byte("{"), journal.RefusedUnsigned},
		"a changed entry":                   {bytes.Replace(signed, []byte("a.b"), []byte("a.c"), 1), journal.RefusedMismatch},
		"the copy of an entry":              {signed, journal.RefusedMisplaced},
		"the entry of another installation": {journaltest.Sign(t, other, entry(2)), journal.RefusedInstallation},
	} {
		t.Run(name, func(t *testing.T) {
			s := &memStore{objs: map[string][]byte{journal.Key(prefix, entry(1)): signed, journal.Key(prefix, entry(2)): c.body}}
			got, bad, err := reader(s, noon).Entries(t.Context(), noon)
			if err != nil || len(got) != 1 || got[0].ID != id(1) || got[0].KeyID != "2026-10" {
				t.Fatalf("Entries = %+v, %v; want the signed entry alone", got, err)
			}
			if len(bad) != 1 || bad[0].Refusal != c.want || bad[0].EntryFound || !strings.HasPrefix(bad[0].Reason, string(c.want)+": ") {
				t.Errorf("refused = %+v, want one %s", bad, c.want)
			}
		})
	}
	t.Run("a key that is no journal key is unreadable", func(t *testing.T) {
		s := &memStore{objs: map[string][]byte{journal.ListPrefix(prefix) + "2026/10/28/readme.txt": []byte("x")}}
		if _, bad, err := reader(s, noon).Entries(t.Context(), noon); err != nil || len(bad) != 1 || bad[0].Refusal != "" {
			t.Errorf("refused = %+v, %v", bad, err)
		}
	})
	t.Run("an object recorded before the replay window concerns no replay", func(t *testing.T) {
		early := entry(2)
		early.ID = idAt(noon.Add(-2*time.Hour), 2)
		s := &memStore{objs: map[string][]byte{journal.Key(prefix, early): journaltest.Sign(t, journaltest.Auth("2026-04"), early)}}
		if got, bad, err := reader(s, noon).Entries(t.Context(), noon); err != nil || len(got) != 0 || len(bad) != 0 {
			t.Errorf("Entries = %v, %v, %v; want nothing", got, bad, err)
		}
	})
	t.Run("an object under a later day is reported, whatever time its ID claims", func(t *testing.T) {
		late := entry(2)
		late.ID, late.At = idAt(noon.Add(-48*time.Hour), 2), noon.Add(24*time.Hour)
		s := &memStore{objs: map[string][]byte{journal.Key(prefix, late): []byte("{}")}}
		if _, bad, err := reader(s, late.At).Entries(t.Context(), noon); err != nil || len(bad) != 1 || bad[0].Refusal != journal.RefusedUnsigned {
			t.Errorf("refused = %+v, %v; want it reported", bad, err)
		}
	})
}

// versionedStore is a store listed with versions; a nil version is one that cannot be read.
type versionedStore struct {
	*memStore
	versions map[string][][]byte
}

func (v *versionedStore) GetAll(_ context.Context, key string, fn func([]byte, error) error) error {
	for _, b := range v.versions[key] {
		var err error
		if b == nil {
			err = errors.New("the version is encrypted with a key of its own")
		}
		if err := fn(b, err); err != nil {
			return err
		}
	}
	return nil
}

// TestR_HA_054_TheSignedEntryUnderAForgedVersionIsReplayed: with version listing, an entry that was overwritten is found under the
// forged versions, one that cannot be read among them, and the forgery is reported (audit finding H2). Two signed copies of one entry,
// which a row shipped again after the active key changed leaves, are one entry and no finding.
func TestR_HA_054_TheSignedEntryUnderAForgedVersionIsReplayed(t *testing.T) {
	key := journal.Key(prefix, entry(1))
	old, renewed := journaltest.Sign(t, journaltest.Auth("2026-04"), entry(1)), journaltest.Sign(t, journaltest.Auth("2026-10"), entry(1))
	if bytes.Equal(old, renewed) {
		t.Fatal("two keys give one signature")
	}
	s := &versionedStore{memStore: &memStore{objs: map[string][]byte{key: nil}}, versions: map[string][][]byte{key: {old, nil, renewed, []byte("{}")}}}
	r := NewReader(journaltest.Auth("2026-10", "2026-04"), s, prefix)
	r.now = func() time.Time { return noon.Add(time.Minute) }
	got, bad, err := r.Entries(t.Context(), noon)
	if err != nil || len(got) != 1 || got[0].ID != id(1) || got[0].Warning != "" {
		t.Fatalf("Entries = %+v, %v; want the entry once, without a warning", got, err)
	}
	if len(bad) != 2 || bad[0].Refusal != "" || bad[1].Refusal != journal.RefusedUnsigned || !bad[0].EntryFound || !bad[1].EntryFound {
		t.Errorf("reported = %+v, want the unreadable and the forged version", bad)
	}
}

// TestR_HA_054_SignedEntriesOfOneIDThatDifferAreEachReplayed: only a holder of the key ring can write them, and no copy may hide
// another.
func TestR_HA_054_SignedEntriesOfOneIDThatDifferAreEachReplayed(t *testing.T) {
	s := &memStore{objs: map[string][]byte{}}
	put(t, s, 1, noon.Add(time.Second), "a.b")
	put(t, s, 1, noon.Add(24*time.Hour), "a.b")
	got, _, err := reader(s, noon.Add(24*time.Hour)).Entries(t.Context(), noon)
	if err != nil || len(got) != 2 || got[0].Warning == "" || got[1].Warning == "" {
		t.Fatalf("Entries = %+v, %v; want both, each with a warning", got, err)
	}
}

// recorded keeps the details of the replay's audit event.
type recorded struct {
	audit.Recorder
	details map[string]json.RawMessage
}

func (r *recorded) RecordTx(_ context.Context, _ meta.Tx, e audit.Event) error {
	return json.Unmarshal(e.Details, &r.details)
}

// TestR_HA_054_AKeyTheRingLacksStopsTheReplayBeforeItsFirstEntry: an entry signed with a key that left the key ring, and one the ring's
// key of that ID did not sign, stop the replay before anything is applied, name the key and how to go on; --without-journal-key leaves
// them out, and the last line says that their revocations are missing.
func TestR_HA_054_AKeyTheRingLacksStopsTheReplayBeforeItsFirstEntry(t *testing.T) {
	applied := 0
	journal.Register(journal.Handler{
		Domain: "test", Events: []string{"signedtest.ok"},
		Apply: func(_ context.Context, _ meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
			applied++
			return o.Result(journal.Applied, "x"), nil
		},
	})
	s := &memStore{objs: map[string][]byte{}}
	put(t, s, 1, noon.Add(time.Second), "signedtest.ok")
	s.objs[journal.Key(prefix, entry(2))] = journaltest.Sign(t, journaltest.Auth("2026-04"), entry(2))
	s.objs[journal.Key(prefix, entry(3))] = []byte("{}")
	for name, c := range map[string]struct {
		ring    journal.Keys
		unknown bool
		reason  journal.Refusal
	}{
		"the ring lacks it":                   {journaltest.Ring{"2026-10"}, true, journal.RefusedUnknownKey},
		"the ring holds another key under it": {renamed{journaltest.Ring{"2026-10"}}, false, journal.RefusedWrongKey},
	} {
		t.Run(name, func(t *testing.T) {
			applied = 0
			auth, err := journal.NewAuthenticator(c.ring, journaltest.Installation)
			if err != nil {
				t.Fatal(err)
			}
			rd := NewReader(auth, s, prefix)
			rd.now = func() time.Time { return noon.Add(time.Minute) }
			rec := &recorded{}
			rp := New(Options{DB: &fakeRunner{}, Reader: rd, Recorder: rec})

			var ke *journal.KeysError
			for what, run := range map[string]func() error{
				"Check":  func() error { _, err := rp.Check(t.Context(), journal.ReplayOptions{RestoredTo: noon}); return err },
				"Replay": func() error { _, err := rp.Replay(t.Context(), journal.ReplayOptions{RestoredTo: noon}); return err },
			} {
				err := run()
				if !errors.As(err, &ke) || len(ke.Keys) != 1 || ke.Keys[0].ID != "2026-04" || ke.Keys[0].Unknown != c.unknown || ke.Keys[0].Entries != 1 {
					t.Fatalf("%s = %v, want the key 2026-04", what, err)
				}
				if !strings.Contains(err.Error(), "--without-journal-key 2026-04") || !strings.Contains(err.Error(), id(2)) {
					t.Errorf("the error does not say how to go on: %v", err)
				}
			}
			if applied != 0 || rec.details != nil {
				t.Fatalf("%d entries were applied before the stop", applied)
			}

			var out bytes.Buffer
			sum, err := rp.Replay(t.Context(), journal.ReplayOptions{RestoredTo: noon, WithoutKeys: []string{"2026-04"}, Out: &out})
			if err != nil || applied != 1 || sum.Counts[journal.Applied] != 1 || len(sum.Unreadable) != 2 || sum.Unreadable[0].Refusal != c.reason {
				t.Fatalf("Replay without the key = %+v, %v", sum, err)
			}
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			last := lines[len(lines)-1]
			for _, want := range []string{"WARNING: 1 object ", "1 unsigned", "1 entry left out", "2026-04"} {
				if !strings.Contains(last, want) {
					t.Errorf("the last line lacks %q: %s", want, last)
				}
			}
			if got := string(rec.details["refused"]); !strings.Contains(got, `"unsigned":1`) || !strings.Contains(got, `"`+string(c.reason)+`":1`) || string(rec.details["unreadable"]) != "0" {
				t.Errorf("audit details = %s", rec.details)
			}
		})
	}
}

// renamed is a ring that holds other material under 2026-04 than the entries were signed with.
type renamed struct{ journaltest.Ring }

func (r renamed) Key(id string) ([]byte, bool) {
	if id == "2026-04" {
		k, _ := journaltest.Ring{"new"}.Key("new")
		return k, true
	}
	return r.Ring.Key(id)
}
