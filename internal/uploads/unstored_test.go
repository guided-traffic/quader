package uploads

import (
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // a digest the protocols name
	"crypto/sha1" //nolint:gosec // as above
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// refuseFrom lets the store take n writes of op and refuses the ones after them with kind; it takes every other call, as a full store
// does.
func (f *fixture) refuseFrom(op string, n int, kind object.ErrorKind) {
	f.obj.SetFault(func(o, key string) error {
		if o != op {
			return nil
		}
		if n--; n >= 0 {
			return nil
		}
		return &object.StoreError{Op: o, Key: key, Kind: kind}
	})
}

// refusals are where the store stops taking a body of two and a half parts, and what an outage keeps of it.
var refusals = map[string]struct {
	op   string
	n    int
	kept int64
}{
	"the multipart upload": {"create_multipart", 0, 0},
	"the first part":       {"upload_part", 0, 0},
	"the second part":      {"upload_part", 1, testPart},
	"the tail":             {"put", 0, 2 * testPart},
}

// TestR_STOR_118_APartTheStoreDoesNotTakeEndsTheStagingNotTheBody: whichever write the store does not take, a fill somebody reads goes
// through the body to its end and has all its digests and the store's error. A full store holds nothing of it afterwards. After an outage the
// next fill goes on behind the recorded parts of a body that was accepted, and nothing is left of one that was not.
func TestR_STOR_118_APartTheStoreDoesNotTakeEndsTheStagingNotTheBody(t *testing.T) {
	ctx := context.Background()
	data := random(2*testPart + testPart/2)
	want := blob.Digests{
		Size: int64(len(data)), SHA256: sha256.Sum256(data), SHA512: sha512.Sum512(data),
		SHA1: sha1.Sum(data), MD5: md5.Sum(data), //nolint:gosec // digests of the protocols
	}
	for name, c := range refusals {
		for _, e := range []struct{ full, accepted bool }{{true, true}, {false, true}, {false, false}} {
			kind := object.KindTransient
			if e.full {
				kind = object.KindFull
			}
			f, s := fillFixture(t)
			f.refuseFrom(c.op, c.n, kind)
			body := bytes.NewReader(data)
			o := stageOptions(data)
			o.ReadOn = true
			fill, err := s.StageFill(ctx, 3, body, o)
			if err != nil {
				t.Fatalf("%s, %+v: %v", name, e, err)
			}
			if got := fill.Spooled().Digests; got != want || body.Len() != 0 || !fill.Staged() || s.spool.Reserved() != 0 {
				t.Errorf("%s, %+v: digests %+v, %d bytes unread, staged %v", name, e, got, body.Len(), fill.Staged())
			}
			if err := fill.Unstored(); !blob.NotTaken(err) || object.IsFull(err) != e.full || !errors.Is(fill.Commit(ctx, f.commit), err) {
				t.Errorf("%s, %+v: unstored for %v", name, e, err)
			}
			if e.accepted {
				fill.Keep()
			}
			_ = fill.Close()
			f.obj.SetFault(nil)
			if e.full || !e.accepted || c.kept == 0 {
				f.ended(name + ", " + c.op)
				continue
			}
			st := claimed(t, s, theStage(t, s, c.kept))
			next, err := s.ContinueStage(ctx, st, bytes.NewReader(data[c.kept:]), stageOptions(data))
			if err != nil {
				t.Fatal(err)
			}
			if err := next.Commit(ctx, f.commit); err != nil || !f.stored(data) {
				t.Errorf("%s: the next fill stored the file %v: %v", name, f.stored(data), err)
			}
		}
	}
}

// TestR_STOR_118_TheBodyWaitsForNoAbortOfAStoreThatDoesNotAnswer: the multipart upload of a first part an outage refused is aborted when
// the caller has the whole body and ends the fill, kept or not, since the abort may take its whole timeout.
func TestR_STOR_118_TheBodyWaitsForNoAbortOfAStoreThatDoesNotAnswer(t *testing.T) {
	data := random(3 * testPart)
	for name, end := range map[string]func(*Fill){"kept": (*Fill).Keep, "closed": func(f *Fill) { _ = f.Close() }} {
		f, s := fillFixture(t)
		handed := make(chan struct{})
		f.obj.SetFault(func(op, key string) error {
			switch op {
			case "upload_part":
				return &object.StoreError{Op: op, Key: key, Kind: object.KindTransient}
			case "abort_multipart":
				select {
				case <-handed:
				case <-time.After(2 * time.Second):
					t.Errorf("%s: the body waited for the abort", name)
				}
			}
			return nil
		})
		o := stageOptions(data)
		o.ReadOn = true
		fill, err := s.StageFill(context.Background(), 3, bytes.NewReader(data), o)
		if err != nil {
			t.Fatal(err)
		}
		close(handed)
		end(fill)
		f.ended(name)
	}
}

// ended checks that the fixture's fills left neither a staging object nor an open row.
func (f *fixture) ended(name string) {
	f.t.Helper()
	f.nothingStaged()
	for _, r := range f.rows.sessions {
		if r.State != StateAborted {
			f.t.Errorf("%s: a row in state %v is left", name, r.State)
		}
	}
}

// TestR_STOR_118_ABodyReadOnIsHeldToItsLength: behind a refused part a body longer or shorter than announced, or cut by the upstream, is
// refused as any other. An outage keeps the stage of the one whose rest is still to be had.
func TestR_STOR_118_ABodyReadOnIsHeldToItsLength(t *testing.T) {
	data := random(3*testPart + 5)
	for name, c := range map[string]struct {
		body io.Reader
		want error
		kept bool
	}{
		"longer":  {bytes.NewReader(append(bytes.Clone(data), 1)), blob.ErrLengthMismatch, false},
		"shorter": {bytes.NewReader(data[:3*testPart]), blob.ErrLengthMismatch, true},
		"cut":     {failAfter{bytes.NewReader(data[:3*testPart])}, io.ErrUnexpectedEOF, true},
	} {
		for _, kind := range []object.ErrorKind{object.KindFull, object.KindTransient} {
			f, s := fillFixture(t)
			f.refuseFrom("upload_part", 1, kind)
			body := c.body
			if r, ok := body.(io.Seeker); ok {
				_, _ = r.Seek(0, io.SeekStart)
			} else {
				body = failAfter{bytes.NewReader(data[:3*testPart])}
			}
			o := stageOptions(data)
			o.ReadOn = true
			_, err := s.StageFill(context.Background(), 3, body, o)
			if !errors.Is(err, c.want) || blob.NotTaken(err) {
				t.Errorf("%s: %v, want the body's own error", name, err)
			}
			if c.kept && kind != object.KindFull {
				theStage(t, s, testPart)
				continue
			}
			f.ended(name)
		}
	}
}

// TestR_STOR_118_AFillNobodyReadsEndsAtTheRefusedPart: a fill without a reader, one of unknown length and one that continues a stage end
// with the store's error where it refused the part, and read nothing more. A full store drops the stage, the continued one too.
func TestR_STOR_118_AFillNobodyReadsEndsAtTheRefusedPart(t *testing.T) {
	ctx := context.Background()
	data := random(8 << 10) // more than the stager reads ahead
	for name, edit := range map[string]func(*FillOptions){
		"nobody reads":   func(o *FillOptions) { o.ReadOn = false },
		"unknown length": func(o *FillOptions) { o.Declared, o.Facts = -1, nil },
	} {
		f, s := fillFixture(t)
		f.refuseFrom("upload_part", 1, object.KindFull)
		o := stageOptions(data)
		o.ReadOn = true
		edit(&o)
		body := bytes.NewReader(data)
		if _, err := s.StageFill(ctx, 3, body, o); !object.IsFull(err) || body.Len() == 0 {
			t.Errorf("%s: %v with %d bytes unread", name, err, body.Len())
		}
		f.ended(name)
	}
	data = data[:4*testPart]
	for _, kind := range []object.ErrorKind{object.KindFull, object.KindTransient} {
		f, s := fillFixture(t)
		cutAfter(t, s, data, testPart, stageOptions(data))
		st := claimed(t, s, theStage(t, s, testPart))
		f.refuseFrom("upload_part", 1, kind)
		o := stageOptions(data)
		o.ReadOn = true
		_, err := s.ContinueStage(ctx, st, bytes.NewReader(data[testPart:]), o)
		if errKind(err) != map[object.ErrorKind]errs.Kind{object.KindFull: errs.InsufficientStorage, object.KindTransient: errs.Unavailable}[kind] {
			t.Errorf("continued: %v", err)
		}
		if kind == object.KindFull {
			f.ended("continued")
			continue
		}
		theStage(t, s, 2*testPart)
	}
}
