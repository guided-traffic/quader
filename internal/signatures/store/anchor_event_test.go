package store

import (
	"crypto"
	"encoding/json"
	"strings"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/audit/audittest"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// updateDetails are the details of the event of an anchor's change, held to the event's schema.
func updateDetails(t *testing.T, before, after anchorRow) json.RawMessage {
	t.Helper()
	ev := updatedEvent(audit.Actor{}, before, after, "")
	et, ok := audit.Lookup(ev.Type)
	if !ok {
		t.Fatalf("no event type %s", ev.Type)
	}
	if err := new(audittest.Checker).Check(et.Schema, ev.Details); err != nil {
		t.Errorf("the details %s: %v", ev.Details, err)
	}
	return ev.Details
}

// tightenedDetails are the details of signature.anchor.updated of a CA anchor that got a restriction of its alternative names. The Bastion's
// feed reads the same text in TestR_SIG_075_TheGatesNarrowingsAreContentEntries (internal/bastionmain).
const tightenedDetails = `{"after":{"title":"Build CA","enabled":true,"note":"","fingerprints":[{"kind":"sha256","value":"ab12","subject":"CN=Test CA","notAfter":"2031-06-01T12:00:00Z"}],"subjectAltNames":["build.example.com"]},"before":{"title":"Build CA","enabled":true,"note":"","fingerprints":[{"kind":"sha256","value":"ab12","subject":"CN=Test CA","notAfter":"2031-06-01T12:00:00Z"}]},"id":7,"narrows":true}`

// TestR_SIG_039_TheEventOfATightenedAnchorSaysSo: the event of a CA anchor that got a restriction says that the change narrows and shows the
// restriction. Unit, milliseconds, one certificate.
func TestR_SIG_039_TheEventOfATightenedAnchorSaysSo(t *testing.T) {
	s := newSamples(t)
	row := func(m json.RawMessage) anchorRow {
		return anchorRow{ID: 7, Scope: anchors.ScopeInstallation, Key: "build-ca", Title: "Build CA", Kind: anchors.KindCA, Enabled: true, Material: m}
	}
	before := row(s.ca(s.c1))
	got := string(updateDetails(t, before, row(s.ca(s.c1, names("build.example.com")))))
	got = strings.ReplaceAll(got, fingerprintsOf(before.Kind, storedMaterial(before.Material))[0].Value, "ab12")
	if got != tightenedDetails {
		t.Errorf("the details read\n%s\nwant\n%s", got, tightenedDetails)
	}
}

// pgpWithSubkey is a new OpenPGP certificate twice, under the same fingerprint: as it was made, and with one more subkey.
func pgpWithSubkey(t *testing.T) (made, more string) {
	t.Helper()
	cfg := &packet.Config{
		Algorithm: packet.PubKeyAlgoEdDSA, Curve: packet.Curve25519, DefaultHash: crypto.SHA512, Time: func() time.Time { return anchorTime },
	}
	e, err := pgp.NewEntity("Release", "", "release@example.com", cfg)
	if err != nil {
		t.Fatal(err)
	}
	made = armored(t, e)
	if err := e.AddSigningSubkey(cfg); err != nil {
		t.Fatal(err)
	}
	return made, armored(t, e)
}

// TestR_SIG_039_TheEventShowsWhatAnAnchorRestricts: a state of the event shows a CA anchor's use, subject and alternative names where they are
// set and an OpenPGP anchor's key IDs with its subkeys'; with more than 256 key IDs in one of them neither shows any, and a state whose
// material does not read shows none. narrows is right in every case. Unit, under a second.
func TestR_SIG_039_TheEventShowsWhatAnAnchorRestricts(t *testing.T) {
	s := newSamples(t)
	made, more := pgpWithSubkey(t)
	ids := func(text string) string {
		return string(mustRaw(t, readAnchor(anchors.KindOpenPGP, s.gpg(text)).parsed.OpenPGP[0].KeyIDs))
	}
	if n := strings.Count(ids(more), ",") - strings.Count(ids(made), ","); n != 1 {
		t.Fatalf("a subkey adds %d key IDs", n)
	}
	const pub, ca, gpg = anchors.KindPublicKey, anchors.KindCA, anchors.KindOpenPGP
	org := subject("O", "Example")
	restricted := s.ca(s.c1, org, names("a", "b"), use(anchors.UseCodeSigning))
	const shown = `{"use":"codeSigning","subject":{"O":"Example"},"subjectAltNames":["a","b"]}`
	type state struct {
		kind  string
		on    bool
		raw   json.RawMessage
		shows string // what the state shows beside its texts, its switch and its fingerprints
	}
	for _, c := range []struct {
		name          string
		before, after state
		narrows       bool
	}{
		{"restrictions loosened", state{ca, true, restricted, shown}, state{ca, true, s.ca(s.c1), `{}`}, false},
		{"restrictions set while off", state{ca, false, s.ca(s.c1), `{}`}, state{ca, false, restricted, shown}, false},
		{"another use", state{ca, true, s.ca(s.c1), `{}`}, state{ca, true, s.ca(s.c1, use(anchors.UseTimestamping)), `{"use":"timestamping"}`}, true},
		{"a certificate added", state{ca, true, s.ca(s.c1), `{}`}, state{ca, true, s.ca(s.c1 + s.c2), `{}`}, false},
		{"a certificate removed", state{ca, true, s.ca(s.c1 + s.c2), `{}`}, state{ca, true, s.ca(s.c1), `{}`}, true},
		{"a subkey gone", state{gpg, true, s.gpg(more), `{"keyIds":` + ids(more) + `}`}, state{gpg, true, s.gpg(made), `{"keyIds":` + ids(made) + `}`}, true},
		{"another kind under the same key", state{gpg, true, s.gpg(made), `{"keyIds":` + ids(made) + `}`}, state{ca, true, restricted, shown}, true},
		{"material that does not read", state{pub, true, s.unread, `{}`}, state{pub, true, s.keys(s.k1), `{}`}, true},
	} {
		row := func(x state) anchorRow {
			return anchorRow{ID: 7, Key: "release", Title: "Release", Kind: x.kind, Enabled: x.on, Material: x.raw}
		}
		var doc struct {
			Before, After map[string]json.RawMessage
			Narrows       bool
		}
		if err := json.Unmarshal(updateDetails(t, row(c.before), row(c.after)), &doc); err != nil {
			t.Fatal(err)
		}
		for what, x := range map[string]struct {
			got  map[string]json.RawMessage
			want string
		}{"before": {doc.Before, c.before.shows}, "after": {doc.After, c.after.shows}} {
			for _, m := range []string{"title", "enabled", "note", "fingerprints"} {
				delete(x.got, m)
			}
			if got := mustRaw(t, x.got); !sameJSON(got, json.RawMessage(x.want)) {
				t.Errorf("%s: the state %s shows %s, want %s", c.name, what, got, x.want)
			}
		}
		if doc.Narrows != c.narrows {
			t.Errorf("%s: narrows is %v", c.name, doc.Narrows)
		}
	}

	few, most := []string{"A"}, make([]string, maxEventKeyIDs)
	before, after := eventState{KeyIDs: few}, eventState{KeyIDs: most}
	if boundKeyIDs(&before, &after); len(before.KeyIDs) != 1 || len(after.KeyIDs) != maxEventKeyIDs {
		t.Errorf("%d key IDs: the states show %d and %d", maxEventKeyIDs, len(before.KeyIDs), len(after.KeyIDs))
	}
	after.KeyIDs = append(after.KeyIDs, "B")
	if boundKeyIDs(&before, &after); before.KeyIDs != nil || after.KeyIDs != nil {
		t.Errorf("%d key IDs: the states show %d and %d, want none", maxEventKeyIDs+1, len(before.KeyIDs), len(after.KeyIDs))
	}
}
