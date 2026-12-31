package ollama

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// The codes of the registry's error shape (R-OLL-003): those of the distribution specification that Ollama's registries answer.
// Ollama prints a refusal as "<status>: <body>" and reads no code but the status, so the message is what a person reads.
const (
	codeNameUnknown         = "NAME_UNKNOWN"
	codeManifestUnknown     = "MANIFEST_UNKNOWN"
	codeBlobUnknown         = "BLOB_UNKNOWN"
	codeBlobUploadUnknown   = "BLOB_UPLOAD_UNKNOWN"
	codeBlobUploadInvalid   = "BLOB_UPLOAD_INVALID"
	codeManifestInvalid     = "MANIFEST_INVALID"
	codeManifestBlobUnknown = "MANIFEST_BLOB_UNKNOWN"
	codeDigestInvalid       = "DIGEST_INVALID"
	codeSizeInvalid         = "SIZE_INVALID"
	codeUnauthorized        = "UNAUTHORIZED"
	codeDenied              = "DENIED"
	codeUnsupported         = "UNSUPPORTED"
	codeTooManyRequests     = "TOOMANYREQUESTS"
	codeUnavailable         = "UNAVAILABLE"
	codeUnknown             = "UNKNOWN"
)

// codeOf maps the codes a handler names (internal/errs, CodeOllama…) onto the registry's codes; ok is false for a code that is none.
// The platform's upload sessions (internal/uploads) name their refusals with the CodeUpload… codes, which every format with sessions maps.
func codeOf(code string) (string, bool) {
	switch code {
	case errs.CodeUploadUnknown:
		return codeBlobUploadUnknown, true
	case errs.CodeUploadInvalid:
		return codeBlobUploadInvalid, true
	case errs.CodeUploadDigestInvalid:
		return codeDigestInvalid, true
	case errs.CodeUploadTooLarge:
		return codeSizeInvalid, true
	case errs.CodeOllamaNameUnknown, errs.CodeInvalidPath:
		// A path with an empty or dotted segment names no model either.
		return codeNameUnknown, true
	case errs.CodeOllamaManifestUnknown:
		return codeManifestUnknown, true
	case errs.CodeOllamaBlobUnknown:
		return codeBlobUnknown, true
	case errs.CodeOllamaManifestInvalid:
		return codeManifestInvalid, true
	case errs.CodeOllamaManifestBlobUnknown:
		return codeManifestBlobUnknown, true
	case errs.CodeOllamaDigestInvalid:
		return codeDigestInvalid, true
	case errs.CodeOllamaSizeInvalid:
		return codeSizeInvalid, true
	case errs.CodeOllamaReferenced:
		return codeDenied, true
	}
	return "", false
}

// registryError maps a core error onto the status and the code of R-OLL-003. A code a handler named wins; otherwise the kind of the
// error decides. A quota refusal is 413, as a registry answers it, whatever number its kind has.
func registryError(e *errs.Error) (status int, code string) {
	status = e.Status()
	if c, ok := codeOf(e.Code); ok {
		return status, c
	}
	switch e.Kind {
	case errs.Unauthenticated:
		return status, codeUnauthorized
	case errs.Forbidden, errs.Conflict:
		return status, codeDenied
	case errs.NotFound:
		return status, codeNameUnknown
	case errs.TooLarge:
		return status, codeSizeInvalid
	case errs.InsufficientStorage:
		return http.StatusRequestEntityTooLarge, codeSizeInvalid
	case errs.RangeNotSatisfiable:
		return status, codeBlobUploadInvalid
	case errs.RateLimited:
		return status, codeTooManyRequests
	case errs.Unavailable:
		if e.Code == errs.CodeUpstreamRateLimited {
			return status, codeTooManyRequests
		}
		return status, codeUnavailable
	case errs.UpstreamFailed, errs.UpstreamTimeout:
		return status, codeUnavailable
	case errs.Internal:
		return status, codeUnknown
	}
	return status, codeUnsupported
}

// WriteError renders an error in the registry's shape (R-OLL-003): the status of the error and
// {"errors":[{"code":…,"message":…,"detail":null}]}. The chain's refusals on this format's paths are rendered here too (Q-ARCH-214).
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	status, code := registryError(e)
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	if c, ok := unknownOn(r, e); ok {
		code, text = c, errs.DetailNotFound
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		if e.Challenge != "" {
			h.Set("WWW-Authenticate", e.Challenge)
		}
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
	body, _ := json.Marshal(struct {
		Errors []registryErrorBody `json:"errors"`
	}{[]registryErrorBody{{Code: code, Message: oneLine(text)}}})
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	if level, failed := errs.FailureLevel(r, status, e); failed {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Log(r.Context(), level, "ollama request failed", attrs...)
	}
}

// unknownOn is the code of a 404 of a manifest or a blob a route reads (MANIFEST_UNKNOWN, BLOB_UNKNOWN), with the one not found of a
// missing or hidden resource as its message: a model the caller may not read answers the bytes of a model that is not stored
// (R-AUTHZ-016), and the sentence a handler gave goes to the log (formats.ServeRoute). ok is false for another error, for a name
// outside the grammar (whose NAME_UNKNOWN says how a name is written, which hides nothing), for an upload session's 404 and for one the
// dispatcher renders before a route's handler.
func unknownOn(r *http.Request, e *errs.Error) (string, bool) {
	if e.Kind != errs.NotFound {
		return "", false
	}
	switch e.Code {
	case errs.CodeNotFound, errs.CodeOllamaManifestUnknown, errs.CodeOllamaBlobUnknown:
	default:
		return "", false
	}
	rt, ok := formats.RouteOf(r)
	if !ok {
		return "", false
	}
	switch rt.Name {
	case routeManifestGetTag, routeManifestGetDgs:
		return codeManifestUnknown, true
	case routeBlobGet:
		return codeBlobUnknown, true
	}
	return "", false
}

// registryErrorBody is one entry of the error list. detail is always null: the message carries what a person needs.
type registryErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  any    `json:"detail"`
}

// oneLine keeps a message to one line: Ollama prints the body after the status.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

func retryAfterSeconds(d time.Duration) string {
	s := int64((d + time.Second - 1) / time.Second)
	if s < 1 {
		s = 1
	}
	return strconv.FormatInt(s, 10)
}

// The refusals the handlers name.

func errNameUnknown() error {
	return errs.E(errs.NotFound, errs.CodeOllamaNameUnknown, "No model of this name is stored here; a name is <namespace>/<model> as Ollama writes it.")
}

func errManifestUnknown() error {
	return errs.E(errs.NotFound, errs.CodeOllamaManifestUnknown, "No manifest of this model is stored under the tag or the digest.")
}

func errBlobUnknown() error {
	return errs.E(errs.NotFound, errs.CodeOllamaBlobUnknown, "No blob with this digest is stored under this model.")
}

func errDigestInvalid(detail string) error {
	return errs.E(errs.Invalid, errs.CodeOllamaDigestInvalid, detail)
}

func errManifestInvalid(detail string) error {
	return errs.E(errs.Invalid, errs.CodeOllamaManifestInvalid, detail)
}

const digestRule = "A digest is sha256: followed by 64 lower-case hexadecimal digits."
