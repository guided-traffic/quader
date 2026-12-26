package formathost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages/reread"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// rereadFiles holds one marked file: its stamp, whether the transaction finds the bytes that were read, and what was written.
type rereadFiles struct {
	file    reread.File
	gone    bool
	stamp   string
	changed bool
	locked  int
	refused []string // the codes of the stamps written
}

func (f *rereadFiles) File(context.Context, int64) (reread.File, bool, error) {
	return f.file, !f.gone, nil
}

func (f *rereadFiles) Lock(context.Context, meta.Tx, int64, []byte) (int64, bool, error) {
	f.locked++
	return 0, !f.changed, nil
}

func (f *rereadFiles) Property(_ context.Context, _ meta.Tx, _ int64, key string) (string, error) {
	return map[string]string{"tf.unread": errs.CodeInvalid, "tf.unreadBy": f.stamp}[key], nil
}

func (f *rereadFiles) Refused(_ context.Context, _ reread.File, _, code string, _ reread.Reader) error {
	f.refused = append(f.refused, code)
	return nil
}

// memBlob is the store with one object: it counts the opens, and fails after a few bytes when broken is set.
type memBlob struct {
	body   []byte
	broken error
	opens  int
}

func (b *memBlob) Open(_ context.Context, _ blob.Digest, _ int64, o blob.OpenOptions) (io.ReadCloser, error) {
	b.opens++
	body := b.body
	if o.Range != nil {
		body = body[o.Range.Offset : o.Range.Offset+o.Range.Length]
	}
	if b.broken == nil {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	return io.NopCloser(io.MultiReader(bytes.NewReader(body[:1]), brokenReader{b.broken})), nil
}

type brokenReader struct{ err error }

func (r brokenReader) Read([]byte) (int, error) { return 0, r.err }

type oneRepo struct{ repository.Reader }

func (oneRepo) ByID(context.Context, int64) (repository.Repository, error) {
	return repository.Repository{ID: "1", Name: qname.Repo{Project: "acme", Key: "fetched"}, Class: repository.Remote, Format: string(testformat.ID)}, nil
}

// TestR_STOR_019_ASecondReadWritesNothingItCannotStandFor: a file that is gone, settled for this release or stamped by a newer one is not
// opened; a store that fails under the reader ends the attempt with its error, whatever the reader made of the cut stream, and leaves no
// stamp; a file another write replaced since it was read is left alone; one a fetch would refuse, or whose object is lost, gets the stamp
// and keeps its mark's code. Unit, files of a few bytes, milliseconds. What a taken and a still refused file end as is kit check 39's.
func TestR_STOR_019_ASecondReadWritesNothingItCannotStandFor(t *testing.T) {
	const release, tgz = "v0.412.0", "left-pad/-/left-pad-1.0.0.tgz"
	f := testformat.With(testformat.MarksUnread)
	own := RereadReader(release, f)
	down := errors.New("the object store does not answer")
	for _, c := range []struct {
		name    string
		path    string
		files   rereadFiles
		broken  error
		outcome string
		err     error
		opens   int
		stamps  int
	}{
		{name: "gone", path: tgz, files: rereadFiles{gone: true}, outcome: RereadNothing},
		{name: "read by this release", path: tgz, files: rereadFiles{stamp: own.Stamp()}, outcome: RereadNothing},
		{name: "read by a newer release", path: tgz, files: rereadFiles{stamp: RereadReader("v0.413.0", f).Stamp()}, outcome: RereadNothing},
		{name: "the store fails", path: tgz, broken: down, outcome: RereadNothing, err: down, opens: 1},
		{name: "replaced since it was read", path: tgz, files: rereadFiles{stamp: RereadReader("v0.411.0", f).Stamp(), changed: true}, outcome: RereadNothing, opens: 1},
		{name: "refused as a fetch", path: "left-pad/-/left-pad-1.0.0.tgz" + testformat.SignatureSuffix, outcome: RereadRefused, stamps: 1},
		{name: "a lost object", path: tgz, files: rereadFiles{file: reread.File{Lost: true}}, outcome: RereadRefused, stamps: 1},
	} {
		t.Run("R-STOR-019 "+c.name, func(t *testing.T) {
			body := testformat.Tarball("left-pad", "1.0.0")
			sum := sha256.Sum256(body)
			fs, store := &c.files, &memBlob{body: body, broken: c.broken}
			fs.file = reread.File{Item: 7, RepoID: 1, Format: string(testformat.ID), Path: c.path, SHA256: sum[:], Size: int64(len(body)), Lost: fs.file.Lost}
			x := &Rereader{
				Deps: Deps{Formats: func(string) (formats.Format, bool) { return f, true }}, DB: openRunner{}, Files: fs, Blobs: store, Repos: oneRepo{}, Release: release,
			}
			res, err := x.Read(t.Context(), 7)
			if res.Outcome != c.outcome || !errors.Is(err, c.err) || (err != nil) != (c.err != nil) {
				t.Errorf("the outcome %+v, %v; want %s, %v", res, err, c.outcome, c.err)
			}
			if store.opens != c.opens || len(fs.refused) != c.stamps {
				t.Errorf("%d opens and the stamps %q, want %d and %d", store.opens, fs.refused, c.opens, c.stamps)
			}
			if len(fs.refused) > 0 && fs.refused[0] != "" {
				t.Errorf("the mark's code became %q", fs.refused[0])
			}
		})
	}
}

// TestR_STOR_019_AStoredObjectIsReadInRanges: the reader at offsets of a stored object answers the object's bytes across the edge of its
// window and io.EOF at its end, and small steps through one window cost one request. Unit, 600 KiB in memory, a millisecond.
func TestR_STOR_019_AStoredObjectIsReadInRanges(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 600<<10/16)
	store := &memBlob{body: body}
	sp := &rereadSpool{ctx: t.Context(), blobs: store, file: reread.File{Size: int64(len(body))}}
	ra, err := sp.ReaderAt()
	if err != nil {
		t.Fatal(err)
	}
	p := make([]byte, 100)
	for off := range int64(50) {
		if n, err := ra.ReadAt(p, off*100); n != 100 || err != nil || !bytes.Equal(p, body[off*100:off*100+100]) {
			t.Fatalf("at %d: %d bytes, %v", off*100, n, err)
		}
	}
	if store.opens != 1 {
		t.Errorf("fifty steps cost %d requests, want 1", store.opens)
	}
	edge := int64(rereadWindow - 50)
	if n, err := ra.ReadAt(p, edge); n != 100 || err != nil || !bytes.Equal(p, body[edge:edge+100]) {
		t.Errorf("across the window's edge: %d bytes, %v", n, err)
	}
	if n, err := ra.ReadAt(p, int64(len(body))-10); n != 10 || !errors.Is(err, io.EOF) {
		t.Errorf("at the end: %d bytes, %v, want 10 and io.EOF", n, err)
	}
	if sp.failed() != nil {
		t.Errorf("the end of the object counts as a failure of the store: %v", sp.failed())
	}
}
