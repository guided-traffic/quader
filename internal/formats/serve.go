package formats

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver/content"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// ServeMode says what a stored item is served for, and so how far ServeCheck may
// go (C-8).
type ServeMode uint8

const (
	// ServeStored decides on the stored marks only and never contacts an upstream:
	// /files/, a remote's cache view, virtual tiers 1 and 2.
	ServeStored ServeMode = iota + 1
	// ServeMayRevalidate lets the format's own route revalidate a stale document
	// first (Q-NPM-13).
	ServeMayRevalidate
)

// ServeRoute runs rq.Route.Handler with the guarantees the core owes every
// route; the dispatcher and the conformance kit both call it, so the kit tests
// the code that runs in production.
//
//   - A route of kind Download, Metadata, Computed or Volatile writes through the
//     content wrapper of R-ARCH-007: the headers hold whatever the handler does to
//     them. A Volatile route (a search) may return package-derived bytes; it carries
//     the headers of Metadata, without Content-Disposition (Q-ARCH-258). sameOrigin
//     selects the stricter resource policy when a session cookie authenticated the
//     request (Q-ARCH-86).
//   - The handler's context carries the repositories the request may name: a read
//     store or a package writer refuses any other (Q-ARCH-260).
//   - A panic is recovered and logged with the format and the route; the request
//     answers 500 through WriteError when no byte has left (R-ARCH-028). A
//     panic of http.ErrAbortHandler passes through, and so does the abort of a
//     connection whose status line is out.
//   - An error the handler returns before the status line is rendered by
//     [Format.WriteError], in the protocol's own shape. One it returns after the
//     status line cannot be reported any more and aborts the connection; it is
//     logged as a failure of the route unless it is the cancel of a client that left.
//   - On an endpoint with exposure rules no answer carries Cache-Status or
//     Quader-Resolved-From, whoever set it (the format, the remote or the virtual
//     engine, an error's headers): the first tells whether the addressed repository
//     proxies an upstream and whether the item was fetched lately, the second names
//     a member, and the endpoint's consumers are to see neither (R-EP-018, Q-EP-60).
//   - The error of a virtual repository's route on such an endpoint is worded as the
//     addressed repository's, whichever member, engine or format returned it, so no
//     answer names a member (R-EP-018, Q-EP-56). A format does nothing for it.
//   - No 404 carries Cache-Status, on any endpoint: a hidden item's 404 is decided before any lookup and carries none, so a missing
//     item's must not either, or the header would tell the two apart (R-AUTHZ-016, Q-ARCH-1254). The log keeps an error's
//     Cache-Status ([errs.LogAnswer]).
func ServeRoute(f Format, w http.ResponseWriter, rq *Request, sameOrigin bool) {
	tw := &trackWriter{ResponseWriter: w}
	if rq.Endpoint.Rules {
		tw.hide = hiddenUnderRules
	}
	addressed := answersForMembers(rq)
	var out http.ResponseWriter = tw
	if rq.Route.Kind.WrapsContent() {
		kind := content.Document
		if rq.Route.Kind == Download {
			kind = content.File
		}
		out = content.Wrap(tw, kind, path.Base(rq.Path.Path), sameOrigin)
	}
	log := requestLog(rq)
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
			panic(rec)
		}
		log.Error("panic in a format route", "format", rq.Repo.Format, "route", rq.Route.Name,
			"panic", fmt.Sprint(rec), "stack", string(debug.Stack()))
		if tw.wrote {
			panic(http.ErrAbortHandler)
		}
		renderError(f, tw, rq, errs.E(errs.Internal, errs.CodeInternal, ""))
	}()
	if c := rq.Route.Constant; c != nil {
		// The dispatcher answers a constant route before the decision (ServeConstant); every other path to it (the kit) gets the same
		// bytes here.
		if err := writeConstant(out, rq.Request, c, func(route string) string { return rq.Host.Links(rq).Page(route) }); err != nil {
			renderError(f, tw, rq, err)
		}
		return
	}
	err := rq.Route.Handler(withRepositories(rq.Context(), rq), rq, out)
	if err == nil {
		if !tw.wrote {
			tw.scrub(http.StatusOK) // the server writes the status line
		}
		return
	}
	if tw.wrote {
		if errors.Is(err, context.Canceled) && rq.Context().Err() != nil {
			// The client left: nothing of Quader's failed, and a fill it started goes on (R-REPO-026). A Bastion whose caller left after
			// the whole body ends its request so while the handler still waits for the fill's commit (measured on 2026-12-16).
			log.Info("the client went away after the status line", "format", rq.Repo.Format, "route", rq.Route.Name)
		} else {
			log.Error("a format route failed after its status line", "format", rq.Repo.Format, "route", rq.Route.Name, "error", err)
		}
		panic(http.ErrAbortHandler)
	}
	// A refusal of the delivery rules that reaches the client is recorded once, wherever it was decided (R-CUR-004): a member's
	// refusal that a virtual repository's walk passed over is no answer and is not recorded.
	if rf, ok := rules.RefusalOf(err); ok && rq.Host != nil {
		rq.Host.RecordRefusal(rq.Context(), rq, rf)
	}
	if addressed {
		err = addressedAnswer(rq, err)
	}
	renderError(f, tw, rq, err)
}

// ServeConstant writes the answer of a route that declares [Route.Constant] (Q-ARCH-1500, ADR-907) through the content wrapper of
// R-ARCH-007. The dispatcher calls it after the match and before the decision: nothing it writes depends on the caller, the repository
// or anything but the request's method, its If-None-Match and, for a constant that names a page, its endpoint: page is the address of a
// screen there, "" where the endpoint names none. The error is that endpoint's 404, before a byte is written; the caller renders it in
// the format's shape.
func ServeConstant(w http.ResponseWriter, r *http.Request, route *Route, page func(route string) string) error {
	return writeConstant(content.Wrap(w, content.Document, path.Base(route.Template), false), r, route.Constant, page)
}

// writeConstant is the answer of a constant: 200 with the body, its content type and the strong ETag of its SHA-256, revalidated by
// If-None-Match with 304; a HEAD gets the headers alone. A constant that names a page is 303 to it.
func writeConstant(w http.ResponseWriter, r *http.Request, c *ConstantAnswer, page func(route string) string) error {
	if c.Page != "" {
		address := page(c.Page)
		if address == "" {
			return errs.E(errs.NotFound, errs.CodeNotFound, "This endpoint names no page of the web interface.")
		}
		w.Header().Set("Location", address)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusSeeOther)
		return nil
	}
	sum := sha256.Sum256([]byte(c.Body))
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "no-cache")
	if namesETag(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", c.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(c.Body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, c.Body)
	}
	return nil
}

// namesETag reports whether an If-None-Match header names the ETag, by the weak comparison of RFC 9110 section 13.1.2, or is "*".
func namesETag(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// WrapsContent reports whether the core wraps the response of a route of this kind
// in the content headers of R-ARCH-007: the kinds that serve stored content or
// package documents, and Volatile, whose answer (a search) is derived from package
// metadata. Content-Disposition is added for Download alone. A route of any other
// kind returns no package-derived bytes (R-ARCH-010 check 7).
func (k RouteKind) WrapsContent() bool { return k.ServesContent() || k == Volatile }

// renderError writes an error response on the plain writer: an error is no stored
// content, so it does not carry Content-Disposition. The request it hands WriteError
// names the route ([RouteOf]). A 404's own sentence and cause go to the log, which is
// where an operator reads why an item is missing: the answer says no more than the
// one not found of R-AUTHZ-016.
func renderError(f Format, w http.ResponseWriter, rq *Request, err error) {
	w.Header().Del("Content-Disposition")
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		attrs := []any{"format", rq.Repo.Format, "route", rq.Route.Name, "code", e.Code, "detail", e.Detail}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		requestLog(rq).Debug("a format route answered not found", attrs...)
	}
	f.WriteError(w, rq.WithContext(context.WithValue(rq.Context(), routeKey{}, rq.Route)), err)
}

type routeKey struct{}

// RouteOf returns the route whose handler failed with the error a format's WriteError renders. ok is false for an error the
// dispatcher renders before a route's handler runs: a path no route takes, a repository that does not exist or that the caller
// may not read, the refusal of a stage of the chain. A format whose protocol names a 404 by what the request addresses (OCI's
// MANIFEST_UNKNOWN and BLOB_UNKNOWN) reads the route here, so that a hidden item answers the 404 of a missing one on the same
// route (R-AUTHZ-016).
func RouteOf(r *http.Request) (*Route, bool) {
	rt, ok := r.Context().Value(routeKey{}).(*Route)
	return rt, ok && rt != nil
}

// trackWriter remembers that the status line is out, and removes the headers the
// answer must not carry when it goes out.
type trackWriter struct {
	http.ResponseWriter
	wrote bool
	hide  []string
}

// scrub removes the hidden headers, and Cache-Status from a 404; the status line with code follows.
func (w *trackWriter) scrub(code int) {
	for _, h := range w.hide {
		w.ResponseWriter.Header().Del(h)
	}
	if code == http.StatusNotFound {
		w.ResponseWriter.Header().Del("Cache-Status")
	}
}

func (w *trackWriter) WriteHeader(code int) {
	w.scrub(code)
	if code >= 200 {
		w.wrote = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *trackWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.scrub(http.StatusOK)
	}
	w.wrote = true
	return w.ResponseWriter.Write(p)
}

func (w *trackWriter) Flush() {
	if !w.wrote {
		w.scrub(http.StatusOK)
	}
	w.wrote = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *trackWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Base gives a format the defaults for what it lacks: no-op storage hooks, no
// adapters, no setup templates, no serve-time check and the problem+json error
// shape. A format embeds it and implements Descriptor, Routes, Match
// (MatchRoutes over its routes), Classify and PackageDocumentPath itself: Base
// cannot see the routes of the type that embeds it.
type Base struct{}

// IngestOptions asks nothing of the pipeline.
func (Base) IngestOptions(*Request) IngestOptions { return IngestOptions{} }

// Inspect reads nothing: the upload is an opaque file.
func (Base) Inspect(context.Context, InspectInput) (*Inspection, error) { return nil, nil }

// OnCommit does nothing.
func (Base) OnCommit(context.Context, Tx, CommitEvent) error { return nil }

// OnItemsRemoved does nothing.
func (Base) OnItemsRemoved(context.Context, Tx, ItemsEvent) error { return nil }

// ServeCheck refuses nothing.
func (Base) ServeCheck(context.Context, Host, RepoRef, ItemRef, ServeMode) error { return nil }

// Remote is nil: the format has no remote class.
func (Base) Remote() RemoteAdapter { return nil }

// Virtual is nil: the format has no virtual class.
func (Base) Virtual() VirtualAdapter { return nil }

// Exposure is nil: the format is not exposable on an endpoint with rules.
func (Base) Exposure() ExposureAdapter { return nil }

// Signatures is nil: a format declares its signatures itself, and Register refuses a format that does not (R-SIG-022).
func (Base) Signatures() SignatureAdapter { return nil }

// SetupTemplates is empty.
func (Base) SetupTemplates() []SetupTemplate { return nil }

// Guide is empty.
func (Base) Guide() []GuideSection { return nil }

// WriteError renders the error as problem+json (R-ARCH-023).
func (Base) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	errs.Write(w, r, err, w.Header().Get("X-Request-Id"), observability.LoggerFrom(r.Context()))
}

// requestLog is the logger of a request: the one the dispatcher handed over, else the one of the request's context (the replica's,
// R-OPS-009). It is never the process's default logger, whose lines carry none of the replica's fields.
func requestLog(rq *Request) *slog.Logger {
	if rq.Log != nil {
		return rq.Log
	}
	if rq.Request != nil {
		return observability.LoggerFrom(rq.Context())
	}
	return observability.LoggerFrom(context.Background())
}
