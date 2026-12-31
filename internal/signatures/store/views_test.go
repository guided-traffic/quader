package store

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

type content []byte

func (c content) Size() int64                    { return int64(len(c)) }
func (c content) Bytes(int64) ([]byte, error)    { return c, nil }
func (c content) Reader() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(c)), nil }
func (c content) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(c), nil }

// R-SIG-034, R-ARCH-028: a signature that lies in an archive is not shown while the replica's memory has no room for the archive's entries:
// the answer is the guard's refusal and does not call the archive damaged. Unit, microseconds; an archive of one entry.
func TestR_SIG_034_AnEntryIsReadWithTheReplicasRoom(t *testing.T) {
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	if w, err := zw.Create(".signature.p7s"); err != nil {
		t.Fatal(err)
	} else if _, err := w.Write([]byte("signed")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	full := &formattest.WorkLedger{Refuse: true}
	if _, err := zipEntry(full.In(t.Context()), content(archive.Bytes()), ".signature.p7s", 100); errs.KindOf(err) != errs.Unavailable || full.Refused == 0 {
		t.Errorf("without room: %v, want the guard's refusal", err)
	}
	room := &formattest.WorkLedger{}
	if b, err := zipEntry(room.In(t.Context()), content(archive.Bytes()), ".signature.p7s", 100); err != nil || string(b) != "signed" || room.Charged == 0 || room.Held != 0 {
		t.Errorf("with room: %q, %v, %d bytes held of %d", b, err, room.Held, room.Charged)
	}
}
