package pub

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// mediaAPI is the media type of every answer of the API, the errors included: version 2 of the repository specification (R-PUB-005,
// Q-PUB-3).
const mediaAPI = errs.PubContentType

// mediaXML is the media type of a refusal of the upload, the shape pub's second form (R-PUB-005).
const mediaXML = errs.PubUploadContentType

// tokensPage is the screen of a person's tokens, below the web interface's locale (R-PUB-005).
const tokensPage = "user-settings/tokens"

// WriteError renders every error of the format's routes, the chain's refusals included (Q-ARCH-214), in the form dart pub prints
// (R-PUB-005, Q-PUB-10): {"error": {"code", "message"}} as application/vnd.pub.v2+json, and on the upload's POST the XML
// <Error><Code/><Message/></Error>, the only body the client prints there. A 401 and a 403 carry WWW-Authenticate: Bearer realm="pub",
// message="<sentence>" with the same sentence (errs.PubChallenge), the only text the client prints of either: a 401 names the command
// that stores a token and the page that makes one; a 403 of the permission a route needs names the permission and the repository. The
// codes of the format are
//
//	400  pub_invalid_name, pub_invalid_version, pub_invalid_constraint (R-PUB-003), pub_invalid_upload (R-PUB-009)
//	409  pub_name_taken (R-PUB-003), pub_version_exists (R-PUB-010)
//	422  pub_invalid_archive (R-PUB-004)
//
// beside the platform's, whose kind fixes the status in internal/errs, but for a full quota: the platform's 507 quota_exceeded is a 403
// with its sentence in the challenge (R-PUB-021, Q-PUB-47), since dart pub retries every 5xx, an upload's included, up to seven times, and
// a 403 not.
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	if e.Kind == errs.InsufficientStorage {
		p.Status = http.StatusForbidden
	}
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("X-Content-Type-Options", "nosniff")
	switch {
	case p.Status == http.StatusUnauthorized:
		text = signIn(r, text)
	case p.Status == http.StatusForbidden && e.Code == errs.CodeForbidden:
		text = lacking(r, text)
	case e.Code == errs.CodeNoDeployTarget:
		text = noTarget(r, text)
	}
	text = oneLine(text)
	if p.Status == http.StatusUnauthorized || p.Status == http.StatusForbidden {
		// The stage's own challenge is replaced: dart pub prints a reason of a 401 and a 403 only from this one (R-PUB-005).
		h.Set("WWW-Authenticate", errs.PubChallenge(text))
	}
	if e.Kind == errs.MethodNotAllowed && len(e.Allow) > 0 {
		h.Set("Allow", strings.Join(e.Allow, ", "))
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited || e.Kind == errs.Unavailable {
		h.Set("Retry-After", strconv.FormatInt(max(int64((e.RetryAfter+time.Second-1)/time.Second), 1), 10))
	}
	body, media := jsonError(p.Code, text), mediaAPI
	if isUpload(r) {
		body, media = xmlError(p.Code, text), mediaXML
	}
	h.Set("Content-Type", media)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	// A refusal of an operation the format does not serve is the client's, however it is numbered.
	if p.Status >= 500 && e.Kind != errs.NotImplemented {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Error("pub request failed", attrs...)
	}
}

// isUpload reports the upload's POST, whose refusals the client prints only as XML (R-PUB-005): the route the dispatcher matched, or the
// path where the chain refused before the match.
func isUpload(r *http.Request) bool {
	if rt, ok := formats.RouteOf(r); ok {
		return rt.Name == routeUpload
	}
	return r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/"+pathUpload)
}

// isPublish reports one of the three requests of a publish, which need deploy (R-PUB-006): the route whose handler refused, or the path
// of a request the dispatcher's check of the route's action refused before the handler ran.
func isPublish(r *http.Request) bool {
	if rt, ok := formats.RouteOf(r); ok {
		return rt.Action == formats.ActionDeploy
	}
	p := r.URL.Path
	if r.Method == http.MethodPost {
		return strings.HasSuffix(p, "/"+pathUpload)
	}
	if strings.HasSuffix(p, "/"+pathNew) {
		return true
	}
	// …/api/packages/versions/finalize/<name>/<version>: the path's last six segments.
	parts := strings.Split(p, "/")
	return len(parts) >= 6 && strings.Join(parts[len(parts)-6:len(parts)-2], "/") == pathFinalize
}

// signIn is the sentence of a 401 (R-PUB-005): the reason, then the page where a token is made and the command that stores it for the
// repository, where the repository is known.
func signIn(r *http.Request, text string) string {
	rf, ok := formats.RefusalFrom(r)
	if !ok || rf.Name.Key == "" || rf.BaseURL == "" {
		return text
	}
	return strings.TrimSuffix(text, ".") + ". Create a token at " + qname.Page(rf.BaseURL, tokensPage) +
		" and store it with: dart pub token add " + rf.Registry()
}

// lacking is the sentence of a 403 the permission check gave (R-PUB-005): the permission the route needs and the repository. The
// refusals of an owned or reserved name, a read-only endpoint, the malware gate and the vulnerability block keep their own sentence.
func lacking(r *http.Request, text string) string {
	rf, ok := formats.RefusalFrom(r)
	if !ok || rf.Name.Key == "" {
		return text
	}
	if isPublish(r) {
		return "This token may not publish to " + rf.Name.String() + ": it lacks the permission deploy. Ask a manager of the " +
			"repository for the role Developer."
	}
	return "This token may not read " + rf.Name.String() + ": it lacks the permission read. Ask a manager of the repository for it."
}

// noTarget is the sentence of a publish to a virtual repository without a deployment target (R-PUB-019, Q-PUB-51).
func noTarget(r *http.Request, text string) string {
	rf, ok := formats.RefusalFrom(r)
	if !ok || rf.Name.Key == "" {
		return text
	}
	return rf.Name.String() + " has no deployment target; publish to a local repository."
}

// oneLine keeps a sentence to one line.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

// jsonError is the body of an error of the API: {"error": {"code": "<code>", "message": "<sentence>"}}.
func jsonError(code, text string) []byte {
	type pubError struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	b, _ := json.Marshal(struct { // a struct of strings always marshals
		Error pubError `json:"error"`
	}{pubError{Code: code, Message: text}})
	return b
}

// xmlError is the body of a refusal of the upload: the error document of a storage service, which dart pub reads for <Code> and
// <Message>.
func xmlError(code, text string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>` + elementText(code) + `</Code><Message>` + elementText(text) +
		`</Message></Error>`)
}

// elementText is s as the text of an XML element: what is markup there is escaped, a quote is none, and U+FFFD stands for what XML 1.0
// admits nowhere.
func elementText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || r >= ' ' && r != 0xFFFE && r != 0xFFFF {
			return r // a surrogate is no rune of a string: it reads as U+FFFD
		}
		return utf8.RuneError
	}, s))
}

// acceptsVersion2 reports whether a request's Accept admits version 2 of the API (R-PUB-005, Q-PUB-3): no Accept, a range that admits
// any type, application/json and application/vnd.pub.v2+json do; an Accept that names only other versions of the API does not. A list
// that names neither (text/html alone) is not refused: the client always names a version, a browser gets the JSON.
func acceptsVersion2(accept string) (ok bool, asked string) {
	if strings.TrimSpace(accept) == "" {
		return true, ""
	}
	other := ""
	for _, r := range strings.Split(accept, ",") {
		mt, params, err := mime.ParseMediaType(strings.TrimSpace(r))
		if err != nil || params["q"] == "0" || params["q"] == "0.0" {
			continue
		}
		switch {
		case mt == "*/*" || mt == "application/*" || mt == "application/json" || mt == mediaAPI:
			return true, ""
		case strings.HasPrefix(mt, "application/vnd.pub.v") && strings.HasSuffix(mt, "+json"):
			other = mt
		}
	}
	return other == "", other
}

// codeNotAcceptable is the code of the 406 in pub's error body: no problem of the management API, so not in the registry.
const codeNotAcceptable = "not_acceptable"

// notAcceptable writes the 406 of a request for another version of the API (R-PUB-005, Q-PUB-3), in the body the client prints.
func notAcceptable(w http.ResponseWriter, rq *formats.Request, asked string) {
	body := jsonError(codeNotAcceptable, "This repository speaks version 2 of pub's repository API ("+mediaAPI+"); the request asked for "+
		asked+". Use a Dart SDK of 2.15 or later.")
	h := w.Header()
	h.Set("Content-Type", mediaAPI)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Vary", "Accept")
	w.WriteHeader(http.StatusNotAcceptable)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// negotiated answers 406 for a request of another version of the API and reports whether it did.
func negotiated(w http.ResponseWriter, rq *formats.Request) bool {
	ok, asked := acceptsVersion2(rq.Header.Get("Accept"))
	if !ok {
		notAcceptable(w, rq, asked)
	}
	return !ok
}

// versionExists is the 409 of a version published with other bytes, in the trash, or deleted within 90 days with other bytes (R-PUB-010,
// Q-PUB-9): for every caller, the holder of overwrite included.
func versionExists(name, version string, repo qname.Repo) error {
	return errs.E(errs.Conflict, errs.CodePubVersionExists,
		name+" "+version+" is already published in "+repo.String()+" with other content; publish a new version.")
}

// versionTrashed is the 409 of a version whose row is in the trash (R-PUB-010).
func versionTrashed(name, version string, repo qname.Repo) error {
	return errs.E(errs.Conflict, errs.CodePubVersionExists,
		name+" "+version+" of "+repo.String()+" is in the trash; restore it, or publish a new version.")
}

// versionEqual is the 409 of other bytes of a version written otherwise than the repository holds it (0.0.01 over 0.0.1): pub resolves
// them as one (R-PUB-003).
func versionEqual(name, version, held string, repo qname.Repo) error {
	return errs.E(errs.Conflict, errs.CodePubVersionExists,
		name+" "+version+" equals the version "+held+" published in "+repo.String()+" in pub's order; publish a new version.")
}

// nameTaken is the 409 of a publish whose name differs from a held package's only by case (R-PUB-003, Q-PUB-5).
func nameTaken(name, held string, repo qname.Repo) error {
	return errs.E(errs.Conflict, errs.CodePubNameTaken,
		repo.String()+" holds the package "+held+", whose name differs from "+name+" only by case; publish it as "+held+".")
}

// invalidUpload is the 400 of an upload whose form Quader does not read (R-PUB-009).
func invalidUpload(detail string) error {
	return errs.E(errs.Invalid, errs.CodePubInvalidUpload, detail)
}

// ioError is the answer of a request that ended before its body was read.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}
