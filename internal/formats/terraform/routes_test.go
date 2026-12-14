package terraform

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_TF_005_TheRouteTable: each request of the protocol reaches its route with its parameters, and what is outside the grammars
// reaches none (R-TF-002, R-TF-004, R-TF-005).
func TestR_TF_005_TheRouteTable(t *testing.T) {
	f := Format{}
	for _, c := range []struct {
		method, path, route string
		params              map[string]string
	}{
		{http.MethodGet, ".well-known/terraform.json", RouteDiscovery, nil},
		{http.MethodGet, "v1/modules/Acme/network/aws/versions", RouteModuleVersions, map[string]string{paramNamespace: "Acme", paramName: "network", paramSystem: "aws"}},
		{http.MethodGet, "v1/modules/acme/network/aws/1.2.0-rc.1/download", RouteModuleDownload, map[string]string{paramVersion: "1.2.0-rc.1"}},
		{http.MethodGet, "v1/modules/acme/network/aws/1.2.0/archive.tar.gz", RouteModuleArchive, map[string]string{paramArchive: ArchiveTarGz}},
		{http.MethodHead, "v1/modules/acme/network/aws/1.2.0/archive.zip", RouteModuleArchive, map[string]string{paramArchive: ArchiveZip}},
		{http.MethodPut, "upload/modules/acme/net.work/AWS/v1.2", RouteModuleUpload, map[string]string{paramName: "net.work", paramSystem: "AWS", paramVersion: "v1.2"}},
	} {
		rt, p, err := f.Match(c.method, c.path)
		if err != nil || rt.Name != c.route {
			t.Errorf("%s %s: %v %v, want %s", c.method, c.path, rt, err, c.route)
			continue
		}
		for k, v := range c.params {
			if p.Get(k) != v {
				t.Errorf("%s %s: %s = %q, want %q", c.method, c.path, k, p.Get(k), v)
			}
		}
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "v1/modules/acme/network/AWS/versions"},
		{http.MethodGet, "v1/modules/acme/network/aws/v1.2.0/download"},
		{http.MethodGet, "v1/modules/acme/network/aws/1.2.0+b/download"},
		{http.MethodGet, "v1/modules/acme/network/aws/1.2.0/archive.tgz"},
		{http.MethodGet, "v1/modules/acme/network/versions"},
		{http.MethodGet, "v1/modules/acme/net%2Fwork/aws/versions"},
		{http.MethodGet, "modules/acme/network/aws/versions"},
		{http.MethodPut, "upload/modules/acme/../aws/1.0.0"},
		{http.MethodPut, "upload/modules/acme/network/aws"},
		{http.MethodPost, "upload/modules/acme/network/aws/1.0.0"},
		{http.MethodPut, "v1/modules/acme/network/aws/1.2.0/archive.zip"},
	} {
		if rt, _, err := f.Match(c.method, c.path); err == nil {
			t.Errorf("%s %s matched %s", c.method, c.path, rt.Name)
		}
	}
}

// TestR_TF_002_TheDiscoveryDocument: the module service is a path below the repository's address, byte for byte, as JSON with no-cache
// and a validator; a HEAD has the headers without the body (R-TF-002).
func TestR_TF_002_TheDiscoveryDocument(t *testing.T) {
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}})
	r, err := h.Serve(context.Background(), http.MethodGet, DiscoveryPath, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"modules.v1":"/api/terraform/it/tf-local/v1/modules/","providers.v1":"/api/terraform/it/tf-local/v1/providers/"}`
	if r.Code != http.StatusOK || r.Body.String() != want || r.Header().Get("Content-Type") != "application/json" ||
		r.Header().Get("Cache-Control") != "no-cache" || r.Header().Get("ETag") == "" {
		t.Fatalf("%d %q %v", r.Code, r.Body.String(), r.Header())
	}
	head, _ := h.Serve(context.Background(), http.MethodHead, DiscoveryPath, nil, false)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(len(want)) {
		t.Errorf("HEAD: %d %q %v", head.Code, head.Body.String(), head.Header())
	}
	if _, _, err := (Format{}).Match(http.MethodPost, DiscoveryPath); errs.KindOf(err) != errs.MethodNotAllowed {
		t.Errorf("POST: %v, want 405", err)
	}
}

// TestR_TF_005_TheModuleDocuments: the version list newest first, byte for byte; the download answer 204 with the absolute address of
// the archive of the stored type; the 404 problem of a module without versions (R-TF-005).
func TestR_TF_005_TheModuleDocuments(t *testing.T) {
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}})
	for _, p := range []func(*formattest.Host) error{
		publishModule("1.1.0", "module.tar.gz"), publishModule("1.10.0", "module.zip"), publishModule("1.2.0-rc.1", "module.tar.gz"), publishModule("1.2.0", "module.tar.gz"),
	} {
		if err := p(h); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	r, _ := h.Serve(ctx, http.MethodGet, "v1/modules/ACME/Network/aws/versions", nil, false)
	const want = `{"modules":[{"versions":[{"version":"1.10.0"},{"version":"1.2.0"},{"version":"1.2.0-rc.1"},{"version":"1.1.0"}]}]}`
	if r.Code != http.StatusOK || r.Body.String() != want || r.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("versions: %d %q %v", r.Code, r.Body.String(), r.Header())
	}
	again, _ := h.Serve(ctx, http.MethodGet, "v1/modules/acme/network/aws/versions", nil, false, func(rq *http.Request) {
		rq.Header.Set("If-None-Match", r.Header().Get("ETag"))
	})
	if again.Code != http.StatusNotModified {
		t.Errorf("versions with the validator: %d", again.Code)
	}
	for ver, file := range map[string]string{"1.2.0": "archive.tar.gz", "1.10.0": "archive.zip"} {
		d, _ := h.Serve(ctx, http.MethodGet, "v1/modules/acme/network/aws/"+ver+"/download", nil, false)
		loc := formattest.DefaultBaseURL + "/api/terraform/it/tf-local/v1/modules/acme/network/aws/" + ver + "/" + file
		if d.Code != http.StatusNoContent || d.Header().Get("X-Terraform-Get") != loc || d.Body.Len() != 0 || d.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("download %s: %d %q, want %q", ver, d.Code, d.Header().Get("X-Terraform-Get"), loc)
		}
	}
	a, _ := h.Serve(ctx, http.MethodGet, "v1/modules/acme/network/aws/1.10.0/archive.zip", nil, false)
	if a.Code != http.StatusOK || a.Body.String() != string(fixture("module.zip")) {
		t.Errorf("archive: %d, %d bytes", a.Code, a.Body.Len())
	}
	nf, _ := h.Serve(ctx, http.MethodGet, "v1/modules/acme/storage/aws/versions", nil, false)
	if nf.Code != http.StatusNotFound || nf.Header().Get("Content-Type") != errs.ProblemContentType {
		t.Errorf("unknown module: %d %v", nf.Code, nf.Header())
	}
}

// grantOf is a download grant of the in-memory host: it appends a marker, or refuses as the host refuses a URL that is not absolute.
type grantOf struct{ err error }

func (g grantOf) URL(_ *formats.Request, raw string) (string, error) {
	return raw + "?qdr_sig=test", g.err
}

// TestR_TF_005_TheDownloadAnswerCarriesTheGrant: X-Terraform-Get is the URL the host's download grants return for the archive's address,
// only the archive routes take a grant (the mirror's zip among them, R-TF-015), and a refusal of the grants is the answer's (R-TF-005, endpoints.md R-EP-021).
func TestR_TF_005_TheDownloadAnswerCarriesTheGrant(t *testing.T) {
	for _, r := range (Format{}).Routes() {
		if r.DownloadGrant != (r.Name == RouteModuleArchive || r.Name == RouteProviderZip || r.Name == RouteProviderFile || r.Name == RouteMirrorArchive) {
			t.Errorf("%s: DownloadGrant %v", r.Name, r.DownloadGrant)
		}
	}
	ctx := context.Background()
	const download = "v1/modules/acme/network/aws/1.0.0/download"
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Grants: grantOf{}})
	if err := publishModule("1.0.0", "module.tar.gz")(h); err != nil {
		t.Fatal(err)
	}
	d, _ := h.Serve(ctx, http.MethodGet, download, nil, false)
	want := formattest.DefaultBaseURL + "/api/terraform/it/tf-local/v1/modules/acme/network/aws/1.0.0/archive.tar.gz?qdr_sig=test"
	if d.Code != http.StatusNoContent || d.Header().Get("X-Terraform-Get") != want {
		t.Errorf("download: %d %q, want %q", d.Code, d.Header().Get("X-Terraform-Get"), want)
	}
	no := grantOf{err: errs.E(errs.Internal, errs.CodeInternal, "A download grant needs an absolute URL.")}
	refused := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Grants: no})
	if err := publishModule("1.0.0", "module.tar.gz")(refused); err != nil {
		t.Fatal(err)
	}
	if d, _ := refused.Serve(ctx, http.MethodGet, download, nil, false); d.Code != http.StatusInternalServerError || d.Header().Get("X-Terraform-Get") != "" {
		t.Errorf("a refused grant: %d %q", d.Code, d.Header().Get("X-Terraform-Get"))
	}
}
