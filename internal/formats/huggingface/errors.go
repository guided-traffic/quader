package huggingface

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// The error shape of the Hub (R-HF-010, Q-HF-10): the body {"error": "<message>"}, the message again in X-Error-Message and, where the
// case has one, the code the client raises its typed error by in X-Error-Code. A missing file of a known commit names the commit in
// X-Repo-Commit, which huggingface_hub caches as the file's absence.

// The headers of an error.
const (
	headerErrorCode    = "X-Error-Code"
	headerErrorMessage = "X-Error-Message"
	headerRepoCommit   = "X-Repo-Commit"
)

// The codes of X-Error-Code (R-HF-010).
const (
	codeRepoNotFound     = "RepoNotFound"
	codeRevisionNotFound = "RevisionNotFound"
	codeEntryNotFound    = "EntryNotFound"
)

// errorBody is the Hub's error body.
type errorBody struct {
	Error string `json:"error"`
}

// defaultChallenge is the challenge of a 401 that names none: a Quader token as a Bearer token, which HF_TOKEN sends (R-HF-009).
const defaultChallenge = `Bearer realm="quader"`

// WriteError renders an error in the Hub's shape (R-HF-010). The chain's refusals on the format's paths are rendered here too
// (Q-ARCH-214). A 404 without a code of its own is RepoNotFound on a path of a model (a model the upstream does not have, or one the
// caller may not read, R-AUTHZ-016) and EntryNotFound on any other path (R-HF-003). A rate limit of the upstream, which the engine
// answers 503 (R-REPO-029), is a 429 with the RateLimit field here, as Quader's own: huggingface_hub waits for its t (R-HF-010).
func (f Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	text = headerText(text)
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	if e.Kind == errs.NotFound && h.Get(headerErrorCode) == "" {
		h.Set(headerErrorCode, notFoundCode(f, r))
	}
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set(headerErrorMessage, text)
	status := p.Status
	switch e.Kind {
	case errs.Unauthenticated:
		c := e.Challenge
		if c == "" {
			c = defaultChallenge
		}
		h.Set("WWW-Authenticate", c)
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
	case errs.RateLimited:
		rateLimit(h, e.RetryAfter)
	case errs.Unavailable:
		if e.Code == errs.CodeUpstreamRateLimited || e.Code == errs.CodeMirrorRateLimited {
			status = http.StatusTooManyRequests
			rateLimit(h, e.RetryAfter)
			break
		}
		h.Set("Retry-After", retryAfterSeconds(e.RetryAfter))
	default:
		if e.RetryAfter > 0 {
			h.Set("Retry-After", retryAfterSeconds(e.RetryAfter))
		}
	}
	body, mErr := json.Marshal(errorBody{Error: text})
	if mErr != nil { // cannot happen: a string only
		body = []byte(`{"error":"internal error"}`)
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	if level, failed := errs.FailureLevel(r, p.Status, e); failed {
		attrs := []any{"request_id", h.Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Log(r.Context(), level, "huggingface request failed", attrs...)
	}
}

// notFoundCode is the X-Error-Code of a 404 that names none: RepoNotFound when the request is one of a model's or a dataset's routes.
// The route is the one the dispatcher matched ([formats.RouteOf], Q-ARCH-1260); a refusal made before a route's handler runs names none,
// and the request's path is matched again.
func notFoundCode(f Format, r *http.Request) string {
	if r == nil {
		return codeEntryNotFound
	}
	rt, ok := formats.RouteOf(r)
	if !ok && r.URL != nil {
		rt, _, _ = f.Match(r.Method, repoRelative(r.URL.EscapedPath()))
	}
	return routeNotFoundCode(rt)
}

// routeNotFoundCode is the X-Error-Code of a 404 on a route: RepoNotFound on a route that names a model or a dataset, EntryNotFound on
// any other and on none.
func routeNotFoundCode(rt *formats.Route) string {
	if rt != nil && rt.PackageParam == paramModel {
		return codeRepoNotFound
	}
	return codeEntryNotFound
}

// repoRelative cuts /api/huggingface/<project>/<key>/ off a request path; a path of another shape is returned as it is.
func repoRelative(escaped string) string {
	seg := strings.SplitN(strings.TrimPrefix(escaped, "/"), "/", 5)
	if len(seg) == 5 && seg[0] == "api" && seg[1] == string(ID) {
		return seg[4]
	}
	return escaped
}

// headerText is a message as a header value carries it: one line of printable characters.
func headerText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// rateLimit writes the wait of a 429 twice: Retry-After, and the RateLimit field whose t huggingface_hub sleeps for, plus one second
// (R-HF-010).
func rateLimit(h http.Header, wait time.Duration) {
	secs := retryAfterSeconds(wait)
	h.Set("Retry-After", secs)
	h.Set("RateLimit", `"quader";r=0;t=`+secs)
}

// retryAfterSeconds is a wait in whole seconds, at least one.
func retryAfterSeconds(d time.Duration) string {
	s := int64((d + time.Second - 1) / time.Second)
	return strconv.FormatInt(max(s, 1), 10)
}

// The three 404s below carry the one not found of a missing or hidden resource as their message (R-AUTHZ-016): the client types its
// error by X-Error-Code alone, and a model the caller may not read answers the bytes of a model the upstream does not have. What was
// missing goes to the log as the cause.

// repoNotFound is the 404 of a model or a dataset the repository cannot serve: a name that is no package of the format, or one its
// upstream does not have.
func repoNotFound(pkg string) error {
	return errs.NotFoundBecause("there is no "+strings.TrimPrefix(named(pkg), "the "), errs.WithHeader(headerErrorCode, codeRepoNotFound))
}

// revisionNotFound is the 404 of a branch or tag the model or the dataset does not have.
func revisionNotFound(pkg, rev string) error {
	return errs.NotFoundBecause(named(pkg)+" has no revision "+quote(rev), errs.WithHeader(headerErrorCode, codeRevisionNotFound))
}

// entryNotFound is the 404 of a path a known commit does not have, with the commit, which the client caches as the file's absence.
func entryNotFound(commit, path string) error {
	return errs.NotFoundBecause("the commit "+commit+" has no path "+quote(path),
		errs.WithHeader(headerErrorCode, codeEntryNotFound), errs.WithHeader(headerRepoCommit, commit))
}

// upstreamBroken is the 502 of an upstream document the format refuses (R-HF-016): nothing of it is stored.
func upstreamBroken(detail string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream sent a document Quader refuses: "+detail+".",
		append(opts, errs.WithOwnRule())...)
}

// maxQuoted bounds what a message repeats of a name, in bytes: a branch's or a tag's name whole, not a line of 16 MiB in the body and in
// X-Error-Message, whose size a proxy bounds.
const maxQuoted = 255

// quote writes a name or a path of a message in double quotes, cut after maxQuoted bytes with three dots behind the quotes.
func quote(s string) string {
	if len(s) <= maxQuoted {
		return strconv.Quote(s)
	}
	n := maxQuoted
	for n > maxQuoted-utf8.UTFMax && !utf8.RuneStart(s[n]) {
		n--
	}
	return strconv.Quote(s[:n]) + "..."
}
