package formathost

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Why a copy's fetch of a file through its source remote failed (storage.md R-STOR-019, Q-STOR-21860): classified once for every format,
// as a download of the file is, and worded for whoever may copy.
//
//	route's error ──▶ proxy.Describe (class, side, step, status, bound, recourse) ──▶ a code of a client's own read: by its kind
//	                                                                                          │
//	message = what the copy lacks (the format) + why (the error's own words, or the class's) + whether another copy can help ◀──┘

// readForCopy runs the route of a copy's fetch and returns the error its read ended with, under an attempt log of its own, which
// proxy.Describe reads the upstream's last answer from. An answer the engine cut because its body had begun ends the route with
// http.ErrAbortHandler, which would end the copy's own request: here it is the error the engine cut it for.
func readForCopy(rq *formats.Request) (err error) {
	ctx, end := workmem.Gather(proxy.WithAttemptLog(rq.Context())) // a copy of many files holds what the read of one charges
	defer end()
	rq.Request = rq.WithContext(ctx)
	defer func() {
		p := recover()
		if p == nil {
			return
		}
		if e, ok := p.(error); !ok || !errors.Is(e, http.ErrAbortHandler) {
			panic(p)
		}
		if err = proxy.AttemptLogOf(ctx).Cut(); err == nil {
			err = errs.E(errs.Unavailable, errs.CodeUnavailable, "The transfer ended before the whole file had arrived.")
		}
	}()
	w := &discard{h: http.Header{}}
	switch err := rq.Route.Handler(ctx, rq, w); {
	case err != nil:
		return err
	case w.status == http.StatusNotFound:
		return errs.NotFoundBecause("the route answered the copy's read with 404 itself")
	case w.status >= http.StatusBadRequest:
		return errs.E(errs.Internal, errs.CodeInternal, "The route answered the copy's read with "+strconv.Itoa(w.status)+" itself.")
	}
	return nil
}

// notKept is the failure of a read that ended well and left nothing in the remote: a pass-through remote stores nothing it fetches; any
// other could not store the file, which the engine then gave its reader alone, for the object store's error cause (proxy's
// AttemptLog.Unstored): a full one refuses the next copy as well.
func notKept(source repository.Repository, cause error) error {
	if rem, err := proxy.NewRemote(source); err == nil && !rem.Settings.Cache.StoreArtifacts {
		return errs.E(errs.Conflict, errs.CodeConflict, source.Name.String()+" stores none of the files it fetches, so the copy has none to take.")
	}
	if object.IsFull(cause) {
		return errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded,
			source.Name.String()+" fetched the file, and it could not be stored because the object store is full or over its quota.", errs.WithCause(cause))
	}
	return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, source.Name.String()+" fetched the file, and it could not be stored.")
}

// copyFetchRefused is the refusal of a unit whose file path the source remote could not fetch for err: the format's code and sentence of
// what the copy lacks, then why, then whether another copy can help. An error inside Quader is told to its caller as such alone, so the log
// keeps it.
func (s *FilesSeam) copyFetchRefused(ctx context.Context, source repository.Repository, cf formats.CopyFetcher, path string, err error) error {
	lacks, ok := errs.As(cf.CopyFetchFailed(path))
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "The format "+source.Format+" does not say what a copy without "+path+" lacks.")
	}
	d, f := copyFetchFailure(ctx, err)
	if errs.KindOf(err) == errs.Internal {
		s.d.log().ErrorContext(ctx, "a copy could not fetch a file through its source remote",
			"repository", source.Name.String(), "path", path, "error", observability.Scrub(err.Error()))
	}
	upstream := ""
	if rem, rerr := proxy.NewRemote(source); rerr == nil {
		upstream = rem.Settings.URL
	}
	return &files.CopyFetchRefused{
		Code: lacks.Code, Text: strings.Join([]string{lacks.Detail, copyFetchWords(d, err, upstream), copyFetchFollows(f)}, " "), Fetch: f,
	}
}

// copyFetchFailure classifies err: d as a download's failure (R-CUR-034), f the part of it a copy's message carries. A code only a
// client's own read ends with has no row in that classification and falls to its class for an error inside Quader, which "may pass": here
// its kind decides, since a rule or a permission refuses the next copy as well. An offline remote stays so until somebody changes it, so
// for a copy, which nothing repeats by itself, it repeats, where a download of the queue waits for the remote.
func copyFetchFailure(ctx context.Context, err error) (d remotecuration.Failure, f items.CopyFetchFailure) {
	d = proxy.Describe(ctx, err)
	reason := d.Recourse(false)
	ee, known := errs.As(err)
	if known && d.Class == remotecuration.ClassInternal {
		switch ee.Kind {
		case errs.Internal, errs.Unavailable, errs.InsufficientStorage:
		case errs.RateLimited:
			d.Class, d.Step = remotecuration.ClassBound, remotecuration.StepRequest
		default:
			d.Class, d.Step, reason = remotecuration.ClassGateRefused, remotecuration.StepGate, remotecuration.RetryRepeats
		}
	}
	if d.Code == errs.CodeNotCachedOffline {
		reason = remotecuration.RetryRepeats
	}
	if d.Step == remotecuration.StepPlan {
		d.Step = remotecuration.StepRequest // a copy plans nothing
	}
	if known && reason == remotecuration.RetryMayPass && d.RetryAfter == 0 {
		d.RetryAfter = int((ee.RetryAfter + time.Second - 1) / time.Second)
	}
	if reason != remotecuration.RetryMayPass {
		d.RetryAfter = 0
	}
	return d, items.CopyFetchFailure{
		Class: d.Class, Side: d.Class.Side(), Step: d.Step, Code: d.Code, Status: d.Status, RetryAfter: d.RetryAfter, Bound: d.Bound,
		Retry: items.CopyFetchRetry{Decision: remotecuration.RetryNone, Reason: reason}, Trace: d.Trace,
	}
}

// copyFetchWords says why the fetch failed: the words the error answers its caller with, as a download of the file would, or the sentence
// of its class where those words say too little, or could name a host or an address, which not everybody who may copy may read (R-CUR-036).
func copyFetchWords(d remotecuration.Failure, err error, upstream string) string {
	switch d.Code {
	case errs.CodeForeignHostDenied:
		return "The upstream named a host that is neither its own nor one of the repository's extraHosts, so no request went there."
	case errs.CodeInsecureRedirect:
		return "The upstream named a cleartext address, and an https upstream is never left for cleartext."
	}
	switch d.Class {
	case remotecuration.ClassUpstreamAuth:
		if d.Code != errs.CodeForbidden { // a refusal the format read says itself what is to be done at the upstream
			return d.What()
		}
	case remotecuration.ClassTLS, remotecuration.ClassEgressDenied, remotecuration.ClassConfiguration:
		return d.What()
	case remotecuration.ClassBound:
		if d.Bound != nil {
			return d.What()
		}
	}
	told := "" // an error inside Quader keeps its words to the log
	if e, ok := errs.As(err); ok && e.Kind != errs.Internal {
		told = e.Detail
	}
	switch untold := told == "" || namesAnAddress(told, d.Addresses(upstream)); {
	case !untold && d.Code == errs.CodeNotCachedOffline:
		return told + " No request was sent."
	case !untold:
		return told
	}
	switch d.Code { // the sentences that speak of the download queue's next attempt, which a copy has none of: by code, then by class
	case errs.CodeServerBusy:
		return "This server had no memory free to read the file."
	case remotecuration.CodePreempted:
		return "Clients' downloads took the turn of the copy's request."
	case errs.CodeUpstreamPause:
		return "The upstream asked Quader to wait before it asks again. Nothing was sent."
	}
	switch d.Class {
	case remotecuration.ClassInternal:
		return "The fetch failed inside Quader; an administrator finds why in the server's log by the trace ID."
	case remotecuration.ClassUpstreamRateLimited:
		return "The upstream is rate limiting Quader."
	case remotecuration.ClassCircuitOpen:
		return "Quader holds the upstream as unavailable for now."
	}
	return d.What()
}

func namesAnAddress(text string, addresses []string) bool {
	if strings.Contains(text, "://") {
		return true
	}
	for _, a := range addresses {
		if strings.Contains(text, a) {
			return true
		}
	}
	return false
}

// copyFetchFollows says whether copying again can end otherwise, and when where a time is known.
func copyFetchFollows(f items.CopyFetchFailure) string {
	switch {
	case f.Retry.Reason == remotecuration.RetryRepeats:
		return "Copying it again ends the same until that is changed."
	case f.RetryAfter > 0:
		return "Copy it again in " + strconv.Itoa(f.RetryAfter) + " s."
	}
	return "Copy it again later."
}
