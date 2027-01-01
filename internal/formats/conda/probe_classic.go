package conda

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
)

// A channel without a shard index is read by its classic ones, so the stage index counts the records of noarch's (R-CONDA-016,
// Q-CONDA-109750): those a remote reads and those it leaves out, each alone, with why the first (Q-CONDA-36220). The index streams from the
// fetch into the reader a remote reads with, and nothing of it is held.
//
//	repodata.json.zst, where the upstream has none or refuses it repodata.json
//	every record read, or the end of the stage's time near ─▶ passes with the counts
//	no record reads, no index, another answer              ─▶ ReasonClassicIndexUnreadable

// ReasonClassicIndexUnreadable is a channel whose clients read noarch's classic index, and a remote does not.
const ReasonClassicIndexUnreadable = "conda_classic_index_unreadable"

// The facts of the count. An index not read to its end states FactRecordsAtLeast in place of FactRecords.
const (
	FactRecords        = "records"
	FactRecordsAtLeast = "recordsAtLeast"
	FactRecordsLeftOut = "recordsLeftOut"
	FactFirstLeftOut   = "firstLeftOut"
)

// classicCountSlack is how long before the end of the stage's time the count stops, so that what it read is told.
const classicCountSlack = time.Second

// errCounted ends the fetch of an index the reader is done with.
var errCounted = errors.New("conda: the reader of the index is done")

// classicCount is what a pass over a classic index found: the records that read, those left out, and what ended the pass before the
// document's end.
type classicCount struct {
	records int
	unread  repodata.Unread
	err     error
}

// probeClassic adds to v what noarch's classic index holds, or fails it.
func probeClassic(ctx context.Context, r formats.ProbeRun, v formats.ProbeVerdict) formats.ProbeVerdict {
	timed := ctx
	if end, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		timed, cancel = context.WithDeadline(ctx, end.Add(-classicCountSlack))
		defer cancel()
	}
	a, n, err := countClassic(timed, r, FileRepodataZst)
	if absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone; absent || errs.ForbidsPath(a.Status, a.Header) {
		a, n, err = countClassic(timed, r, FileRepodata)
	}
	late := ctx.Err() == nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(n.err, context.DeadlineExceeded))
	switch {
	case a.Status != 0 && (a.Status < http.StatusOK || a.Status >= http.StatusMultipleChoices):
		v.Code, v.Message = ReasonClassicIndexUnreadable, a.Address+" answered "+strconv.Itoa(a.Status)+
			". Clients of a channel without a shard index read this one."
		return v
	case late && n.records > 0:
		v.Facts = append(v.Facts, formats.ProbeFact{Name: FactRecordsAtLeast, Value: strconv.Itoa(n.records)})
	case err != nil:
		v.Err = err
		return v
	case untrusted.NoRoom(n.err): // says nothing of the index
		v.Err = n.err
		return v
	case n.err != nil:
		v.Code, v.Message = ReasonClassicIndexUnreadable, a.Address+": "+detailOf(invalidUpstream("classic index", n.err))
		return v
	default:
		v.Facts = append(v.Facts, formats.ProbeFact{Name: FactRecords, Value: strconv.Itoa(n.records)})
	}
	v.Facts = append(v.Facts, formats.ProbeFact{Name: FactRecordsLeftOut, Value: strconv.Itoa(n.unread.Count)})
	if n.unread.Count > 0 {
		v.Facts = append(v.Facts, formats.ProbeFact{Name: FactFirstLeftOut, Value: truncate(n.unread.First.Error(), 300)})
	}
	return v
}

// countClassic asks a classic index of noarch and counts its records while it arrives. err is the failure of the request or of the
// transfer, or what the reader failed with beside the document (a panic); what is wrong with the document is the count's.
func countClassic(ctx context.Context, r formats.ProbeRun, file string) (formats.ProbeAnswer, classicCount, error) {
	pr, pw := io.Pipe()
	var n classicCount
	done := make(chan error, 1)
	panics.Go(observability.LoggerFrom(ctx), "the count of a Conda channel's classic index", func() {
		n = countRecords(ctx, pr, file == FileRepodataZst)
	}, func(panicked error) {
		_ = pr.CloseWithError(errCounted)
		done <- panicked
	})
	a, err := r.Fetch(ctx, noarch+"/"+file, &documentWriter{w: pw})
	_ = pw.CloseWithError(err)
	if panicked := <-done; panicked != nil {
		return a, classicCount{}, errs.Wrap(panicked, "conda: the count of a classic index")
	}
	if e, ok := errs.As(err); ok && e.Code == errs.CodeUpstreamItemTooLarge {
		n.err, err = err, nil // the document's fault, as it is a fill's
	} else if errors.Is(err, errCounted) {
		err = nil
	}
	return a, n, err
}

// countRecords reads the classic index r as a remote does, to its end or to what ends the reading, the end of ctx among it.
func countRecords(ctx context.Context, r io.Reader, zst bool) classicCount {
	plain, closeFn, err := classicReader(ctx, r, zst)
	if err != nil {
		return classicCount{err: err}
	}
	defer closeFn()
	var n classicCount
	n.unread, n.err = eachRecord(untrusted.WithContext(ctx, plain), func(repodata.Entry) bool { n.records++; return true })
	if n.err == nil {
		_, n.err = io.Copy(io.Discard, r) // what a stream holds behind its last frame, so that the fetch ends as it would
	}
	return n
}

// detailOf is the sentence of a refusal.
func detailOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Detail
	}
	return err.Error()
}

// documentWriter passes a document on to w, up to the bytes a remote stores of one.
type documentWriter struct {
	w io.Writer
	n int64
}

func (d *documentWriter) Write(p []byte) (int, error) {
	if d.n += int64(len(p)); d.n > MaxDocumentBytes {
		return 0, tooLarge("classic index", MaxDocumentBytes, d.n)
	}
	return d.w.Write(p)
}
