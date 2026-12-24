package verify

import (
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
)

// R-BAK-027 and Q-BAK-85: a verification reads no plaintext, so a backup encrypted client-side is verified without its identity; an
// identity that is given must be one of its recipients'.
func TestR_BAK_027_VerifyWithoutTheIdentityAndWithAWrongOne(t *testing.T) {
	key, _ := age.GenerateHybridIdentity()
	other, _ := age.GenerateHybridIdentity()
	rec, err := format.ParseRecipients(strings.NewReader(key.Recipient().String()))
	if err != nil {
		t.Fatal(err)
	}
	ids := func(id *age.HybridIdentity) *format.Identities {
		i, err := format.ParseIdentities(strings.NewReader(id.String()))
		if err != nil {
			t.Fatal(err)
		}
		return i
	}
	ring := keyRing(t)
	e := newEnv(t)
	s := sealedSpec(t, ring) // its storage_keys, which verify reads for the encrypted pool objects, is encrypted too
	s.Recipients = rec
	e.put(t, s)

	// Keyless: the stored bytes are checked; --deep checks the encrypted copies by their records only, also without the key check
	// (the backup's storage_keys is encrypted to the recipients), and counts them as not authenticated.
	if rep, err := e.verify(backup.VerifyOptions{Latest: true}); err != nil || len(rep.Findings) != 0 || len(rep.Verified) != 1 {
		t.Fatalf("keyless: err %v, report %+v", err, rep)
	}
	if rep, err := e.verify(backup.VerifyOptions{Latest: true, Deep: true, KeyRing: ring}); err != nil || len(rep.Findings) != 0 || rep.NotAuthenticated != 2 {
		t.Fatalf("keyless --deep: err %v, findings %v, not authenticated %d", err, rep.Findings, rep.NotAuthenticated)
	}
	// A changed table file is seen without the key: its sum is over the stored bytes.
	raw, _ := e.mem.Data(e.l.Table(s.ID, "items"))
	e.mem.Set(e.l.Table(s.ID, "items"), append(raw[:len(raw)-1:len(raw)-1], raw[len(raw)-1]^1))
	if rep, err := e.verify(backup.VerifyOptions{Latest: true}); backup.ExitCode(err) != backup.ExitFindings || len(rep.Findings) != 1 ||
		rep.Findings[0].Kind != backup.FindingFileChecksumMismatch {
		t.Fatalf("keyless over a changed table file: err %v, findings %+v", err, rep.Findings)
	}
	e.mem.Set(e.l.Table(s.ID, "items"), raw)

	_, err = e.verify(backup.VerifyOptions{Latest: true, Identities: ids(other)})
	if backup.ExitCode(err) != backup.ExitPrecondition || backup.ErrorCode(err) != backup.CodeIdentityMismatch {
		t.Fatalf("with another recipient's file: %v, want exit 6 identity_mismatch", err)
	}
	for _, w := range []string{key.Recipient().String(), other.Recipient().String()} {
		if w = format.ShortKeys([]string{w}); !strings.Contains(err.Error(), w) {
			t.Fatalf("%q lacks %s", err, w)
		}
	}

	rep, err := e.verify(backup.VerifyOptions{Latest: true, Deep: true, Identities: ids(key)})
	if err != nil || len(rep.Findings) != 0 || rep.NotAuthenticated != 2 {
		t.Fatalf("with the identity: err %v, findings %v, not authenticated %d", err, rep.Findings, rep.NotAuthenticated)
	}
	rep, err = e.verify(backup.VerifyOptions{Latest: true, Deep: true, Identities: ids(key), KeyRing: ring})
	if err != nil || len(rep.Findings) != 0 || rep.NotAuthenticated != 0 {
		t.Fatalf("with the identity and the key ring: err %v, findings %v, not authenticated %d", err, rep.Findings, rep.NotAuthenticated)
	}
}
