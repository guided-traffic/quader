package chartarchive

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// failing is a stored blob's stream that breaks after its first bytes, as an object store that fails mid-read.
type failing struct{ r io.Reader }

func (f *failing) Read(p []byte) (int, error) {
	if f.r == nil {
		return 0, errors.New("the object store failed")
	}
	n, err := f.r.Read(p[:min(len(p), 8)])
	f.r = nil
	return n, err
}

// TestR_OCI_042_TheStoredDocumentSaysWhatTheArchiveDecided: ReadDocs keeps what the archive's content decides, a README cut at its bound
// and marked, a broken archive as invalid, a bound crossed as too-large, and the document parses back; a failure of the stored blob's
// stream or of the context is an error and no document, so that the caller reads again rather than keeping a wrong one (Q-OCI-348). Unit,
// milliseconds; archives of a few hundred bytes to 70 KiB.
func TestR_OCI_042_TheStoredDocumentSaysWhatTheArchiveDecided(t *testing.T) {
	ctx := context.Background()
	long := strings.Repeat("a", MaxFileBytes+10)
	d, err := ReadDocs(ctx, archive(t, entry{name: "web/README.md", body: long}, entry{name: "web/values.yaml", body: "x: 1\n"}))
	if err != nil || !d.ReadmeCut || len(d.Readme) != MaxFileBytes || d.Values != "x: 1\n" || !d.HasValues || d.Unreadable != "" {
		t.Fatalf("a long README: %+v %v", d, err)
	}
	if back, ok := ParseDocs(d.JSON()); !ok || back != d || len(d.JSON()) > MaxDocsJSON {
		t.Fatalf("the document does not parse back: %v", ok)
	}
	if _, ok := ParseDocs(nil); ok {
		t.Fatal("no document parses as one")
	}
	if d, err := ReadDocs(ctx, bytes.NewReader([]byte("no gzip"))); err != nil || d.Unreadable != UnreadableInvalid {
		t.Fatalf("a broken archive: %+v %v", d, err)
	}
	if d := DocsOf(Files{Readme: "# a\n", Err: untrusted.TooLarge("the archive")}); d.Unreadable != UnreadableTooLarge || d.Readme != "# a\n" {
		t.Fatalf("a bound crossed: %+v", d)
	}
	zeros := archive(t, entry{name: "web/big.bin", body: strings.Repeat("\x00", 300<<10)}, entry{name: "web/README.md", body: "# late\n"})
	if d, err := ReadDocs(ctx, zeros); err != nil || d.Unreadable != "" || d.Readme != "# late\n" {
		t.Fatalf("a README after a large file: %+v %v", d, err)
	}
	full := archive(t, entry{name: "web/README.md", body: "# web\n"})
	raw, _ := io.ReadAll(full)
	if _, err := ReadDocs(ctx, &failing{r: bytes.NewReader(raw)}); err == nil {
		t.Fatal("a failed stream gave a document")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ReadDocs(cancelled, bytes.NewReader(raw)); err == nil {
		t.Fatal("a cancelled read gave a document")
	}
}

// TestR_ARCH_028_AReplicaWithoutRoomSaysNothingOfTheChart: the memory guard's refusal of the entries' names is the error of the read, as a
// failure of the blob store is, and no document that calls the archive unreadable. Unit, microseconds; one archive of a README.
func TestR_ARCH_028_AReplicaWithoutRoomSaysNothingOfTheChart(t *testing.T) {
	full := formattest.WorkLedger{Refuse: true}
	d, err := ReadDocs(full.In(t.Context()), archive(t, entry{name: "web/README.md", body: "# web\n"}))
	if !untrusted.NoRoom(err) {
		t.Fatalf("%+v, %v, want the guard's refusal", d, err)
	}
}
