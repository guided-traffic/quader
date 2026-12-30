package restore

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
	"github.com/guided-traffic/quader/internal/journal"
)

// forgeItems is what whoever may write to the target does (SR-002): it replaces a table file and the manifest that records its digest,
// so every checksum of the backup holds.
func (e *env) forgeItems() {
	z := zstdBytes(e.t, []byte("1\n2\n3\n"))
	e.mem.Set(e.layout.Table(e.id, "items"), z)
	for i := range e.m.Tables {
		if tf := &e.m.Tables[i]; tf.Name == "items" {
			tf.Rows, tf.Bytes, tf.CompressedBytes, tf.SHA256 = 3, 6, int64(len(z)), sum(z)
		}
	}
	e.replaceManifest()
}

func TestR_BAK_034_RestoreRefusesAManifestTheTargetWriterMade(t *testing.T) {
	theirs, _ := fixture.SigningKey(t)
	for _, c := range []struct {
		name  string
		spoil func(e *env)
		says  func(e *env) []string
		state format.SignatureState
	}{
		{
			"the manifest was replaced", func(e *env) { e.forgeItems() },
			func(e *env) []string { return []string{"does not hold", e.key.Public().ID()} }, format.SignatureInvalid,
		},
		{
			"the manifest was replaced and its signature taken away",
			func(e *env) { e.forgeItems(); e.mem.Remove(e.layout.ManifestSignature(e.id)) },
			func(e *env) []string { return []string{"it is not signed", e.key.Public().ID()} }, format.SignatureUnsigned,
		},
		{
			"the manifest was replaced and signed with another key",
			func(e *env) { e.forgeItems(); e.key = theirs; e.putManifest() },
			func(*env) []string { return []string{"not trusted", theirs.Public().ID()} }, format.SignatureUnknownKey,
		},
		{
			"no key is trusted", func(e *env) { e.trusted = nil },
			func(e *env) []string { return []string{e.key.Public().ID(), "holds no key"} }, format.SignatureNotChecked,
		},
	} {
		t.Run("R-BAK-034 "+c.name, func(t *testing.T) {
			e := newEnv(t)
			mine := *e
			c.spoil(e)
			err := e.check(backup.RestoreOptions{})
			wantExit(t, err, backup.ExitPrecondition, append(c.says(&mine), "check 1", "backup.signing.trusted_keys", "--accept-unauthenticated")...)
			if got := backup.ErrorCode(err); got != backup.CodeNotAuthenticated {
				t.Errorf("code %s", got)
			}
			if e.out.Len() != 0 {
				t.Errorf("a refused restore printed %q", e.out.String())
			}

			// R-BAK-035: the flag takes the same backup for this run, says so in the output and the report.
			rep, err := e.restorer().Restore(context.Background(), backup.RestoreOptions{ID: e.id, Check: true, AcceptUnauthenticated: true})
			if err != nil || rep.Signature != c.state {
				t.Fatalf("accepted: %+v, %v", rep, err)
			}
			if out := e.out.String(); !strings.Contains(out, "WARNING: backup "+string(e.id)+" is not authenticated") {
				t.Errorf("output %q", out)
			}
		})
	}
}

func TestR_BAK_035_TheRestoreRecordsWhatItTookUnauthenticated(t *testing.T) {
	details := func(e *env, a format.Authenticity) map[string]any {
		b, err := json.Marshal(restoredDetails(&state{id: e.id, m: e.m, auth: a}, backup.RestoreOptions{}, &backup.RestoreReport{}))
		if err != nil {
			t.Fatal(err)
		}
		var d map[string]any
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	e := newEnv(t)
	d := details(e, format.Authenticity{State: format.SignatureUnsigned})
	if d["signature"] != "unsigned" || d["acceptedUnauthenticated"] != true || d["signatureKeyId"] != nil {
		t.Errorf("unsigned: %v", d)
	}
	d = details(e, format.Authenticity{State: format.SignatureVerified, KeyID: "bk-1"})
	if d["signature"] != "verified" || d["acceptedUnauthenticated"] != nil || d["signatureKeyId"] != "bk-1" {
		t.Errorf("verified: %v", d)
	}
	// The flag changes nothing for a backup whose signature holds.
	e.jrn.records = []journal.Object{e.own()}
	rep, err := e.restorer().Restore(context.Background(), backup.RestoreOptions{ID: e.id, Check: true, AcceptUnauthenticated: true})
	if err != nil || rep.Signature != format.SignatureVerified || strings.Contains(e.out.String(), "WARNING") {
		t.Errorf("report %+v, %v, output %q", rep, err, e.out.String())
	}
}

// SR-158: the manifest of an unsigned backup is the forger's, and so are the stores its journal is read from. The warning names each
// before a request goes there, on a line of its own, and so does the report; a backup whose signature holds prints none.
func TestR_BAK_035_AnUnauthenticatedRestoreNamesTheStoresItReadsTheJournalFrom(t *testing.T) {
	stores := []format.ConnectionRef{
		{ID: "default", Endpoint: "https://s3.example.net", Bucket: "blobs", Prefix: "quader"},
		{ID: "second", Bucket: "a\nb"},
	}
	want := `The revocation journal is read from the stores this backup names, with this installation's blob-store or journal credential:
  default: blobs/quader/_journal/revocations/ at https://s3.example.net
  second: "a\nb"/_journal/revocations/ at the configured endpoint
`
	unsigned := func(t *testing.T) *env {
		e := newEnv(t)
		e.m.Source.Connections = stores
		e.replaceManifest()
		e.mem.Remove(e.layout.ManifestSignature(e.id))
		return e
	}
	accept := backup.RestoreOptions{Check: true, AcceptUnauthenticated: true}

	e := unsigned(t)
	accept.ID = e.id
	rep, err := e.restorer().Restore(context.Background(), accept)
	if err != nil || !strings.Contains(e.out.String(), want) || !slices.Equal(rep.JournalStores, stores) {
		t.Errorf("%v, report %+v, output %q", err, rep, e.out.String())
	}

	e = unsigned(t)
	e.jrn.reach = errors.New("refused")
	_, err = e.restorer().Restore(context.Background(), accept)
	wantExit(t, err, backup.ExitPrecondition, "check 8", "at https://s3.example.net")
	if !strings.Contains(e.out.String(), want) {
		t.Errorf("a restore that stops at the journal printed %q", e.out.String())
	}

	e = unsigned(t)
	skip := accept
	skip.SkipRevocationJournal = true
	if rep, err = e.restorer().Restore(context.Background(), skip); err != nil || rep.JournalStores != nil || strings.Contains(e.out.String(), "s3.example.net") {
		t.Errorf("without the journal: %v, report %+v, output %q", err, rep, e.out.String())
	}

	e = newEnv(t)
	e.m.Source.Connections = stores
	e.putManifest()
	e.jrn.records = []journal.Object{e.own()}
	if rep, err = e.restorer().Restore(context.Background(), accept); err != nil || rep.JournalStores != nil ||
		strings.Contains(e.out.String(), "WARNING") || strings.Contains(e.out.String(), "journal is read from") {
		t.Errorf("a verified backup: %v, report %+v, output %q", err, rep, e.out.String())
	}
}
