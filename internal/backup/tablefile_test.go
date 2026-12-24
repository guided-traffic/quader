package backup_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target/targettest"
)

const tableBackup = format.ID("20261028T020000Z-7f3a")

// storeTable puts content, compressed as a backup writes it, into mem and returns the manifest's entry of it.
func storeTable(t *testing.T, mem *targettest.Mem, name string, content []byte) format.TableFile {
	t.Helper()
	var buf bytes.Buffer
	w, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(content) > 0 { // an empty table never writes, and the module then writes no frame at all
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(buf.Bytes())
	mem.Set(tableLayout().Table(tableBackup, name), buf.Bytes())
	return format.TableFile{
		Name: name, Class: "data", File: "db/" + name + ".copy.zst", Columns: [][2]string{{"id", "text"}},
		Bytes: int64(len(content)), CompressedBytes: int64(buf.Len()), SHA256: hex.EncodeToString(h[:]),
	}
}

func tableLayout() format.Layout { return format.Layout{Prefix: "quader"} }

// TestR_BAK_003_ATableFileIsReadUpToTheManifestsSizes: a table file is decompressed up to the size its manifest names and read up to
// its stored size, and one that differs either way fails with its name and both sizes. Unit, a few milliseconds, 1 MiB of zeros in some
// fifty stored bytes.
func TestR_BAK_003_ATableFileIsReadUpToTheManifestsSizes(t *testing.T) {
	mem := targettest.New()
	read := func(tf format.TableFile) (int, error) {
		t.Helper()
		f, err := backup.OpenTableFile(context.Background(), mem, tableLayout(), &format.Manifest{BackupID: tableBackup}, nil, tf, nil)
		if err != nil {
			return 0, err
		}
		b, err := io.ReadAll(f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return len(b), err
	}
	for name, content := range map[string][]byte{"empty": nil, "exact": []byte("a\nb\n"), "large": make([]byte, 1<<20)} {
		if n, err := read(storeTable(t, mem, name, content)); err != nil || n != len(content) {
			t.Errorf("%s: read %d of %d bytes, %v", name, n, len(content), err)
		}
	}
	for name, c := range map[string]struct {
		content []byte
		change  func(*format.TableFile)
		most    int
		want    []string
	}{
		"inflated":         {make([]byte, 1<<20), func(f *format.TableFile) { f.Bytes = 10 }, 10, []string{"more than 10 bytes", "manifest says 10"}},
		"inflated empty":   {make([]byte, 1<<20), func(f *format.TableFile) { f.Bytes = 0 }, 0, []string{"more than 0 bytes"}},
		"one byte short":   {[]byte("a\nb\n"), func(f *format.TableFile) { f.Bytes++ }, 4, []string{"4 bytes", "manifest says 5"}},
		"swapped for more": {[]byte("a\nb\n"), func(f *format.TableFile) { f.CompressedBytes-- }, 4, []string{"in the target", "manifest says"}},
		"swapped for less": {[]byte("a\nb\n"), func(f *format.TableFile) { f.CompressedBytes++ }, 4, []string{"in the target", "manifest says"}},
		"other bytes":      {[]byte("a\nb\n"), func(f *format.TableFile) { f.SHA256 = strings.Repeat("0", 64) }, 4, []string{"SHA-256", "manifest says"}},
	} {
		tf := storeTable(t, mem, "bad", c.content)
		c.change(&tf)
		n, err := read(tf)
		if err == nil || n > c.most {
			t.Errorf("%s: read %d bytes, %v", name, n, err)
			continue
		}
		for _, w := range append(c.want, tf.File) {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q does not say %q", name, err, w)
			}
		}
	}
	if _, err := read(format.TableFile{Name: "none", File: "db/none.copy.zst"}); backup.ExitCode(err) != backup.ExitPrecondition {
		t.Errorf("a file missing from the target: %v", err)
	}
}

// TestR_BAK_031_AnInflatedStorageKeysFileIsNotRead: the storage keys of a backup are read through the same bound, and past 64 MiB not
// at all, whatever the manifest says. Unit, microseconds.
func TestR_BAK_031_AnInflatedStorageKeysFileIsNotRead(t *testing.T) {
	mem := targettest.New()
	tf := storeTable(t, mem, backup.StorageKeysTable, bytes.Repeat([]byte("\n"), 1<<20))
	tf.Columns = [][2]string{{"key_id", "text"}, {"connection_id", "text"}, {"kind", "text"}, {"generation", "integer"}, {"state", "text"}, {"sealed_key", "text"}}
	for size, want := range map[int64]string{0: "more than 0 bytes", backup.MaxHeldTable + 1: "at most 67108864"} {
		tf.Bytes = size
		m := &format.Manifest{BackupID: tableBackup, Tables: []format.TableFile{tf}}
		if _, err := backup.ReadBackupKeys(context.Background(), mem, tableLayout(), m, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a manifest that says %d bytes: %v", size, err)
		}
	}
}
