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
)

// TestR_GENERIC_026_TheUpstreamTestTriesAFileBelowTheURL: the upstream test of a format without package names asks the file its path
// names in place of the URL, a folder that the file server answers with 404, and says the verdict of that file; the npm format's test
// with a path answers 422 not_applicable (R-REPO-024, R-GENERIC-026, Q-REPO-546). The stub serves one file of a few bytes.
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

	res, err := r.svc.UpstreamTestUnsaved(ctx, caller, []byte(unsaved("fileslike", "")))
	if err != nil || res.Verdict != "upstream_error" {
		t.Fatalf("the folder's test = %+v, %v; want upstream_error for the folder's 404", res, err)
	}
	res, err = r.svc.UpstreamTestUnsaved(ctx, caller, []byte(unsaved("fileslike", "v1.2/tool.tar.gz")))
	if err != nil || res.Verdict != "answered" || res.ProbeURL == nil || !strings.HasSuffix(*res.ProbeURL, "/releases/v1.2/tool.tar.gz") {
		t.Fatalf("the file's unsaved test = %+v, %v; want answered with probeUrl ending in /releases/v1.2/tool.tar.gz", res, err)
	}
	if _, err := r.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(`{"key":"files-up","class":"remote","format":"fileslike","remote":{"url":%q}}`,
		files.URL+"/releases/"))); err != nil {
		t.Fatal(err)
	}
	res, err = r.svc.UpstreamTest(ctx, qr("files-up"), "v1.2/tool.tar.gz")
	if err != nil || res.Verdict != "answered" || res.ProbeURL == nil || !strings.HasSuffix(*res.ProbeURL, "/releases/v1.2/tool.tar.gz") {
		t.Fatalf("the file's saved test = %+v, %v", res, err)
	}
	_, err = r.svc.UpstreamTestUnsaved(ctx, caller, []byte(unsaved("npm", "v1.2/tool.tar.gz")))
	wantCode(t, err, 422, errs.CodeValidation)
	if got := fieldCodes(t, err)["/path"]; got != errs.CodeNotApplicable {
		t.Fatalf("the npm remote's test with path: /path = %q (%v)", got, err)
	}
}
