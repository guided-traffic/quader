package deb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/debfile"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_DEB_037_ACachedFileIsDescribedOnceWhateverIsReadable: a cached file gets its row in one run: the paragraph of its control
// archive, or, when the reader refuses the file (or its object is lost), the paragraph its parsed index row gives, with the architecture
// of the file name when no index row is left; a blob store that fails is the one error that is tried again. Unit, microseconds.
func TestR_DEB_037_ACachedFileIsDescribedOnceWhateverIsReadable(t *testing.T) {
	f := q.DebDescribeFilesRow{
		Path: "pool/main/h/hello/hello_2.10-3_arm64.deb", Package: "hello", Version: "2.10-3", Architecture: "amd64",
		Description: "prints\na greeting",
	}
	para, err := control.Parse([]byte("Package: hello\nVersion: 2.10-3\nArchitecture: amd64\nMaintainer: A <a@example.invalid>\nDescription: prints\n"))
	if err != nil {
		t.Fatal(err)
	}
	row, err := cachedParagraph(f, &debfile.Package{Name: "hello", Version: "2.10-3", Architecture: "amd64", Source: "hello", Control: para}, nil)
	if err != nil || !strings.Contains(row.Control, "Maintainer: A") {
		t.Errorf("the control archive's paragraph: %+v, %v", row, err)
	}

	refused := errs.E(errs.Unprocessable, errs.CodeDebInvalidArchive, "no control archive")
	row, err = cachedParagraph(f, nil, refused)
	want := "Package: hello\nVersion: 2.10-3\nArchitecture: amd64\nDescription: prints a greeting\n"
	if err != nil || row.Control != want || row.Architecture != "amd64" || row.Source != "hello" {
		t.Errorf("a refused file: %q, %+v, %v", row.Control, row, err)
	}
	if _, err := control.Parse([]byte(row.Control)); err != nil {
		t.Errorf("the paragraph made of the index row does not parse: %v", err)
	}

	f.Architecture, f.Description = "", ""
	if row, err = cachedParagraph(f, nil, errNoBlob); err != nil || row.Architecture != "arm64" || strings.Contains(row.Control, "Description") {
		t.Errorf("no index row and no blob: %q, %v", row.Control, err)
	}

	down := errors.New("connection reset")
	if _, err := cachedParagraph(f, nil, down); !errors.Is(err, down) {
		t.Errorf("a blob store that fails: %v, want it returned", err)
	}
}

// txJobs queues only in a caller's transaction, as the restore's queue does.
type txJobs struct{ specs []jobs.EnqueueSpec }

func (j *txJobs) Enqueue(_ context.Context, _ meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error) {
	j.specs = append(j.specs, e)
	return jobs.Result{Created: true}, nil
}

func (j *txJobs) Running(context.Context, meta.Tx, string) (jobs.Job, bool, error) {
	return jobs.Job{}, false, nil
}

// nowJobs also queues in a transaction of its own, as *jobs.Queue does.
type nowJobs struct{ txJobs }

func (j *nowJobs) EnqueueNow(_ context.Context, e jobs.EnqueueSpec) (jobs.Result, error) {
	j.specs = append(j.specs, e)
	return jobs.Result{Created: true}, nil
}

// TestR_DEB_037_ARefusedCopyQueuesTheDescriptionInATransactionOfItsOwn: the port queues deb-remote-describe of the package under its
// coalescing key outside any transaction (npm.md Q-NPM-132), and a queue that inserts only in a caller's transaction queues nothing.
// Unit, microseconds, no data.
func TestR_DEB_037_ARefusedCopyQueuesTheDescriptionInATransactionOfItsOwn(t *testing.T) {
	now := &nowJobs{}
	if err := (remoteStore{&group{o: Options{Jobs: now}}}).QueueDescribeAgain(t.Context(), 7, "hello"); err != nil {
		t.Fatal(err)
	}
	want := []jobs.EnqueueSpec{{Kind: DescribeJobKind, Args: DescribeArgs{RepoID: 7, Package: "hello"}, DedupKey: "deb-describe:7:hello"}}
	if !reflect.DeepEqual(now.specs, want) {
		t.Errorf("queued %+v, want %+v", now.specs, want)
	}
	tx := &txJobs{}
	for _, st := range []remoteStore{{&group{o: Options{Jobs: tx}}}, {&group{}}} {
		if err := st.QueueDescribeAgain(t.Context(), 7, "hello"); err != nil {
			t.Fatal(err)
		}
	}
	if len(tx.specs) != 0 {
		t.Errorf("a queue without a transaction of its own queued %+v", tx.specs)
	}
}

// storedFile is a blob store that holds one file, or answers every read with err.
type storedFile struct {
	data []byte
	err  error
}

func (s storedFile) ReaderAt(context.Context, []byte, int64) io.ReaderAt { return s }

func (s storedFile) ReadAt(p []byte, off int64) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	return bytes.NewReader(s.data).ReadAt(p, off)
}

// controlEntries is a package file whose control archive holds the control file and n-1 other entries.
func controlEntries(t *testing.T, n int) []byte {
	t.Helper()
	const text = "Package: hello\nVersion: 2.10-3\nArchitecture: amd64\nMaintainer: A <a@example.invalid>\nDescription: prints\n"
	names := []string{"control"}
	for i := 1; i < n; i++ {
		names = append(names, fmt.Sprintf("f%04d", i))
	}
	return arOf(arFile{"debian-binary", []byte("2.0\n")}, arFile{"control.tar", tarOf(t, text, names...)}, arFile{"data.tar", tarOf(t, "")})
}

// TestR_DEB_037_ACachedFilesNamesAreThoseOfAnEntry: a file is described by its own control data where that names the package and the version
// the file is stored as, and an architecture and a source package an index lists; any other file by its index row, with the source package
// that row names. Unit, microseconds.
func TestR_DEB_037_ACachedFilesNamesAreThoseOfAnEntry(t *testing.T) {
	f := q.DebDescribeFilesRow{
		Path: "pool/h/hello.deb", Package: "hello", Version: "2.10-3", Architecture: "amd64", Description: "prints", Source: "hello-src (2.10-2)",
	}
	long := strings.Repeat("1", 129)
	for _, c := range []struct {
		name, version, arch, source string
		own                         bool
	}{
		{"hello", "2.10-3", "amd64", "hello-src", true},
		{"hello", "2.10-3", "amd64", long, false},
		{"a" + long, "2.10-3", "amd64", "hello", false},
		{"hello", long, "amd64", "hello", false},
		{"hello", "2.10-3", "a" + long, "hello", false},
		{"openssl", "3.0-1", "amd64", "openssl", false},
		{"openssl", "2.10-3", "amd64", "openssl", false},
		{"hello", "2.10-4", "amd64", "hello", false},
	} {
		para, err := control.Parse([]byte("Package: " + c.name + "\nSource: " + c.source + "\nVersion: " + c.version + "\nArchitecture: " + c.arch + "\nMaintainer: A <a@example.invalid>\n"))
		if err != nil {
			t.Fatal(err)
		}
		source, line := "hello-src", "\nSource: hello-src (2.10-2)\n"
		if c.own {
			source, line = c.source, "\nSource: "+c.source+"\n"
		}
		row, err := cachedParagraph(f, &debfile.Package{Name: c.name, Version: c.version, Architecture: c.arch, Source: c.source, Control: para}, nil)
		if err != nil || row.Package != "hello" || row.Version != "2.10-3" || row.Architecture != "amd64" || row.Source != source ||
			strings.Contains(row.Control, "Maintainer") != c.own || !strings.Contains(row.Control, line) {
			t.Errorf("%.20s %.20s %.20s of %.20s: %+v, %v, want the file's own paragraph: %v", c.name, c.version, c.arch, c.source, row, err, c.own)
		}
	}
	f.Source = ""
	if row, err := cachedParagraph(f, nil, errNoBlob); err != nil || row.Source != "hello" || strings.Contains(row.Control, "Source:") {
		t.Errorf("an index row that names no source package: %+v, %v, want the package's own name and no field", row, err)
	}
}

// TestR_DEB_037_ACachedFileIsReadUnderTheUploadsBounds: a control archive with as many entries as an upload may have is read, one with an
// entry more is described by the index row, as the upload refuses it. Unit, milliseconds, about 1 MB built in memory.
func TestR_DEB_037_ACachedFileIsReadUnderTheUploadsBounds(t *testing.T) {
	bound := debfile.ControlLimits().Entries
	for _, c := range []struct {
		entries int
		read    bool
	}{{bound, true}, {bound + 1, false}} {
		deb := controlEntries(t, c.entries)
		row, err := describeFile(t.Context(), storedFile{data: deb}, q.DebDescribeFilesRow{
			Path: "pool/h/hello.deb", Package: "hello", Version: "2.10-3", Architecture: "amd64", Sha256: make([]byte, 32), Size: int64(len(deb)),
		})
		if err != nil || strings.Contains(row.Control, "Maintainer") != c.read {
			t.Errorf("%d entries: %q, %v, want its own paragraph: %v", c.entries, row.Control, err, c.read)
		}
	}
}

// TestR_DEB_037_R_DEB_039_ALostObjectIsReadOnceAndAStoreThatFailsAgain: a file whose stored object is gone is described by its index row,
// and its contents are refused with no_content; the job is done with it. Any other failure of the store is the job's error, also one the
// store words as one of Quader's own. Unit, microseconds.
func TestR_DEB_037_R_DEB_039_ALostObjectIsReadOnceAndAStoreThatFailsAgain(t *testing.T) {
	lost := fmt.Errorf("%w: no connection of this replica holds a present copy", object.ErrNotFound)
	busy := errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "the object store is unavailable; retry")
	for _, c := range []struct {
		name string
		err  error
		gone bool
	}{{"lost", lost, true}, {"a broken connection", errors.New("connection reset"), false}, {"a store that is unavailable", busy, false}} {
		blobs := storedFile{err: c.err}
		row, err := describeFile(t.Context(), blobs, q.DebDescribeFilesRow{
			Path: "pool/h/hello.deb", Package: "hello", Version: "2.10-3", Architecture: "amd64", Description: "prints", Sha256: make([]byte, 32), Size: 4096,
		})
		if want := "Package: hello\nVersion: 2.10-3\nArchitecture: amd64\nDescription: prints\n"; c.gone && (err != nil || row.Control != want) {
			t.Errorf("%s: described by %q, %v", c.name, row.Control, err)
		}
		if !c.gone && !errors.Is(err, c.err) {
			t.Errorf("%s: described with %v, want the store's error", c.name, err)
		}
		contents, scriptsRead, _, err := readFile(t.Context(), blobs, q.DebContentsFilesRow{Package: "hello", Sha256: make([]byte, 32), Size: 4096})
		if c.gone && (err != nil || contents.State != rows.ContentsRefused || contents.Reason != debfile.ReasonNoContent || contents.Detail == "" || scriptsRead) {
			t.Errorf("%s: contents %+v, scripts read %v, %v", c.name, contents, scriptsRead, err)
		}
		if !c.gone && !errors.Is(err, c.err) {
			t.Errorf("%s: contents with %v, want the store's error", c.name, err)
		}
	}
}
