package verify

import (
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
)

func TestR_BAK_027_VerifyNeedsTheIdentity(t *testing.T) {
	key, _ := age.GenerateX25519Identity()
	other, _ := age.GenerateX25519Identity()
	rec, err := format.ParseRecipients(strings.NewReader(key.Recipient().String()))
	if err != nil {
		t.Fatal(err)
	}
	ids := func(id *age.X25519Identity) *format.Identities {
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

	for name, c := range map[string]struct {
		ids  *format.Identities
		want []string
	}{
		"without --identity-file":       {nil, []string{key.Recipient().String(), "--identity-file"}},
		"with another recipient's file": {ids(other), []string{key.Recipient().String(), other.Recipient().String()}},
	} {
		_, err := e.verify(backup.VerifyOptions{Latest: true, Identities: c.ids})
		if backup.ExitCode(err) != backup.ExitPrecondition || backup.ErrorCode(err) != backup.CodeIdentityMismatch {
			t.Fatalf("%s: %v, want exit 6 identity_mismatch", name, err)
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Fatalf("%s: %q lacks %s", name, err, w)
			}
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
