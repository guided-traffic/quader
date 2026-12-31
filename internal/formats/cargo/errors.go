package cargo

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

// basicChallenge is the first challenge of every 401 (R-CARGO-008): curl and a pipeline answer it with Basic, which takes the token as
// the password.
const basicChallenge = `Basic realm="quader"`

// WriteError renders every error of the format's routes, the chain's refusals included (Q-ARCH-214), as Cargo's error list in the shape
// galaxy (R-CARGO-008, Q-CARGO-11): application/json {"errors":[{"status","code","title","detail"}]}, whose detail Cargo prints and
// whose other fields it ignores. The status is the error's, the code its registry code, the title the status's text. A 401 carries two
// challenges: Basic for curl, and `Cargo login_url="<repo>/me"`, which Cargo names in its error, where the repository is known. The
// codes of the format are
//
//	400  cargo_invalid_name, cargo_invalid_version, cargo_invalid_requirement, cargo_invalid_publish, cargo_invalid_crate,
//	     cargo_manifest_mismatch, cargo_unsupported_dependency (R-CARGO-004 to R-CARGO-007, R-CARGO-010)
//	409  cargo_name_taken (R-CARGO-004), cargo_version_exists (R-CARGO-011)
//
// beside the platform's, whose kind fixes the status in internal/errs.
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	status, detail := p.Status, p.Detail
	if detail == "" {
		detail = p.Title
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		h.Set("WWW-Authenticate", basicChallenge)
		if rf, ok := formats.RefusalFrom(r); ok && rf.Name.Key != "" {
			h.Add("WWW-Authenticate", `Cargo login_url="`+rf.Registry()+pathMe+`"`)
		}
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited || e.Kind == errs.Unavailable {
		h.Set("Retry-After", retryAfterSeconds(e.RetryAfter))
	}
	body := errorBody(status, p.Code, detail)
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
		observability.LoggerFrom(r.Context()).Log(r.Context(), level, "cargo request failed", attrs...)
	}
}

// cargoError is one entry of Cargo's error list.
type cargoError struct {
	Status string `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// errorBody is the body of an error: one entry of Cargo's error list.
func errorBody(status int, code, detail string) []byte {
	b, _ := json.Marshal(struct {
		Errors []cargoError `json:"errors"`
	}{[]cargoError{{Status: strconv.Itoa(status), Code: code, Title: http.StatusText(status) + ".", Detail: detail}}})
	return b
}

// retryAfterSeconds is the Retry-After of a wait, in whole seconds and at least one.
func retryAfterSeconds(d time.Duration) string {
	return strconv.FormatInt(max(int64((d+time.Second-1)/time.Second), 1), 10)
}

// versionExists is the 409 of a version published with another .crate (R-CARGO-011, Q-CARGO-10): for every caller, the holder of
// overwrite included.
func versionExists(name, v string) error {
	return errs.E(errs.Conflict, errs.CodeCargoVersionExists,
		"crate "+name+"@"+v+" is published; a published version is never replaced. Publish a new version.")
}

// nameTaken is the 409 of a publish whose name is a held crate's canonical name in another spelling (R-CARGO-004).
func nameTaken(name, held string) error {
	return errs.E(errs.Conflict, errs.CodeCargoNameTaken,
		"The registry holds the crate "+held+", whose name differs from "+name+" only by case or by - and _; publish it as "+held+".")
}
