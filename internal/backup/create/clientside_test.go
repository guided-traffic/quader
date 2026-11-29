package create

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
)

func TestR_BAK_027_TableFilesEncryptedToRecipients(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	rec, err := format.ParseRecipients(strings.NewReader(id.Recipient().String()))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.addBlob("alpha")
	e.recipients = rec
	res, err := e.create(backup.CreateOptions{Trigger: backup.TriggerManual})
	if err != nil {
		t.Fatal(err)
	}
	m := e.manifest(res.BackupID)
	if m.Encryption.ClientSide == nil || *m.Encryption.ClientSide != format.ClientSideAge || !slices.Equal(m.Encryption.Recipients, []string{id.Recipient().String()}) {
		t.Fatalf("encryption = %+v, want age and the recipient's public key", m.Encryption)
	}
	items, _ := m.Table("items")
	stored, ok := e.mem.Data("quader/backups/" + res.BackupID + "/" + items.File)
	if !ok {
		t.Fatal("no table file")
	}
	if int64(len(stored)) != items.CompressedBytes || hexSum(stored) != items.SHA256 {
		t.Fatal("the manifest's size and SHA-256 are not those of the object as stored")
	}
	if zr, err := zstd.NewReader(bytes.NewReader(stored)); err == nil {
		if _, err := io.ReadAll(zr); err == nil {
			t.Fatal("the stored table file decompresses without its identity")
		}
	}
	plain, err := age.Decrypt(bytes.NewReader(stored), id)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zstd.NewReader(plain)
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := io.ReadAll(zr); err != nil || string(rows) != "1\ta\n2\tb\n" || int64(len(rows)) != items.Bytes {
		t.Fatalf("decrypted, decompressed = %q, %v; want the COPY rows of %d bytes", rows, err, items.Bytes)
	}
	if _, ok := e.mem.Data("quader/backups/" + res.BackupID + "/blobs.idx.zst"); !ok {
		t.Fatal("no blob list")
	}
	if _, err := e.blobList(res.BackupID); err != nil {
		t.Fatalf("the blob list must stay readable without an identity, for the next run's diff and the sweep: %v", err)
	}
}

func TestR_BAK_027_NoRecipientsWritesPlainTableFiles(t *testing.T) {
	e := newEnv(t)
	e.addBlob("alpha")
	res, err := e.create(backup.CreateOptions{Trigger: backup.TriggerManual})
	if err != nil {
		t.Fatal(err)
	}
	m := e.manifest(res.BackupID)
	if m.Encryption.ClientSide != nil || m.Encryption.Recipients != nil {
		t.Fatalf("encryption = %+v, want none client-side", m.Encryption)
	}
	items, _ := m.Table("items")
	stored, _ := e.mem.Data("quader/backups/" + res.BackupID + "/" + items.File)
	zr, err := zstd.NewReader(bytes.NewReader(stored))
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := io.ReadAll(zr); err != nil || string(rows) != "1\ta\n2\tb\n" {
		t.Fatalf("plain table file = %q, %v", rows, err)
	}
}

// blobList reads the blob list of a backup as the next run and the sweep read it: without any key.
func (e *env) blobList(id string) ([]format.BlobEntry, error) {
	raw, _ := e.mem.Data("quader/backups/" + id + "/blobs.idx.zst")
	r, err := format.NewBlobListReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return format.ReadAll(r)
}

func hexSum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
