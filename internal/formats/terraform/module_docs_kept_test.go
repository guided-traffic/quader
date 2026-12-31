package terraform

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// entrySpool is a spooled zip archive of which one entry's bytes cannot be had as the rest can: at is asked before they are read.
type entrySpool struct {
	formats.Spooled
	body  []byte
	entry int64 // the offset of that entry's bytes
	at    func() error
}

func (s entrySpool) Size() int64                    { return int64(len(s.body)) }
func (s entrySpool) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s.body)), nil }
func (s entrySpool) ReaderAt() (io.ReaderAt, error) { return s, nil }
func (s entrySpool) ReadAt(p []byte, off int64) (int, error) {
	if off <= s.entry && s.entry < off+int64(len(p)) && off > 0 {
		if err := s.at(); err != nil {
			return 0, err
		}
	}
	return bytes.NewReader(s.body).ReadAt(p, off)
}

// TestR_TF_022_ASourceThatCannotBeReadCostsNoReadme: a .tf file of a fetched zip archive that Quader could not read (its time is up, the
// file is damaged) costs the module's README nothing, and the module is stored (Q-TF-71). A README that cannot be read itself stores the
// module without one. Unit, zips of 2 entries and under 1 KiB, 20 ms for each of the two cases that wait.
func TestR_TF_022_ASourceThatCannotBeReadCostsNoReadme(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range []struct{ name, text string }{{"main.tf", "variable \"a\" {}\n"}, {"README.md", "# The module\n"}} {
		w, err := z.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, f.text); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	source, readme := bytes.Index(b.Bytes(), []byte("variable")), bytes.Index(b.Bytes(), []byte("# The module"))
	damaged := func(at int) []byte {
		out := bytes.Clone(b.Bytes())
		out[at] ^= 1
		return out
	}
	none := func(context.Context) error { return nil }
	late := func(ctx context.Context) error { <-ctx.Done(); return nil }
	for _, c := range []struct {
		name string
		body []byte
		off  int
		at   func(context.Context) error
		want bool
	}{
		{"everything reads", b.Bytes(), source, none, true},
		{"the time is up in the source", b.Bytes(), source, late, true},
		{"the source is damaged", damaged(source), source, none, true},
		{"the time is up in the README", b.Bytes(), readme, late, false},
		{"the README is damaged", damaged(readme), readme, none, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := untrusted.Limits{Deadline: 20 * time.Millisecond}.Context(t.Context())
			defer cancel()
			var a remoteModuleArchive
			sp := entrySpool{body: c.body, entry: int64(c.off), at: func() error { return c.at(ctx) }}
			if err := readRemoteArchive(ctx, sp, untrusted.DefaultLimits(), ArchiveZip, "", true, &a); err != nil {
				t.Fatalf("the module is refused for its documentation: %v", err)
			}
			if got := a.doc.Readme.Text != ""; got != c.want {
				t.Errorf("a README: %v, want %v", got, c.want)
			}
		})
	}
}

// TestR_ARCH_028_AModuleIsNotStoredWithoutItsReadmeForAFullMemory: a read of the documentation that the replica's memory has no room for
// says nothing of the archive, so the publish and the fill end with 503 server_busy. Unit, one zip of 2 entries, no wait.
func TestR_ARCH_028_AModuleIsNotStoredWithoutItsReadmeForAFullMemory(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range [][2]string{{"main.tf", "variable \"a\" {}\n"}, {"README.md", "# The module\n"}} {
		w, err := z.CreateHeader(&zip.FileHeader{Name: f[0], Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, f[1])
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	full := errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica's memory had no room for the read in time; retry.")
	sp := entrySpool{body: b.Bytes(), entry: int64(bytes.Index(b.Bytes(), []byte("# The module"))), at: func() error { return full }}
	if _, _, err := readArchive(t.Context(), sp, untrusted.DefaultLimits()); !untrusted.NoRoom(err) {
		t.Errorf("the publish: %v, want 503 server_busy", err)
	}
	var a remoteModuleArchive
	if err := readRemoteArchive(t.Context(), sp, untrusted.DefaultLimits(), ArchiveZip, "", true, &a); !untrusted.NoRoom(err) {
		t.Errorf("the fill: %v, want 503 server_busy", err)
	}
}
