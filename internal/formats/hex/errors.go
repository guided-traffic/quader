package hex

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// challenge is the WWW-Authenticate of every 401 on a Hex route (R-HEX-007, R-AUTH-002): the clients send the token without a scheme
// and show a 401 by its status; Basic names a scheme curl and a browser answer.
const challenge = `Basic realm="quader"`

// mediaText is the media type of a refusal outside <repo>/api/ (R-HEX-008).
const mediaText = "text/plain; charset=utf-8"

// fieldError is the field of a refused publish and its sentence (R-HEX-008): the cause of a 422 whose term body carries
// "errors": {"<field>": "<sentence>"}, which Mix prints under "Validation error(s)".
type fieldError struct{ field, sentence string }

func (e *fieldError) Error() string { return e.field + ": " + e.sentence }

// The fields a refused publish or retirement names.
const (
	fieldName     = "name"
	fieldVersion  = "version"
	fieldTarball  = "tarball"
	fieldMetadata = "metadata"
	fieldDocs     = "docs"
	fieldReason   = "reason"
	fieldMessage  = "message"
)

// WriteError renders every error of the format's routes, the chain's refusals included (Q-ARCH-214). Below <repo>/api/ the body is an
// Erlang term of a map {"status", "message"}, a 422 of a publish with "errors" beside them (R-HEX-008, Q-HEX-13), so that Mix prints
// Quader's sentence; everywhere else, and for a Bastion's read_only, one line "<code>: <sentence>" of text/plain (catalog.ShapeText,
// Q-HEX-36): the clients show a registry failure by its status. The format's codes are
//
//	422  hex_invalid_package (R-HEX-005), hex_version_exists (Q-HEX-12), hex_wrong_path (R-HEX-010, R-HEX-011)
//
// beside the platform's, whose kind fixes the status in internal/errs. A 401 offers Basic alone, whoever refused.
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		h.Set("WWW-Authenticate", challenge)
	case errs.MethodNotAllowed:
		h.Set("Allow", strings.Join(e.Allow, ", "))
		// A publish to a virtual repository without a deploy target (R-HEX-020, R-REPO-021).
		if rf, ok := formats.RefusalFrom(r); ok && e.Code == errs.CodeNoDeployTarget {
			text = rf.Name.Key + " has no deployment target: set Deployment target (virtual.deployTarget) on its tab Members, or publish to a local repository."
		}
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited || e.Kind == errs.Unavailable {
		h.Set("Retry-After", strconv.FormatInt(max(1, int64((e.RetryAfter+time.Second-1)/time.Second)), 10))
	}
	var body []byte
	if apiRequest(r) && e.Code != errs.CodeReadOnly {
		body = termBody(p.Status, text, err)
		h.Set("Content-Type", etf.ContentType)
	} else {
		body = []byte(oneLine(p.Code + ": " + text))
		h.Set("Content-Type", mediaText)
	}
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
		observability.LoggerFrom(r.Context()).Error("hex request failed", attrs...)
	}
}

// termBody is the term of an error below <repo>/api/ (R-HEX-008): {"status": <code>, "message": <sentence>}, with "errors" for a field
// a publish refused. The map holds binaries and an integer, which the encoder always writes.
func termBody(status int, text string, err error) []byte {
	m := etf.Map{{Key: "status", Value: int64(status)}, {Key: "message", Value: text}}
	var fe *fieldError
	if errors.As(err, &fe) {
		m = append(m, etf.Pair{Key: "errors", Value: etf.Map{{Key: fe.field, Value: fe.sentence}}})
	}
	b, encErr := etf.Encode(m)
	if encErr != nil {
		b, _ = etf.Encode(etf.Map{{Key: "status", Value: int64(status)}, {Key: "message", Value: "error"}})
	}
	return b
}

// apiRequest reports a request below <repo>/api/ of a Hex repository (R-HEX-008).
func apiRequest(r *http.Request) bool {
	rf, ok := formats.RefusalFrom(r)
	if !ok || r.URL == nil {
		return false
	}
	base := qname.ProtocolBase("/api/hex/{project}/{key}/", rf.Name)
	rest, ok := strings.CutPrefix(r.URL.Path, base)
	return ok && underAPI(rest)
}

// oneLine keeps a body to one line.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

// short cuts a client's text for a sentence.
func short(s string) string {
	const most = 200
	if len(s) > most {
		return strings.ToValidUTF8(s[:most], "") + "…"
	}
	return s
}

// notServed is the 404 of a path R-HEX-002 names that the repository answers nothing at: the one not found of a hidden item, the cause
// in the log (R-AUTHZ-016).
func notServed(what string) error {
	return errs.NotFoundBecause("the repository holds no " + what)
}

// missing is the 404 of a write that names what the repository does not hold, for a caller who may make it.
func missing(sentence string) error { return errs.E(errs.NotFound, errs.CodeNotFound, sentence) }

// noRelease is the 404 of a write on a release the repository does not serve: one never published, removed or in the trash.
func noRelease(name, version string) error {
	return missing("The repository holds no release " + name + " " + version + ".")
}

// refused is a 422 of a publish with the field it names (R-HEX-008, R-HEX-010); a client reads it from Hex's own shape (WriteError).
func refused(code, field, sentence string, cause error) error {
	fe := error(&fieldError{field: field, sentence: sentence})
	if cause != nil {
		fe = errors.Join(fe, cause)
	}
	return errs.E(errs.Unprocessable, code, sentence, errs.WithCause(fe), errs.WithFields(errs.InvalidValue("/"+field, errs.ReasonSyntax, sentence)))
}

// invalidPackage is the refusal of a tarball the reader refuses (R-HEX-005): a bound it crosses stays 413 with its mark, every other
// rule is 422 hex_invalid_package naming what is wrong. The end of the request and a failure of the spool pass through.
func invalidPackage(err error) error {
	field := fieldTarball
	if errors.Is(err, tarball.ErrMetadata) {
		field = fieldMetadata
	}
	return refusedArchive(err, field)
}

// refusedArchive is invalidPackage for the archive the field names: a release's documentation too (R-HEX-013).
func refusedArchive(err error, field string) error {
	e, ok := errs.As(err)
	switch {
	case !ok:
		return ioError(err)
	case e.Kind == errs.TooLarge:
		return err
	case e.Kind != errs.Unprocessable:
		return ioError(err)
	}
	return refused(errs.CodeHexInvalidPackage, field, e.Detail, err)
}

// checkRelease holds a read tarball to the release its path names (R-HEX-010): the metadata's name and version are the path's, a
// release's version, valid requirements; a new name is hex.pm's rule (Q-HEX-15, Q-HEX-52), which a name already published need not
// meet (Q-HEX-53).
func checkRelease(tb *tarball.Tarball, name, version string, newName bool) error {
	md := tb.Metadata
	if md.Name != name {
		return refused(errs.CodeHexWrongPath, fieldName, "The tarball is "+short(md.Name)+" "+short(md.Version)+"; publish it at "+
			"api/packages/"+short(md.Name)+"/releases or deploy it at "+TarballPath(short(md.Name), short(md.Version))+".", nil)
	}
	if md.Version != version {
		return refused(errs.CodeHexWrongPath, fieldVersion, "The tarball is "+short(md.Name)+" "+short(md.Version)+"; deploy it at "+
			TarballPath(short(md.Name), short(md.Version))+".", nil)
	}
	if newName {
		if err := hexver.CheckNewName(name); err != nil {
			return refused(errs.CodeHexInvalidPackage, fieldName, short(name)+" is no name of a new Hex package: "+err.Error()+".", err)
		}
	}
	if err := md.Check(name, version); err != nil {
		return invalidPackage(err)
	}
	return nil
}

// wrongPath is the 422 of a deploy to a path that is no tarball's (R-HEX-011): it names where a tarball belongs.
func wrongPath(path string) error {
	return refused(errs.CodeHexWrongPath, fieldTarball, short(path)+" is no path of a Hex tarball; deploy a tarball at "+
		"tarballs/<name>-<version>.tar of its own name and version.", nil)
}

// versionExists is the 422 of a version the repository holds with other bytes (Q-HEX-12).
func versionExists(name, version string) error {
	return refused(errs.CodeHexVersionExists, fieldVersion, name+" "+version+" is published; a published version is never replaced.",
		nil)
}

// versionTrashed is the 422 of a version the repository holds in the trash (R-HEX-010).
func versionTrashed(name, version string) error {
	return refused(errs.CodeHexVersionExists, fieldVersion, name+" "+version+" is in the trash; restore it, or delete it for good "+
		"before publishing it again.", nil)
}

// ioError is the answer of a request that ended before its body was read.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before its body was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}
