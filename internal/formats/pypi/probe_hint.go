package pypi

import (
	"bytes"
	"encoding/json"
	"mime"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// HintSimpleIndexExpected is the code of the upstream test's hint for an address that answers, but not with a simple index (ADR-329).
const HintSimpleIndexExpected = "pypi_simple_index_expected"

var _ formats.ProbeHinter = remoteAdapter{}

// ProbeHint reads the answer to the upstream test's probe, the upstream URL itself: the project list of a simple index (R-PYPI-014,
// ADR-329). The common mistake is the index's website (https://pypi.org/ answers its front page with 200), while pip, uv and Poetry read
// the index below /simple/. An answer of 2xx, 400 or 404 that is HTML of a site or JSON without `projects` gives the hint, with the
// address and simple/ appended where it does not end so; a refusal of the credential, a limit and a server's failure say nothing of
// the address.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	judged := (a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices) || a.Status == http.StatusBadRequest || a.Status == http.StatusNotFound
	if !judged || simpleIndex(a) {
		return formats.ProbeHint{}, false
	}
	msg := a.Address + " answered, but not with a simple index; index URLs usually end in /simple/"
	if !strings.HasSuffix(a.Address, "/simple/") {
		msg += " (try " + strings.TrimSuffix(a.Address, "/") + "/simple/)"
	}
	return formats.ProbeHint{Code: HintSimpleIndexExpected, Message: msg + "."}, true
}

// simpleIndex reports whether an answer is a simple index's project list: JSON with `projects` (PEP 691), or HTML that declares its
// repository version (PEP 629) or holds links and no script and no form, which a site's page does.
func simpleIndex(a formats.ProbeAnswer) bool {
	t, _, _ := mime.ParseMediaType(a.ContentType)
	if t == "application/json" || strings.HasSuffix(t, "+json") {
		var d struct {
			Projects json.RawMessage `json:"projects"`
		}
		return json.Unmarshal(a.Body, &d) == nil && d.Projects != nil
	}
	if !a.WebPage() {
		return false
	}
	low := bytes.ToLower(a.Body)
	if bytes.Contains(low, []byte("pypi:repository-version")) {
		return true
	}
	return bytes.Contains(low, []byte("<a ")) && !bytes.Contains(low, []byte("<script")) && !bytes.Contains(low, []byte("<form"))
}
