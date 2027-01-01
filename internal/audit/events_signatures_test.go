package audit

import (
	"strings"
	"testing"
)

// TestR_SIG_083_TheRefusedAttestationEventIsRegistered: signature.attestation_refused of an upload refused for an attestation (R-SIG-081)
// is asynchronous, not journaled, of the category content, with the six members of its details.
func TestR_SIG_083_TheRefusedAttestationEventIsRegistered(t *testing.T) {
	et, ok := Lookup(EventSignatureAttestationRefused)
	if !ok || et.Mode != Async || et.Journal != NoJournal || et.Category != CategoryContent {
		t.Fatalf("%+v %v", et, ok)
	}
	for _, member := range []string{"repository", "path", "attestation", "reason", "publisher", "identity"} {
		if !strings.Contains(et.Schema, `"`+member+`":`) {
			t.Errorf("the schema lacks %s", member)
		}
	}
}

// TestR_SIG_039_TheEventsAreRegisteredWithTheirSchemasAndJournalFlags: the nine events of R-SIG-039 with the mode and the journal flag
// of the table (Q-SIG-42): a removed anchor and a block always carry an entry, an anchor's change unless it only adds, the switch
// only when it is turned off and a stored refresh only when it takes something away (Q-SIG-8430).
func TestR_SIG_039_TheEventsAreRegisteredWithTheirSchemasAndJournalFlags(t *testing.T) {
	for _, c := range []struct {
		name    string
		mode    Mode
		journal Journal
		entry   EntryRule
	}{
		{EventSignatureInvalid, Transactional, NoJournal, ""},
		{EventSignatureAnchorCreated, Transactional, NoJournal, ""},
		{EventSignatureAnchorUpdated, Transactional, JournalRevocation, EntryOptional},
		{EventSignatureAnchorRemoved, Transactional, JournalRevocation, EntryOptional},
		{EventSignatureSettingsChanged, Transactional, JournalRevocation, EntryOptional},
		{EventSignatureSignerBlocked, Transactional, JournalRevocation, EntryRequired},
		{EventSignatureSignerUnblocked, Transactional, NoJournal, ""},
		{EventSignatureTrustRootUpdated, Transactional, JournalRevocation, EntryOptional},
		{EventSignatureTrustRootFailed, Async, NoJournal, ""},
	} {
		et, ok := Lookup(c.name)
		if !ok {
			t.Errorf("%s is not registered", c.name)
			continue
		}
		if et.Mode != c.mode || et.Journal != c.journal || et.Entry != c.entry {
			t.Errorf("%s: mode %s, journal %q, entry %q", c.name, et.Mode, et.Journal, et.Entry)
		}
		if et.Schema == "" {
			t.Errorf("%s has no schema", c.name)
		}
	}
}

// TestR_SIG_075_TheGatesEventsAreRegistered: signature.download_refused and signature.download_by_writer (Q-SIG-240) of the gate per
// repository are asynchronous and not journaled; a release granted is transactional and not journaled (it widens), a release withdrawn transactional and journaled (R-SIG-075).
func TestR_SIG_075_TheGatesEventsAreRegistered(t *testing.T) {
	for _, c := range []struct {
		name    string
		mode    Mode
		journal Journal
	}{
		{EventSignatureDownloadRefused, Async, NoJournal},
		{EventSignatureDownloadByWriter, Async, NoJournal},
		{EventSignatureReleaseGranted, Transactional, NoJournal},
		{EventSignatureReleaseWithdrawn, Transactional, JournalRevocation},
	} {
		et, ok := Lookup(c.name)
		if !ok || et.Mode != c.mode || et.Journal != c.journal || et.Schema == "" || et.Category != CategoryContent {
			t.Errorf("%s: %+v %v", c.name, et, ok)
		}
	}
}
