package vsx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_VSX_002_EveryPathOfTheTableIsOneRoute: each path of R-VSX-002's table resolves to its route with its params, a .vsix of the
// version's files to the download and every other file to the document; a path outside the table is 404 and a method a path does not
// take 405. Unit, no data.
func TestR_VSX_002_EveryPathOfTheTableIsOneRoute(t *testing.T) {
	f := New()
	for _, c := range []struct {
		method, path, route string
		params              formats.Params
	}{
		{http.MethodPost, "vscode/gallery/extensionquery", routeQuery, nil},
		{http.MethodGet, "vscode/gallery/Redhat/vscode-yaml/latest", routeGalleryLatest, formats.Params{paramID: "Redhat.vscode-yaml"}},
		{http.MethodGet, "vscode/gallery/vscode/Redhat/vscode-yaml/latest", routeGalleryVSCode, formats.Params{paramID: "Redhat.vscode-yaml"}},
		{http.MethodGet, "vscode/gallery/vscode/vscode-yaml/latest", routeGalleryLatest, formats.Params{paramID: "vscode.vscode-yaml"}},
		{http.MethodGet, "vscode/asset/redhat/vscode-yaml/1.15.0/" + assetVSIX, routeAsset, formats.Params{paramAsset: assetVSIX}},
		{http.MethodGet, "vscode/asset/redhat/vscode-yaml/1.15.0/" + assetVSIX + "/x", routeAssetDocument, formats.Params{paramPath: "x"}},
		{http.MethodGet, "vscode/asset/redhat/vscode-yaml/1.15.0/Microsoft.VisualStudio.Code.Manifest", routeAssetDocument, nil},
		{http.MethodGet, "vscode/asset/redhat/vscode-yaml/1.15.0/" + assetWebResources + "/extension/a.js", routeAssetResource, formats.Params{paramPath: "extension/a.js"}},
		{http.MethodGet, "vscode/asset/redhat/vscode-yaml/1.15.0/" + assetWebResources, routeAssetDocument, nil},
		{http.MethodGet, "vscode/unpkg/redhat/vscode-yaml/latest/extension/package.json", routeUnpkg, formats.Params{paramPath: "extension/package.json"}},
		{http.MethodGet, "api/redhat/vscode-yaml", routeExtension, formats.Params{paramNS: "redhat", paramExt: "vscode-yaml"}},
		{http.MethodGet, "api/redhat/vscode-yaml/pre-release", routeExtensionVersion, formats.Params{paramVersion: "pre-release"}},
		{http.MethodGet, "api/redhat/vscode-yaml/alpine-arm64", routeExtensionTarget, formats.Params{paramPlatform: "alpine-arm64"}},
		{http.MethodGet, "api/redhat/vscode-yaml/web/1.15.0", routeTargetVersion, formats.Params{paramPlatform: "web", paramVersion: "1.15.0"}},
		{http.MethodGet, "api/redhat/vscode-yaml/versions", "vsx.extension.versions", formats.Params{paramID: "redhat.vscode-yaml", paramPlatform: ""}},
		{http.MethodGet, "api/redhat/vscode-yaml/web/versions", "vsx.extension.platform.versions", formats.Params{paramPlatform: "web", paramVersion: ""}},
		{http.MethodGet, "api/redhat/vscode-yaml/1.15.0/file/Redhat.vscode-yaml-1.15.0.VSIX", routeFile, nil},
		{http.MethodGet, "api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.0.sha256", routeFileDocument, nil},
		{http.MethodGet, "api/redhat/vscode-yaml/1.15.0/file/resources/icon.png", routeFileDocument, formats.Params{paramName: "resources/icon.png"}},
		{http.MethodGet, "api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.0.readme", routeFileDocument, nil},
		{http.MethodGet, "api/redhat/vscode-yaml/linux-x64/1.15.0/file/redhat.vscode-yaml-1.15.0@linux-x64.vsix", routeTargetFile, nil},
		{http.MethodGet, "api/redhat/vscode-yaml/linux-x64/1.15.0/file/redhat.vscode-yaml-1.15.0@linux-x64.sigzip", routeTargetDocument, nil},
		{http.MethodGet, "api/-/public-key/" + kitKey.ID, routePublicKey, formats.Params{paramKey: kitKey.ID}},
		{http.MethodGet, "api/version", routeVersion, nil},
	} {
		rt, p, err := f.Match(c.method, c.path)
		if err != nil {
			t.Errorf("%s %s: %v", c.method, c.path, err)
			continue
		}
		if rt.Name != c.route {
			t.Errorf("%s %s is %s, want %s", c.method, c.path, rt.Name, c.route)
		}
		for k, v := range c.params {
			if p.Get(k) != v {
				t.Errorf("%s %s: param %s = %q, want %q", c.method, c.path, k, p.Get(k), v)
			}
		}
	}
	for _, p := range []string{
		"api/redhat", "api/re%2Fdhat/vscode-yaml", "api/redhat/vscode-yaml/1.15.0/files/x.vsix", "vscode/gallery/redhat/vscode-yaml/1.15.0",
		"api/-/public-key/a.b", "api/-/other/x",
	} {
		if _, _, err := f.Match(http.MethodGet, p); errs.KindOf(err) != errs.NotFound {
			t.Errorf("GET %s: %v, want 404", p, err)
		}
	}
	// A path of an extension's shape whose part Open VSX refuses is its route's, which answers 400 with the part's code (R-VSX-003).
	for p, want := range map[string]string{
		"api/re$dhat!/vscode-yaml":                                errs.CodeVSXInvalidName,
		"api/redhat/vscode-yaml/1.x":                              errs.CodeVSXInvalidVersion,
		"api/redhat/vscode-yaml/linux-x65/1.15.0":                 errs.CodeVSXInvalidPlatform,
		"api/redhat/vscode-yaml/linux-x65/versions":               errs.CodeVSXInvalidPlatform,
		"api/redhat/vscode-yaml/1.x/file/redhat.vscode-yaml.vsix": errs.CodeVSXInvalidVersion,
		"vscode/asset/redhat/vscode-yaml/1.x/" + assetVSIX:        errs.CodeVSXInvalidVersion,
	} {
		_, params, err := f.Match(http.MethodGet, p)
		if err != nil {
			t.Errorf("GET %s: %v, want its route", p, err)
			continue
		}
		if got := codeOf(refusal(params)); got != want {
			t.Errorf("GET %s: %q, want %s", p, got, want)
		}
	}
	if _, _, err := f.Match(http.MethodGet, "vscode/gallery/extensionquery"); errs.KindOf(err) != errs.MethodNotAllowed {
		t.Errorf("GET of the query: %v, want 405", err)
	}
}

// TestR_VSX_012_AClientsPathIsStoredInTheFoldedLayout: a .vsix asked in any spelling of its ID and its gallery asset are stored at one
// folded path; the .sha256 and the .sigzip at theirs; a file whose name is not the version's, an alias, a web resource and a file read
// from the .vsix at none. Unit, no data.
func TestR_VSX_012_AClientsPathIsStoredInTheFoldedLayout(t *testing.T) {
	f := New()
	const vsix = "api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.0.vsix"
	for _, c := range []struct{ path, want string }{
		{"api/RedHat/VSCode-YAML/1.15.0/file/RedHat.VSCode-YAML-1.15.0.vsix", vsix},
		{"vscode/asset/RedHat/vscode-yaml/1.15.0/" + assetVSIX, vsix},
		{"vscode/unpkg/redhat/vscode-yaml/1.15.0/extension/package.json", ""},
		{"vscode/asset/redhat/vscode-yaml/1.15.0/" + assetWebResources + "/extension/package.json", ""},
		{"api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.0.sha256", "api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.0.sha256"},
		{"api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.1.vsix", ""},
		{"api/redhat/vscode-yaml/latest/file/redhat.vscode-yaml-latest.vsix", ""},
		{"api/redhat/vscode-yaml/1.15.0/file/RedHat.vscode-yaml-1.15.0.readme", "api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.0.readme"},
		{"api/redhat/vscode-yaml/1.15.0/file/package.json", ""},
		{"vscode/asset/redhat/vscode-yaml/1.15.0/Microsoft.VisualStudio.Services.Icons.Default", ""},
	} {
		got, ok := f.StoredPath(c.path)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("StoredPath(%s) = %q %v, want %q", c.path, got, ok, c.want)
		}
	}
	for _, c := range []struct {
		path string
		want formats.PathKind
	}{
		{vsix, formats.Content},
		{"api/redhat/vscode-yaml", formats.PathMetadata},
		{"api/-/search", formats.PathVolatile},
		{"api/RedHat/vscode-yaml/1.15.0/file/RedHat.vscode-yaml-1.15.0.vsix", formats.PathMetadata},
	} {
		if got := f.Classify(formats.Path{Path: c.path}).Kind; got != c.want {
			t.Errorf("Classify(%s) = %s, want %s", c.path, got, c.want)
		}
	}
}

// TestR_VSX_011_ErrorsAreOpenVSXsResultJSON: a refusal is {"error", "code"} of application/json, a 401 challenges Bearer unless its stage
// names another challenge, a 503 carries Retry-After. Unit, no data.
func TestR_VSX_011_ErrorsAreOpenVSXsResultJSON(t *testing.T) {
	for _, c := range []struct {
		err       error
		status    int
		challenge string
	}{
		{notFound("extension kit.core"), http.StatusNotFound, ""},
		{errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "Sign in."), http.StatusUnauthorized, challenge},
		{signatureInvalid("bad"), http.StatusBadGateway, ""},
		{errs.E(errs.Unavailable, errs.CodeUnavailable, "later", errs.WithRetryAfter(1500*time.Millisecond)), http.StatusServiceUnavailable, ""},
	} {
		w := httptest.NewRecorder()
		New().WriteError(w, httptest.NewRequest(http.MethodGet, "/api/vsx/p/r/api/kit/core", nil), c.err)
		var body errorBody
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error == "" || body.Code == "" {
			t.Errorf("%v: body %q", c.err, w.Body.String())
		}
		if w.Code != c.status || w.Header().Get("Content-Type") != mediaJSON || w.Header().Get("WWW-Authenticate") != c.challenge {
			t.Errorf("%v: %d %v", c.err, w.Code, w.Header())
		}
		if c.status == http.StatusServiceUnavailable && w.Header().Get("Retry-After") != "2" {
			t.Errorf("Retry-After %q, want 2", w.Header().Get("Retry-After"))
		}
	}
}

// TestR_VSX_022_TheMinimumReleaseAgeIsAValueInTheField: the schema's default is the format's default of 7 days, for the class remote.
// Unit, no data.
func TestR_VSX_022_TheMinimumReleaseAgeIsAValueInTheField(t *testing.T) {
	var s struct {
		Properties struct {
			MinimumReleaseAge struct {
				Default int      `json:"default"`
				Classes []string `json:"x-quader-classes"`
			} `json:"minimumReleaseAge"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(settingsSchema, &s); err != nil {
		t.Fatal(err)
	}
	if m := s.Properties.MinimumReleaseAge; m.Default != DefaultMinimumReleaseAge || len(m.Classes) != 1 || m.Classes[0] != "remote" {
		t.Errorf("minimumReleaseAge %+v", m)
	}
}
