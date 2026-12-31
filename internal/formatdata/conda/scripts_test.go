package conda

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// oneBlob is a blob store that holds one blob.
type oneBlob []byte

func (b oneBlob) Open(context.Context, [32]byte, int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (b oneBlob) ReaderAt(context.Context, []byte, int64) io.ReaderAt { return bytes.NewReader(b) }

// TestR_CONDA_11570_AFileWithoutRoomInMemoryIsReadByTheNextAttempt (R-ARCH-005 step 4): the job conda-link-scripts reads each file as a step
// of its run, so what the read charges ends with the file, and a file that finds no room ends with server_busy and not as one whose texts
// cannot be read. Unit tier, no database, milliseconds; a package below 1 KiB.
func TestR_CONDA_11570_AFileWithoutRoomInMemoryIsReadByTheNextAttempt(t *testing.T) {
	blob := oneBlob(condatest.Package("acme", "1.0", "0", "linux-64"))
	s := &Store{o: Options{Blobs: blob, Ranges: blob}}
	job := &formattest.JobLedger{WorkLedger: formattest.WorkLedger{Refuse: true}}
	err := s.readLinkScripts(job.In(t.Context()), q.CondaLinkScriptFilesRow{
		File: "acme-1.0-0.conda", Sha256: make([]byte, 32), Size: int64(len(blob)), Scripts: []string{"bin/.acme-post-link.sh"},
	})
	if !untrusted.NoRoom(err) || job.Steps != 1 || job.Held != 0 {
		t.Errorf("%v, %d steps, %d held; want server_busy in a step of its own and nothing held", err, job.Steps, job.Held)
	}
}
