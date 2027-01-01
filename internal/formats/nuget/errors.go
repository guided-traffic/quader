package nuget

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// headerSessionID is the request header a NuGet client numbers the requests of one command
// with. It is logged so the requests of one restore can be correlated (R-NUGET-002) and
// never used for a decision; X-NuGet-Protocol-Version and X-NuGet-Client-Version are
// ignored.
const headerSessionID = "X-NuGet-Session-Id"

// recordClientFacts adds the access-log fields of R-NUGET-002 to the request record. The
// value comes from the client; the record clips and scrubs it.
func recordClientFacts(r *http.Request) {
	info := observability.RequestInfoFrom(r.Context())
	if info == nil {
		return
	}
	if v := cleanField(r.Header.Get(headerSessionID)); v != "" {
		info.SetField("nuget-session-id", v)
	}
}

// cleanField drops the control characters of a header value.
func cleanField(v string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, v)
}

// challenge is the WWW-Authenticate value of every 401 on a NuGet endpoint, exactly
// (R-NUGET-012): NuGet clients answer Basic, and offering NTLM or Negotiate besides it would
// make a client send Basic only after it restricted its valid authentication types.
const challenge = `Basic realm="quader"`

// maxRetryAfter bounds the Retry-After of a NuGet protocol endpoint whatever value the owning
// page computes (R-NUGET-002): a client counts the wait against the one timeout of its
// command, and a longer value would spend a push's budget on waiting. The descriptor declares it as
// catalog.Facts.Bastion.RetryAfterMax, so a Bastion's own refusals tell the same (R-BAS-058); kit check 19 holds the two equal.
const maxRetryAfter = 30 * time.Second

// headerWarning is the header NuGet's clients print as a warning on any answer, an error's
// included: `dotnet restore` of the .NET SDK 10.0.403 (NuGet 7.9.0) prints `warning : <value>`
// once for every attempt of a download (measured on 2026-11-23, signatures.md Q-SIG-241).
const headerWarning = "X-NuGet-Warning"

// downloadCheck reports whether a code is an answer of the checks of a download (signatures.md
// R-SIG-069): the malware gate, the vulnerability block, the signature gate, and the refusal of
// a remote's delivery rules, which also answers the version list and the registration of a
// package they refuse (R-NUGET-035, remote-curation.md R-CUR-004). Their text says why a package
// is refused or held and what to do, which the status line cannot, so it also goes into
// headerWarning (Q-SIG-241). Every other error keeps the body alone: a 404 is how a restore asks
// its sources, and a warning on each would bury the one that matters.
func downloadCheck(code string) bool {
	switch code {
	case errs.CodeMalwareFound, errs.CodeMalwareNotChecked, errs.CodeMalwareCheckPending,
		errs.CodeVulnerabilityBlocked, errs.CodeVulnerabilityDataMissing,
		errs.CodeSignatureNotVerified, errs.CodeSignatureCheckPending, errs.CodeNotAllowedInRepository:
		return true
	}
	return false
}

// headerText keeps a header value to printable ASCII: a control character becomes a blank and
// any other byte outside ASCII a question mark, so that no client reads it in another encoding.
func headerText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f:
			return ' '
		case r > 0x7e:
			return '?'
		}
		return r
	}, s)
}

// WriteError renders an error in the native shape of NuGet (R-NUGET-002): the status of the
// error, Content-Type text/plain and one line, "<code>: <message>". The NuGet clients print
// status and reason phrase and no body; the line serves people with curl, and the logs. The
// text of a refusal or a pending answer of the download's checks also goes into
// X-NuGet-Warning, which the clients print (Q-SIG-241). The chain's refusals on this format's
// paths are rendered here too (Q-ARCH-214), which is why it must not call back into the
// chain's problem writer.
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	recordClientFacts(r)
	p, e := errs.ProblemFor(r, err, "")
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	switch {
	case p.Code == errs.CodeNuGetUnknownPath:
		text = unknownPathMessage(r)
	case e.Kind == errs.MethodNotAllowed && e.Extensions["repositoryClass"] == "remote" && r.Method != http.MethodGet && r.Method != http.MethodHead:
		text = "This is a remote repository: it caches an upstream feed and takes no pushes. Push to a local repository, or to a virtual repository that has one as its deployment target."
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		// The stage's own challenge (errs.Error.Challenge: Bearer for a browser-shaped request) is
		// not used: a NuGet endpoint offers Basic alone, whoever refused (R-NUGET-012).
		h.Set("WWW-Authenticate", challenge)
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
	case errs.RateLimited, errs.Unavailable:
		h.Set("Retry-After", retryAfterSeconds(e.RetryAfter))
	default:
		if e.RetryAfter > 0 {
			h.Set("Retry-After", retryAfterSeconds(e.RetryAfter))
		}
	}
	body := oneLine(p.Code + ": " + text)
	if downloadCheck(p.Code) {
		h.Set(headerWarning, headerText(text))
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body)) //nolint:gosec // G705: one line of text, written as text/plain with nosniff
	}
	if level, failed := errs.FailureLevel(r, p.Status, e); failed {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Log(r.Context(), level, "nuget request failed", attrs...)
	}
}

// unknownPathMessage is the text of the 404 of a path that is no resource of either feed: it
// names the absolute URLs of the v3 service index and of the v2 feed of the repository the
// client addressed, one of which a client uses as its source (R-NUGET-001). The URLs come from
// the refusal the dispatcher attached (Q-ARCH-263); a refusal that happened before the
// repository was known cannot link.
func unknownPathMessage(r *http.Request) string {
	const text = "No NuGet resource has this path. Use the v3 service index or the v2 feed of the repository as the package source"
	ref, ok := formats.RefusalFrom(r)
	if !ok {
		return text + ": <base>/api/nuget/<projectKey>/<repoKey>/" + FeedSegment + "/" + indexFile + " or <base>/api/nuget/<projectKey>/<repoKey>/" +
			V2FeedSegment + "."
	}
	return text + ": " + ref.Registry() + FeedSegment + "/" + indexFile + " or " + ref.Registry() + V2FeedSegment
}

// oneLine keeps a body to one line: a detail that carries a line break would end the
// "<code>: <message>" form.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

func retryAfterSeconds(d time.Duration) string {
	d = min(d, maxRetryAfter)
	s := int64((d + time.Second - 1) / time.Second)
	if s < 1 {
		s = 1
	}
	return strconv.FormatInt(s, 10)
}

// notImplemented is the answer of an operation this build does not serve yet: 501, so a
// client reads a failure of the server and not a missing package.
func notImplemented(what string) error {
	return errs.E(errs.NotImplemented, errs.CodeNuGetNotImplemented, "The NuGet operation "+what+" is not served by this build of Quader yet.")
}
