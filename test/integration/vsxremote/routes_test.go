//go:build integration

package vsxremote

import (
	"net/http"
	"testing"
)

// Integration, area vsxremote: the routes of R-VSX-002 through the endpoint and the chain. A gallery query that is no JSON and a REST
// query or search whose parameters Open VSX refuses are 400 with their code; a file of a version under a name its object does not give
// 404 in Open VSX's shape; an ID, a version or a platform outside Open VSX's rule is 400 with its code; a path outside the table 404 and
// a method a path does not take 405 with Allow. None of them asks the upstream.
func TestR_VSX_002_And_R_VSX_011_TheRoutesAnswerThroughTheEndpoint(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		method, path string
		status       int
		code         string
	}{
		{http.MethodPost, "vscode/gallery/extensionquery", http.StatusBadRequest, "vsx_invalid_query"},
		{http.MethodGet, "api/v2/-/query?namespaceName=acme", http.StatusBadRequest, "malformed_request"},
		{http.MethodGet, "api/-/query?extensionId=acme.core&includeAllVersions=links", http.StatusBadRequest, "malformed_request"},
		{http.MethodGet, "api/-/search?query=core&sortBy=name", http.StatusBadRequest, "malformed_request"},
		{http.MethodGet, "api/v2/-/query?extensionId=acme.core&targetPlatform=plan9-x64", http.StatusBadRequest, "vsx_invalid_platform"},
		{http.MethodGet, "api/acme/core/1.0.0/file/package.json", http.StatusNotFound, "not_found"},
		{http.MethodGet, "api/acme/co!re/1.0.0/file/acme.co!re-1.0.0.vsix", http.StatusBadRequest, "vsx_invalid_name"},
		{http.MethodGet, "api/acme/core/v1/file/acme.core-v1.vsix", http.StatusBadRequest, "vsx_invalid_version"},
		{http.MethodGet, "api/acme/core/plan9-x64/1.0.0/file/acme.core-1.0.0@plan9-x64.vsix", http.StatusBadRequest, "vsx_invalid_platform"},
		{http.MethodGet, "api/acme/core/plan9-x64/versions", http.StatusBadRequest, "vsx_invalid_platform"},
		{http.MethodGet, "api/acme/core/versions?size=many", http.StatusBadRequest, "malformed_request"},
		{http.MethodGet, "no/such/path", http.StatusNotFound, "not_found"},
		{http.MethodDelete, "api/acme/core/1.0.0/file/acme.core-1.0.0.vsix", http.StatusMethodNotAllowed, "method_not_allowed"},
	} {
		a := e.st.Do(e.r, c.method, "/api/vsx/"+project+"/"+remote+"/"+c.path, e.alice, nil)
		e.refused(a, c.method+" "+c.path, c.status, c.code)
		if c.status == http.StatusMethodNotAllowed && a.Header.Get("Allow") == "" {
			t.Errorf("%s %s: no Allow", c.method, c.path)
		}
	}
	if n := e.stub.Counts().Total(); n != 0 {
		t.Errorf("the routes asked the upstream %d times", n)
	}
}
