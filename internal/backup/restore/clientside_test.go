package restore

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
)

// encryptTables turns the env's backup into one encrypted client-side to id (R-BAK-027): every table file is age-encrypted over
// its zstd bytes, the manifest's sizes and SHA-256 are those of the stored objects, and the manifest names the recipient.
func (e *env) encryptTables(id *age.HybridIdentity) {
	e.t.Helper()
	for i, t := range e.m.Tables {
		key := e.layout.Dir(e.id) + t.File
		z, _ := e.mem.Data(key)
		var buf bytes.Buffer
		w, err := age.Encrypt(&buf, id.Recipient())
		if err != nil {
			e.t.Fatal(err)
		}
		if _, err := w.Write(z); err != nil {
			e.t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			e.t.Fatal(err)
		}
		e.mem.Set(key, buf.Bytes())
		e.m.Tables[i].CompressedBytes, e.m.Tables[i].SHA256 = int64(buf.Len()), sum(buf.Bytes())
	}
	cs := format.ClientSideAge
	e.m.Encryption = format.Encryption{SSE: "AES256", ClientSide: &cs, Recipients: []string{id.Recipient().String()}}
	e.putManifest()
}

func identities(t *testing.T, id *age.HybridIdentity) *format.Identities {
	t.Helper()
	ids, err := format.ParseIdentities(strings.NewReader(id.String()))
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestR_BAK_027_RestoreNeedsTheIdentity(t *testing.T) {
	key, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	other, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.encryptTables(key)

	t.Run("without --identity-file check 3 refuses and names the recipients' keys", func(t *testing.T) {
		err := e.check(backup.RestoreOptions{})
		wantExit(t, err, backup.ExitPrecondition, "check 3", format.ShortKeys(e.m.Encryption.Recipients), "--identity-file")
		if backup.ErrorCode(err) != backup.CodeIdentityMismatch {
			t.Fatalf("failure code %q", backup.ErrorCode(err))
		}
	})
	t.Run("an identity of another recipient is refused and named", func(t *testing.T) {
		wantExit(t, e.check(backup.RestoreOptions{Identities: identities(t, other)}), backup.ExitPrecondition,
			"check 3", format.ShortKeys(e.m.Encryption.Recipients), format.ShortKeys([]string{other.Recipient().String()}))
	})
	t.Run("the recipient's identity opens the canaries, and the load reads the decrypted rows", func(t *testing.T) {
		ids := identities(t, key)
		if err := e.check(backup.RestoreOptions{Identities: ids}); err != nil {
			t.Fatal(err)
		}
		src := &tableSource{st: e.mem, layout: e.layout, m: e.m, ids: ids}
		f, err := src.Open(context.Background(), "items")
		if err != nil {
			t.Fatal(err)
		}
		if rows, err := io.ReadAll(f); err != nil || string(rows) != "1\n2\n" {
			t.Fatalf("rows = %q, %v", rows, err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("the stored bytes are checked against the manifest: %v", err)
		}
	})
	t.Run("a backup without client-side encryption needs no identity, and ignores one", func(t *testing.T) {
		plain := newEnv(t)
		if err := plain.check(backup.RestoreOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := plain.check(backup.RestoreOptions{Identities: identities(t, key)}); err != nil {
			t.Fatal(err)
		}
	})
}
