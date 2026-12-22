//go:build integration

package repository

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
)

// TestR_GENERIC_026_TheUpstreamTestTriesAFileBelowTheURL: the upstream test of a format without package names asks the file its path
// names in place of the URL, a folder that the file server answers with 404, and judges that file in the stage Format; the npm format's test
// with a path answers 422 validation_failed at /path (R-REPO-024, R-GENERIC-026, Q-REPO-546). The stub serves one file of a few bytes.
func TestR_GENERIC_026_TheUpstreamTestTriesAFileBelowTheURL(t *testing.T) {
	e := newEnv(t)
	files := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/v1.2/tool.tar.gz" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "tool")
	}))
	t.Cleanup(files.Close)
	r := e.newRemoteReplica("upstream-path", writeKeyring(t, "2026-12", "2026-12"), files)
	ctx := context.Background()
	unsaved := func(format, path string) string {
		b := fmt.Sprintf(`{"format":%q,"remote":{"url":%q}`, format, files.URL+"/releases/")
		if path != "" {
			b += fmt.Sprintf(`,"path":%q`, path)
		}
		return b + "}"
	}

	asked := func(res outbound.TestResult) bool {
		return strings.HasSuffix(factOf(res, upstream.StageHTTP, "request"), "/releases/v1.2/tool.tar.gz") &&
			factOf(res, upstream.StageFormat, "file") == "v1.2/tool.tar.gz"
	}
	res := ran(t)(r.svc.UpstreamTestUnsaved(ctx, caller, []byte(unsaved("fileslike", ""))))
	if failure(res) != "format "+upstream.ReasonProbeNotFound {
		t.Fatalf("the folder's test = %+v; want the stage format to fail with probe_not_found for the folder's 404", res)
	}
	res = ran(t)(r.svc.UpstreamTestUnsaved(ctx, caller, []byte(unsaved("fileslike", "v1.2/tool.tar.gz"))))
	if !res.Passed || !asked(res) {
		t.Fatalf("the file's unsaved test = %+v; want passed, asking /releases/v1.2/tool.tar.gz", res)
	}
	if _, err := r.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(`{"key":"files-up","class":"remote","format":"fileslike","remote":{"url":%q}}`,
		files.URL+"/releases/"))); err != nil {
		t.Fatal(err)
	}
	if res = ran(t)(r.svc.UpstreamTest(ctx, qr("files-up"), "v1.2/tool.tar.gz")); !res.Passed || !asked(res) {
		t.Fatalf("the file's saved test = %+v", res)
	}
	_, err := r.svc.UpstreamTestUnsaved(ctx, caller, []byte(unsaved("npm", "v1.2/tool.tar.gz")))
	wantCode(t, err, 422, errs.CodeValidation)
	if got := fieldCodes(t, err)["/path"]; got != errs.ReasonNotForKind.String() {
		t.Fatalf("the npm remote's test with path: /path = %q (%v)", got, err)
	}
}
