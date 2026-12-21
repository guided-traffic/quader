package all

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/quota"
)

// TestR_STOR_029_EveryFormatAnswersAQuotaRefusalInItsOwnShape: the host refuses an upload over a storage quota before the format's
// handler reads the body, and the format's WriteError renders the refusal: 507 with the sentence that names the limit on every
// format, 413 SIZE_INVALID with the same sentence on OCI (R-OCI-008), 403 on pub, whose client retries a 5xx upload seven times
// (formats/pub.md R-PUB-021), never a Retry-After (R-STOR-029, Q-STOR-7). A new format adds a
// row to this table; a format whose client cannot show the sentence comes back as a decision.
func TestR_STOR_029_EveryFormatAnswersAQuotaRefusalInItsOwnShape(t *testing.T) {
	want := map[formats.ID]int{
		"npm": 507, "nuget": 507, "ansible": 507, "deb": 507, "generic": 507, "clamav": 507, "terraform": 507, "huggingface": 507,
		"oci": http.StatusRequestEntityTooLarge, "ollama": http.StatusRequestEntityTooLarge,
		"pypi":  507, // Twine and uv print the answer's line (formats/pypi.md Q-PYPI-19)
		"helm":  507, // the push plugin prints the answer's {"error": …} (formats/helm.md Q-HELM-22)
		"go":    507, // one line of text, which the go command prints (formats/go.md Q-GO-8)
		"maven": 507, // one line of text; Maven prints the status line, curl the text (formats/maven.md Q-MVN-22)
		"apk":   507, // problem details; apk prints the status, curl the detail (formats/alpine.md Q-APK-14)
		"conda": 507, // problem details; conda, mamba and pixi print the status, curl the detail (formats/conda.md R-CONDA-002)
		"rpm":   507, // one line of text; dnf prints the status, curl the text (formats/rpm.md R-RPM-014)
		"cargo": 507, // Cargo's error list; cargo prints the status and the detail (formats/cargo.md R-CARGO-008)
		// {"error": …}; Composer prints the status line and the body's first 200 bytes (formats/composer.md R-COMPOSER-008)
		"composer": 507,
		// One line of text; gem push prints the body, Bundler its own words for the status (formats/rubygems.md R-GEMS-007)
		"rubygems": 507,
		// {"error": {"code", "message"}} and the sentence in the challenge: dart pub retries a 5xx seven times, a 403 not, and prints
		// the challenge's sentence (formats/pub.md R-PUB-021, Q-PUB-47)
		"pub": http.StatusForbidden,
		// One line of text; conan prints a 400's body and does not repeat the upload, a 507's status alone and repeats it (formats/conan.md
		// R-CONAN-010, Q-CONAN-64)
		"conan": http.StatusBadRequest,
		// One line of text; R prints the status, curl the text (formats/cran.md R-CRAN-007)
		"cran": 507,
		// {"error": …}; ovsx prints the error, the editors their own words for the status (formats/vsx.md R-VSX-011)
		"vsx": 507,
		"hex": 507, // the API's term {"status","message"}, which Mix prints; one line of text elsewhere (formats/hex.md R-HEX-008)
	}
	refusal := quota.Exceeded(quota.ScopeRepository, "web-frontend/npm-local", 10<<30, 10<<30, -1)
	seen := map[formats.ID]bool{}
	for _, f := range formats.List() {
		id := f.Descriptor().ID
		seen[id] = true
		status, ok := want[id]
		if !ok {
			t.Errorf("%s is not in this table: decide how its clients are told of a storage quota (R-STOR-029)", id)
			continue
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/upload", nil)
		f.WriteError(w, r, refusal)
		if w.Code != status {
			t.Errorf("%s answers %d, want %d", id, w.Code, status)
		}
		if !strings.Contains(w.Body.String(), "storage quota of the repository web-frontend/npm-local is reached") {
			t.Errorf("%s does not carry the sentence that names the limit: %s", id, w.Body.String())
		}
		if ra := w.Header().Get("Retry-After"); ra != "" {
			t.Errorf("%s sends Retry-After %q on a quota", id, ra)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is listed and is no format", id)
		}
	}
}
