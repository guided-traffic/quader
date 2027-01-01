package terraform

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The upstream's module of the remote cases: acme/network/aws with 1.0.0, whose location is a GitHub source at a commit, and 1.1.0, whose
// location is a Subversion repository, which neither Quader nor go-getter fetches. The archive is the GitHub form: one top directory with a main.tf, a
// few hundred bytes.
const (
	moduleUpstreamPkg = "acme/network/aws"
	moduleGitHub      = "1.0.0"
	moduleRefused     = "1.1.0"
	moduleCommit      = "0123456789abcdef0123456789abcdef01234567"
	moduleRefusedLoc  = "svn::https://svn.example.com/acme/network?rev=1100"
)

// moduleGitHubLoc is the location the upstream answers for moduleGitHub, as registry.terraform.io writes it.
var moduleGitHubLoc = "git::https://github.com/acme/terraform-aws-network?ref=" + moduleCommit

// githubArchive is a codeload archive of the module as `git archive` writes it: a PAX global header with the commit, then everything below
// one top directory <repo>-<commit>/, a script among it with its executable bit.
func githubArchive() []byte {
	top := "terraform-aws-network-" + moduleCommit + "/"
	return tarGzRaw(
		tar.Header{Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": moduleCommit}},
		tar.Header{Name: top, Typeflag: tar.TypeDir, Mode: 0o775},
		tar.Header{Name: top + "main.tf", Typeflag: tar.TypeReg, Mode: 0o664},
		tar.Header{Name: top + "scripts/", Typeflag: tar.TypeDir, Mode: 0o775},
		tar.Header{Name: top + "scripts/run.sh", Typeflag: tar.TypeReg, Mode: 0o775},
	)
}

// tarGzRaw is a gzip-compressed tar archive of the headers as they are given, each regular file with a short body.
func tarGzRaw(hs ...tar.Header) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, h := range hs {
		body := []byte("# " + h.Name + "\n")
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(body))
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			h.Format = tar.FormatPAX
		}
		if err := tw.WriteHeader(&h); err != nil {
			panic(err)
		}
		if h.Typeflag == tar.TypeReg {
			_, _ = tw.Write(body)
		}
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

// stripped is the archive the remote stores of a codeload answer: the rewrite of acceptGitHubArchive.
func stripped(archive []byte) ([]byte, error) {
	resp := &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Length": {strconv.Itoa(len(archive))}},
		ContentLength: int64(len(archive)), Body: io.NopCloser(bytes.NewReader(archive)), Request: codeloadRequest(),
	}
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
	if err := (remoteAdapter{}).AcceptResponse(path, resp); err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return io.ReadAll(resp.Body)
}

// codeloadRequest is the request of codeload's archive of moduleGitHub, as the engine sends it.
func codeloadRequest() *http.Request {
	req, _ := http.NewRequest(http.MethodGet, "https://codeload.github.com/acme/terraform-aws-network/tar.gz/"+moduleCommit, nil)
	return req
}

// locationDoc is a stored download answer.
func locationDoc(loc string) []byte {
	b, err := json.Marshal(locationDocument{Location: loc})
	if err != nil {
		panic(err)
	}
	return b
}

// moduleVersionsDoc is the upstream's version list of the module.
func moduleVersionsDoc(vs ...string) []byte {
	type entry struct {
		Version string `json:"version"`
	}
	d := map[string]any{"modules": []map[string]any{{"versions": func() []entry {
		out := []entry{}
		for _, v := range vs {
			out = append(out, entry{Version: v})
		}
		return out
	}()}}}
	b, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	return b
}

// moduleUpstream is the fake upstream with both versions of the module; the archive of moduleGitHub is the codeload archive.
func moduleUpstream() *formattest.MemRemote {
	return &formattest.MemRemote{
		Docs: map[string][]byte{
			VersionsDocumentPath(moduleUpstreamPkg):        moduleVersionsDoc(moduleGitHub, moduleRefused),
			LocationPath(moduleUpstreamPkg, moduleGitHub):  locationDoc(moduleGitHubLoc),
			LocationPath(moduleUpstreamPkg, moduleRefused): locationDoc(moduleRefusedLoc),
		},
		Artifacts: map[string][]byte{ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz): githubArchive()},
	}
}

// onModuleRemote runs a content case on a remote repository of the module's upstream.
func onModuleRemote() *formattest.ContentRemote {
	return &formattest.ContentRemote{URL: upstreamOrigin + "/", Upstream: moduleUpstream}
}

// remoteModuleContent are the content cases of the module protocol on a remote repository (R-TF-017).
func remoteModuleContent() []formattest.ContentCase {
	base := "v1/modules/" + moduleUpstreamPkg + "/"
	return []formattest.ContentCase{
		{Name: "remote module versions", Path: base + "versions", Remote: onModuleRemote()},
		{Name: "remote module versions of a module the upstream lacks", Path: "v1/modules/acme/nope/aws/versions", Remote: onModuleRemote(), Status: http.StatusNotFound},
		{Name: "remote module download", Path: base + moduleGitHub + "/download", Remote: onModuleRemote(), Status: http.StatusNoContent},
		{Name: "remote module download refused", Path: base + moduleRefused + "/download", Remote: onModuleRemote(), Status: http.StatusBadGateway},
		{Name: "remote module download of a version the upstream lacks", Path: base + "9.9.9/download", Remote: onModuleRemote(), Status: http.StatusNotFound},
		{Name: "remote module archive", Path: base + moduleGitHub + "/archive.tar.gz", Remote: onModuleRemote(), Seed: cacheModuleArchive},
	}
}

// cacheModuleArchive stores what a remote holds once it fetched the archive of moduleGitHub: the archive without its top directory as an
// item of its fill, checked as the fill checks it, whose commit records the version.
func cacheModuleArchive(h *formattest.Host) error {
	ctx := context.Background()
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
	archive, err := stripped(githubArchive())
	if err != nil {
		return err
	}
	ins, err := (remoteAdapter{}).InspectFill(ctx, fillContext(h), path, formattest.Spool(archive))
	if err != nil {
		return err
	}
	_, err = h.Fill(ctx, path, "application/gzip", archive, ins)
	return err
}

// fillContext is the remote context the engine hands InspectFill: the host's repository and its data port.
func fillContext(h *formattest.Host) formats.RemoteContext {
	return formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
}

// storedRemote is the fake upstream behind the remote engine's store: a document the upstream answered is stored, and a request of the
// cache view (CacheView) reads what is stored without asking the upstream, as the engine serves it (R-REPO-032).
type storedRemote struct {
	*formattest.MemRemote
	mu     sync.Mutex
	stored map[string][]byte
}

func (s *storedRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	s.mu.Lock()
	b, ok := s.stored[p.Path]
	s.mu.Unlock()
	if rq.CacheView {
		if !ok {
			return nil, errs.NotFoundBecause("this request is answered from the cache alone")
		}
		return &formats.RemoteDocument{Size: int64(len(b)), Bytes: func(context.Context) ([]byte, error) { return bytes.Clone(b), nil }}, nil
	}
	d, err := s.MemRemote.Metadata(ctx, rq, p, variant)
	if err != nil || d.Status.Negative {
		return d, err
	}
	if b, err = d.Bytes(ctx); err == nil {
		s.mu.Lock()
		s.stored[p.Path] = b
		s.mu.Unlock()
	}
	return d, err
}

// forget drops a stored document, as a purge of the remote's cache entry does.
func (s *storedRemote) forget(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.stored, path)
}

// moduleRemoteHost is a remote repository over the fake upstream behind a store, with the grants of the routes' tests.
func moduleRemoteHost(m *formattest.MemRemote, edit func(*formattest.HostOptions)) *formattest.Host {
	h, _ := moduleRemoteStore(m, edit)
	return h
}

// moduleRemoteStore is moduleRemoteHost with the store of the remote's documents.
func moduleRemoteStore(m *formattest.MemRemote, edit func(*formattest.HostOptions)) (*formattest.Host, *storedRemote) {
	o := hostOptions()
	sr := &storedRemote{MemRemote: m, stored: map[string][]byte{}}
	o.Class, o.RemoteURL, o.Remote, o.Grants = formats.Remote, upstreamOrigin+"/", sr, grantOf{}
	if edit != nil {
		edit(&o)
	}
	// The data port reads the documents the remote stored, as the engine's cache entries are read (StoredDocument).
	if mem, ok := o.Data.(*memStore); ok {
		mem.remoteDocs = func(path string) ([]byte, bool) {
			sr.mu.Lock()
			defer sr.mu.Unlock()
			b, ok := sr.stored[path]
			return bytes.Clone(b), ok
		}
	}
	h := formattest.NewHost(Format{}, o)
	if mem, ok := o.Data.(*memStore); ok {
		mem.itemProps = h.ItemProperties
	}
	return h, sr
}

// TestR_TF_017_TheLocationOfARemoteModule: a GitHub source at one ref, in go-getter's forced form or its shorthand, with or without a
// subdirectory, becomes the archive at codeload.github.com and the subdirectory the client descends into, the shorthand's path below the
// repository joined with the part after "//" as Terraform's and OpenTofu's detection join them; every other location (another host, a
// subdirectory that is a glob or not as written, a parameter beside ref, no ref, a user, a port, SSH, a ref codeload's path would not
// carry as it is) is not GitHub's form and is read as another source or refused (TestR_TF_017_EveryLocationFormIsFetchedOrRefused;
// R-TF-017, Q-TF-12, Q-TF-60). Microseconds.
func TestR_TF_017_TheLocationOfARemoteModule(t *testing.T) {
	const sha = moduleCommit
	const net = "https://codeload.github.com/acme/net/tar.gz/v1.2.0"
	for _, tc := range []struct {
		loc, codeload, dir string
	}{
		{"git::https://github.com/terraform-aws-modules/terraform-aws-vpc?ref=" + sha, "https://codeload.github.com/terraform-aws-modules/terraform-aws-vpc/tar.gz/" + sha, ""},
		{"git::https://github.com/acme/net.git?ref=v1.2.0", net, ""},
		{"git::https://GitHub.com/acme/net?ref=release/1.x", "https://codeload.github.com/acme/net/tar.gz/release/1.x", ""},
		{"github.com/acme/net?ref=v1.2.0", net, ""},
		{"github.com/acme/net.git?ref=" + sha, "https://codeload.github.com/acme/net/tar.gz/" + sha, ""},
		// a subdirectory
		{"git::https://github.com/acme/net//modules/vpc?ref=v1.2.0", net, "modules/vpc"},
		{"git::https://github.com/acme/net.git//modules/vpc?ref=v1.2.0", net, "modules/vpc"},
		{"github.com/acme/net//modules/vpc?ref=v1.2.0", net, "modules/vpc"},
		{"github.com/acme/net.git//vpc?ref=v1.2.0", net, "vpc"},
		{"github.com/acme/net/modules/vpc?ref=v1.2.0", net, "modules/vpc"},
		{"github.com/acme/net/modules//vpc?ref=v1.2.0", net, "modules/vpc"},
		// not GitHub's form
		{"git::https://github.com/acme/net//modules/*?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net//?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net//modules/../x?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net//modules/vpc/?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net//modules%2Fvpc?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net//a//b?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net/modules//vpc?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net?ref=v1.2.0//modules/vpc", "", ""},
		{"github.com/acme/net//modules/vpc", "", ""},
		{"github.com/acme/net/?ref=v1.2.0", "", ""},
		{"git::https://github.com/acme/net?ref=v1.2.0&depth=1", "", ""},
		{"git::https://github.com/acme/net?ref=v1&ref=v2", "", ""},
		{"git::https://github.com/acme/net", "", ""},
		{"git::https://github.com/acme?ref=v1", "", ""},
		{"git::https://github.com/acme/net/tree?ref=v1", "", ""},
		{"git::https://user@github.com/acme/net?ref=v1", "", ""},
		{"git::https://github.com:8443/acme/net?ref=v1", "", ""},
		{"git::http://github.com/acme/net?ref=v1", "", ""},
		{"git::ssh://git@github.com/acme/net.git?ref=v1", "", ""},
		{"git@github.com:acme/net.git?ref=v1", "", ""},
		{"git::https://github.com/acme/net?ref=v1#frag", "", ""},
		{"git::https://github.com/acme/net?ref=../../x", "", ""},
		{"git::https://github.com/acme/net?ref=-v1", "", ""},
		{"git::https://github.com/acme/n%2Fet?ref=v1", "", ""},
		{"git::https://github.com/-acme/net?ref=v1", "", ""},
		{"git::https://github.com.evil.example/acme/net?ref=v1", "", ""},
		{"git::https://gitlab.com/acme/net.git?ref=v1", "", ""},
		{"https://example.com/net-1.2.0.tar.gz", "", ""},
		{"s3::https://s3.amazonaws.com/bucket/net.zip", "", ""},
		{"gcs::https://www.googleapis.com/storage/v1/bucket/net.zip", "", ""},
		{"https://registry.upstream.test/v1/modules/acme/net/aws/1.2.0/archive.tar.gz?sig=x", "", ""},
	} {
		g, ok := parseGitHubLocation(tc.loc)
		switch {
		case tc.codeload == "" && ok:
			t.Errorf("%s: translated to %s //%s, want no GitHub source", tc.loc, g.CodeloadURL(), g.Dir)
		case tc.codeload != "" && (!ok || g.CodeloadURL() != tc.codeload || g.Dir != tc.dir):
			t.Errorf("%s: %v %q //%q, want %s //%q", tc.loc, ok, g.CodeloadURL(), g.Dir, tc.codeload, tc.dir)
		}
	}
	for addr, want := range map[string]string{
		"https://q.example/v1/archive.tar.gz?qdr_exp=1&qdr_sig=x": "https://q.example/v1/archive.tar.gz//modules/vpc?qdr_exp=1&qdr_sig=x",
		"https://q.example/v1/archive.tar.gz":                     "https://q.example/v1/archive.tar.gz//modules/vpc",
	} {
		if got := withDirectory(addr, "modules/vpc"); got != want {
			t.Errorf("withDirectory(%q) = %q, want %q", addr, got, want)
		}
	}
}

// TestR_TF_017_TheUpstreamsDownloadAnswer: the header X-Terraform-Get of registry.terraform.io's 204 and the JSON location of
// registry.opentofu.org's 200 are both stored as {"location": …}, a relative location resolved against the download URL; an answer
// without a location, a location of control characters and one over 4 KiB are refused with 502 before a byte is stored. The upstream's
// addresses of the version list, the download answer and the archive's default lie below its modules.v1.
func TestR_TF_017_TheUpstreamsDownloadAnswer(t *testing.T) {
	dl := "https://registry.upstream.test/v1/modules/acme/network/aws/1.0.0/download"
	answer := func(status int, header, body string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, dl, nil)
		r := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}
		if header != "" {
			r.Header.Set("X-Terraform-Get", header)
		}
		return r
	}
	for _, tc := range []struct {
		name               string
		status             int
		header, body, want string
	}{
		{"204 with the header", http.StatusNoContent, moduleGitHubLoc, "", moduleGitHubLoc},
		{"200 with a JSON location", http.StatusOK, "", `{"location":"` + moduleGitHubLoc + `"}`, moduleGitHubLoc},
		{"a location relative to the host", http.StatusNoContent, "/archives/net-1.0.0.tar.gz", "", "https://registry.upstream.test/archives/net-1.0.0.tar.gz"},
		{"a location relative to the answer", http.StatusNoContent, "./net.tar.gz", "", "https://registry.upstream.test/v1/modules/acme/network/aws/1.0.0/net.tar.gz"},
		{"no location", http.StatusNoContent, "", "", ""},
		{"a JSON body without one", http.StatusOK, "", `{"other":1}`, ""},
		{"a control character", http.StatusOK, "", `{"location":"git::https://github.com/a/b?ref=x\u0007y"}`, ""},
		{"a location over 4 KiB", http.StatusOK, "", `{"location":"https://e.example/` + strings.Repeat("a", 4<<10) + `"}`, ""},
	} {
		resp := answer(tc.status, tc.header, tc.body)
		err := acceptLocation(resp)
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if tc.want == "" {
			if errs.KindOf(err) != errs.UpstreamFailed {
				t.Errorf("%s: %v, want 502", tc.name, err)
			}
			continue
		}
		got, _, perr := parseLocation(body)
		if err != nil || perr != nil || got != tc.want || resp.ContentLength != int64(len(body)) {
			t.Errorf("%s: %v %v %q (length %d of %d), want %q", tc.name, err, perr, got, resp.ContentLength, len(body), tc.want)
		}
	}

	// Another Quader's answer: what is stored, and what the URL map records, holds no part of the grant (Q-TF-108).
	resp := answer(http.StatusNoContent, "https://quader.example.org/net.tar.gz?qdr_exp=1&qdr_tid=t&qdr_sig=s", "")
	if err := acceptLocation(resp); err != nil {
		t.Fatal(err)
	}
	doc, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if p, err := prepareModule(t.Context(), formats.Path{Path: LocationPath(moduleUpstreamPkg, moduleGitHub)}, doc); err != nil ||
		slices.ContainsFunc(p.Mappings, func(m formats.URLMapping) bool { return m.Upstream != "" }) || bytes.Contains(doc, []byte("qdr_")) || !bytes.Contains(doc, []byte(`"credentials":true`)) {
		t.Errorf("a location with a grant: stored %s, mapped %+v, %v; want neither with the grant", doc, p.Mappings, err)
	}

	modules, _ := url.Parse("https://registry.upstream.test/v1/modules/")
	ctx := formats.RemoteContext{Upstream: modules, Discovery: &upstreamDiscovery{modules: modules}}
	for path, want := range map[string]string{
		VersionsDocumentPath(moduleUpstreamPkg):                    "https://registry.upstream.test/v1/modules/acme/network/aws/versions",
		LocationPath(moduleUpstreamPkg, moduleGitHub):              "https://registry.upstream.test/v1/modules/acme/network/aws/1.0.0/download",
		ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz): "https://registry.upstream.test/v1/modules/acme/network/aws/1.0.0/archive.tar.gz",
	} {
		u, err := upstreamURL(ctx, formats.Path{Path: path})
		if err != nil || u.String() != want {
			t.Errorf("%s: %v %v, want %s", path, u, err, want)
		}
	}
	noModules := formats.RemoteContext{Upstream: modules, Discovery: &upstreamDiscovery{providers: modules}}
	if _, err := upstreamURL(noModules, formats.Path{Path: VersionsDocumentPath(moduleUpstreamPkg)}); errs.KindOf(err) != errs.NotFound {
		t.Errorf("an upstream without modules.v1: %v, want 404", err)
	}

	p, err := prepareModule(t.Context(), formats.Path{Path: LocationPath(moduleUpstreamPkg, moduleGitHub)}, locationDoc(moduleGitHubLoc))
	wantMap := []formats.URLMapping{{
		Path:     formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)},
		Upstream: "https://codeload.github.com/acme/terraform-aws-network/tar.gz/" + moduleCommit,
	}}
	if err != nil || !slices.Equal(p.Mappings, wantMap) {
		t.Errorf("a GitHub location maps %+v (%v), want %+v", p.Mappings, err, wantMap)
	}
	if p, err := prepareModule(t.Context(), formats.Path{Path: LocationPath(moduleUpstreamPkg, moduleRefused)}, locationDoc(moduleRefusedLoc)); err != nil || len(p.Mappings) != 0 {
		t.Errorf("a refused location maps %+v (%v)", p.Mappings, err)
	}
	if _, err := prepareModule(t.Context(), formats.Path{Path: VersionsDocumentPath(moduleUpstreamPkg)}, []byte(`{"versions":[]}`)); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("a version list of another shape: %v, want 502", err)
	}
}

// TestR_TF_017_TheModuleProtocolOfARemote: the version list is the upstream's with what the remote holds, newest first; the download
// answer of a GitHub source is Quader's archive with the grant, of a location Quader does not fetch the refusal naming why, and of a
// version the remote holds Quader's archive without a request to the upstream; the archive of a refused location is refused at the gate,
// archive.zip of a tar.gz source answers 404. The discovery document announces modules.v1 alone (R-TF-017, Q-TF-12, Q-TF-100).
func TestR_TF_017_TheModuleProtocolOfARemote(t *testing.T) {
	ctx := context.Background()
	base := "v1/modules/" + moduleUpstreamPkg + "/"
	quader := formattest.DefaultBaseURL + "/api/terraform/it/main/" + base

	m := moduleUpstream()
	h := moduleRemoteHost(m, nil)
	r, _ := h.Serve(ctx, http.MethodGet, DiscoveryPath, nil, false)
	if r.Code != http.StatusOK || strings.Contains(r.Body.String(), "providers.v1") || !strings.Contains(r.Body.String(), `"modules.v1":"/api/terraform/it/`) {
		t.Errorf("discovery: %d %s", r.Code, r.Body)
	}
	r, _ = h.Serve(ctx, http.MethodGet, base+"versions", nil, false)
	if want := `{"modules":[{"versions":[{"version":"1.1.0"},{"version":"1.0.0"}]}]}`; r.Code != http.StatusOK || r.Body.String() != want {
		t.Errorf("versions: %d %s, want %s", r.Code, r.Body, want)
	}
	r, _ = h.Serve(ctx, http.MethodGet, base+moduleGitHub+"/download", nil, false)
	if want := quader + moduleGitHub + "/archive.tar.gz?qdr_sig=test"; r.Code != http.StatusNoContent || r.Header().Get("X-Terraform-Get") != want {
		t.Errorf("download of %s: %d %q, want %q", moduleGitHub, r.Code, r.Header().Get("X-Terraform-Get"), want)
	}
	r, _ = h.Serve(ctx, http.MethodGet, base+moduleRefused+"/download", nil, false)
	if r.Code != http.StatusBadGateway || r.Header().Get("X-Terraform-Get") != "" || !strings.Contains(r.Body.String(), "terraform_module_source_refused") ||
		!strings.Contains(r.Body.String(), `getter \"svn\"`) {
		t.Errorf("download of %s: %d %q %s, want the refusal naming why", moduleRefused, r.Code, r.Header().Get("X-Terraform-Get"), r.Body)
	}

	for _, tc := range []struct {
		path string
		code int
	}{
		{ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz), 0},
		{ArchivePath(moduleUpstreamPkg, moduleRefused, ArchiveTarGz), http.StatusBadGateway},
		{ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveZip), http.StatusNotFound},
		{ArchivePath(moduleUpstreamPkg, "9.9.9", ArchiveTarGz), http.StatusNotFound},
	} {
		rq, err := h.NewRequest(ctx, http.MethodGet, base+"1.0.0/archive.tar.gz", nil)
		if err != nil {
			t.Fatal(err)
		}
		d, err := (remoteAdapter{}).BeforeArtifact(ctx, h, rq, formats.Path{Path: tc.path})
		if code := statusOf(err); (tc.code == 0 && (err != nil || d.SHA256 != nil)) || (tc.code != 0 && code != tc.code) {
			t.Errorf("the gate of %s: %+v %v, want %d", tc.path, d, err, tc.code)
		}
	}

	// The archive of 1.0.0 is stored: the commit records the version, which the remote now holds.
	if err := cacheModuleArchive(h); err != nil {
		t.Fatalf("store the archive: %v", err)
	}
	if live, _, _ := h.Packages().Versions(ctx, h.Ref(), moduleUpstreamPkg); len(live) != 1 || live[0].Version != moduleGitHub || archiveOf(live[0].Attributes) != ArchiveTarGz {
		t.Errorf("the stored version: %+v", live)
	}
	// The upstream drops 1.0.0 and its download answer: the held version is listed and answered from Quader.
	m.Docs[VersionsDocumentPath(moduleUpstreamPkg)] = moduleVersionsDoc(moduleRefused)
	delete(m.Docs, LocationPath(moduleUpstreamPkg, moduleGitHub))
	asked := len(m.Asked())
	r, _ = h.Serve(ctx, http.MethodGet, base+"versions", nil, false)
	if want := `{"modules":[{"versions":[{"version":"1.1.0"},{"version":"1.0.0"}]}]}`; r.Body.String() != want {
		t.Errorf("versions with 1.0.0 held: %s, want %s", r.Body, want)
	}
	r, _ = h.Serve(ctx, http.MethodGet, base+moduleGitHub+"/download", nil, false)
	if want := quader + moduleGitHub + "/archive.tar.gz?qdr_sig=test"; r.Code != http.StatusNoContent || r.Header().Get("X-Terraform-Get") != want {
		t.Errorf("download of a held version: %d %q, want %q", r.Code, r.Header().Get("X-Terraform-Get"), want)
	}
	if slices.Contains(m.Asked()[asked:], "metadata "+LocationPath(moduleUpstreamPkg, moduleGitHub)) {
		t.Errorf("the download answer of a held version asked the upstream: %v", m.Asked()[asked:])
	}
}

// TestR_TF_017_AModuleOfASubdirectory: an upstream location with a subdirectory is fetched as the repository's archive at the ref and
// answered as Quader's archive address with "//<dir>" before the grant; a held version is answered with the subdirectory its fill
// recorded without asking the upstream, and one whose fill found no stored answer, so recorded none, asks the upstream for it rather than
// guess the subdirectory (R-TF-017, Q-TF-60, Q-TF-62, Q-TF-99). Microseconds.
func TestR_TF_017_AModuleOfASubdirectory(t *testing.T) {
	ctx := context.Background()
	base := "v1/modules/" + moduleUpstreamPkg + "/"
	want := formattest.DefaultBaseURL + "/api/terraform/it/main/" + base + moduleGitHub + "/archive.tar.gz//modules/vpc?qdr_sig=test"
	location := LocationPath(moduleUpstreamPkg, moduleGitHub)
	download := func(h *formattest.Host, what string) {
		t.Helper()
		r, _ := h.Serve(ctx, http.MethodGet, base+moduleGitHub+"/download", nil, false)
		if r.Code != http.StatusNoContent || r.Header().Get("X-Terraform-Get") != want {
			t.Errorf("download %s: %d %q, want %q", what, r.Code, r.Header().Get("X-Terraform-Get"), want)
		}
	}
	m := moduleUpstream()
	m.Docs[location] = locationDoc("github.com/acme/terraform-aws-network//modules/vpc?ref=" + moduleCommit)
	h := moduleRemoteHost(m, nil)
	download(h, "of a location with a subdirectory")
	rq, err := h.NewRequest(ctx, http.MethodGet, base+moduleGitHub+"/archive.tar.gz", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (remoteAdapter{}).BeforeArtifact(ctx, h, rq, formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}); err != nil {
		t.Errorf("the gate of the archive: %v, want it fetched", err)
	}
	if err := cacheModuleArchive(h); err != nil {
		t.Fatalf("store the archive: %v", err)
	}
	delete(m.Docs, location)
	asked := len(m.Asked())
	download(h, "of a held version")
	if slices.Contains(m.Asked()[asked:], "metadata "+location) {
		t.Errorf("the download answer of a held version asked the upstream: %v", m.Asked()[asked:])
	}

	// The archive is held, its download answer was never stored, so its fill recorded no subdirectory: the upstream is asked for it.
	m = moduleUpstream()
	m.Docs[location] = locationDoc("git::https://github.com/acme/terraform-aws-network.git//modules/vpc?ref=" + moduleCommit)
	h = moduleRemoteHost(m, nil)
	if err := cacheModuleArchive(h); err != nil {
		t.Fatalf("store the archive: %v", err)
	}
	download(h, "of a held version without a stored download answer")
	if !slices.Contains(m.Asked(), "metadata "+location) {
		t.Errorf("the subdirectory was not read from the upstream: %v", m.Asked())
	}
}

// TestR_TF_017_AHeldModuleVersionNeedsNoDownloadAnswer: the download answer of a version the remote holds names Quader's archive with the
// subdirectory the fill recorded on it, also once the stored download answer is purged and the upstream removed the version, whose
// answer is then a 404; a module at its repository's root is answered without one (R-TF-017, Q-TF-62, Q-TF-99). Milliseconds, an archive
// of a few hundred bytes.
func TestR_TF_017_AHeldModuleVersionNeedsNoDownloadAnswer(t *testing.T) {
	ctx := context.Background()
	base := "v1/modules/" + moduleUpstreamPkg + "/"
	location := LocationPath(moduleUpstreamPkg, moduleGitHub)
	archive := formattest.DefaultBaseURL + "/api/terraform/it/main/" + base + moduleGitHub + "/archive.tar.gz"
	for _, tc := range []struct{ name, loc, want string }{
		{"a module of a subdirectory", "github.com/acme/terraform-aws-network//modules/vpc?ref=" + moduleCommit, archive + "//modules/vpc?qdr_sig=test"},
		{"a module at the repository's root", moduleGitHubLoc, archive + "?qdr_sig=test"},
	} {
		m := moduleUpstream()
		m.Docs[location] = locationDoc(tc.loc)
		h, sr := moduleRemoteStore(m, nil)
		if r, _ := h.Serve(ctx, http.MethodGet, base+moduleGitHub+"/download", nil, false); r.Code != http.StatusNoContent {
			t.Fatalf("%s: the first download answer: %d %s", tc.name, r.Code, r.Body)
		}
		if err := cacheModuleArchive(h); err != nil {
			t.Fatalf("%s: store the archive: %v", tc.name, err)
		}
		m.Docs[VersionsDocumentPath(moduleUpstreamPkg)] = moduleVersionsDoc(moduleRefused)
		delete(m.Docs, location)
		sr.forget(location)
		r, _ := h.Serve(ctx, http.MethodGet, base+moduleGitHub+"/download", nil, false)
		if r.Code != http.StatusNoContent || r.Header().Get("X-Terraform-Get") != tc.want {
			t.Errorf("%s: the download answer of a held version without its stored answer: %d %q %s, want %q", tc.name, r.Code,
				r.Header().Get("X-Terraform-Get"), r.Body, tc.want)
		}
	}
}

// TestR_TF_017_AGitHubArchiveIsStoredWithoutItsTopDirectory: codeload's archive is rewritten as it arrives: the PAX global header and the
// top directory are gone, every entry lies one level higher with its mode, the announced length is dropped, and the same archive gives the
// same bytes. An archive with two entries at its root, a file at its root, nothing below the top directory, a link to an absolute path, a name outside it or
// no gzip is refused with 502 naming the rule; the fill's inspection takes the rewritten archive (R-TF-017, R-TF-004, Q-TF-61, Q-TF-65).
func TestR_TF_017_AGitHubArchiveIsStoredWithoutItsTopDirectory(t *testing.T) {
	ctx := context.Background()
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
	resp := &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Length": {"1"}, "Etag": {`"x"`}}, ContentLength: 1,
		Body: io.NopCloser(bytes.NewReader(githubArchive())), Request: codeloadRequest(),
	}
	if err := (remoteAdapter{}).AcceptResponse(path, resp); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(resp.Body)
	if err != nil || resp.ContentLength != -1 || resp.Header.Get("Content-Length") != "" || resp.Header.Get("ETag") != "" {
		t.Fatalf("the rewrite: %v, length %d, headers %v", err, resp.ContentLength, resp.Header)
	}
	var got []string
	tr := tar.NewReader(mustGunzip(t, out))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, h.Name+" "+strconv.FormatInt(h.Mode, 8))
	}
	if want := []string{"main.tf 664", "scripts/ 775", "scripts/run.sh 775"}; !slices.Equal(got, want) {
		t.Errorf("the stored archive holds %v, want %v", got, want)
	}
	// The tar stream of an archive without a link, as it was written before links were resolved (Q-TF-121).
	if plain, _ := io.ReadAll(mustGunzip(t, out)); hexSum(plain) != "ce178aa251ccc294bde042e88069918e92f93287b212551aff56d8072c8d78a4" {
		t.Errorf("the tar stream of an archive without a link changed: SHA-256 %s", hexSum(plain))
	}
	if again, err := stripped(githubArchive()); err != nil || !bytes.Equal(again, out) {
		t.Errorf("a second rewrite of the same archive differs: %v", err)
	}
	rc := fillContext(formattest.NewHost(Format{}, hostOptions()))
	if ins, err := (remoteAdapter{}).InspectFill(ctx, rc, path, formattest.Spool(out)); err != nil || ins == nil ||
		ins.Properties["terraform.archive"] != ArchiveTarGz {
		t.Errorf("the inspection of the stored archive: %v %+v", err, ins)
	}

	top := "net-" + moduleCommit + "/"
	for _, tc := range []struct {
		name    string
		archive []byte
		refused string
	}{
		{"two top directories", tarGzOf(tar.Header{Name: top + "main.tf", Typeflag: tar.TypeReg}, tar.Header{Name: "other/x.tf", Typeflag: tar.TypeReg}), "more than one entry at its root"},
		{"a file at the root", tarGzOf(tar.Header{Name: "main.tf", Typeflag: tar.TypeReg}), "lies at the archive's root"},
		{"nothing below the top directory", tarGzOf(tar.Header{Name: top, Typeflag: tar.TypeDir}), "nothing below its top directory"},
		{"a link to an absolute path", tarGzOf(tar.Header{Name: top + "main.tf", Typeflag: tar.TypeReg}, tar.Header{Name: top + "l", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}), `"l" is a link to the absolute path`},
		{"a name outside", tarGzOf(tar.Header{Name: top + "../../x.tf", Typeflag: tar.TypeReg}), ".."},
		{"no archive", []byte("not gzip"), "refuses"},
	} {
		_, err := stripped(tc.archive)
		if errs.KindOf(err) != errs.UpstreamFailed || !strings.Contains(err.Error(), tc.refused) {
			t.Errorf("%s: %v, want 502 naming %q", tc.name, err, tc.refused)
		}
	}
	if !(remoteAdapter{}).InspectsFill(path) || (remoteAdapter{}).InspectsFill(formats.Path{Path: LocationPath(moduleUpstreamPkg, moduleGitHub)}) {
		t.Error("InspectsFill takes the archive alone")
	}
}

// mustGunzip opens a gzip stream.
func mustGunzip(t *testing.T, b []byte) io.Reader {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

// TestR_TF_019_TheDeliveryRulesOfARemotesModules: a remote's include and exclude patterns are its delivery rules (R-CUR-002): a version
// they refuse is left out of the version list and its download answer is the refusal, without a request to the upstream; a module they
// refuse whole answers the refusal for every document.
func TestR_TF_019_TheDeliveryRulesOfARemotesModules(t *testing.T) {
	ctx := context.Background()
	base := "v1/modules/" + moduleUpstreamPkg + "/"
	refuse := func(r rules.Rule) func(*formattest.HostOptions) {
		return func(o *formattest.HostOptions) {
			o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{r}}
		}
	}
	m := moduleUpstream()
	h := moduleRemoteHost(m, refuse(rules.Rule{Kind: rc.KindVersion, Name: moduleUpstreamPkg, Version: moduleRefused, Effect: rc.Block}))
	r, _ := h.Serve(ctx, http.MethodGet, base+"versions", nil, false)
	if want := `{"modules":[{"versions":[{"version":"1.0.0"}]}]}`; r.Body.String() != want {
		t.Errorf("versions with 1.1.0 refused: %s, want %s", r.Body, want)
	}
	r, _ = h.Serve(ctx, http.MethodGet, base+moduleRefused+"/download", nil, false)
	if r.Code != http.StatusForbidden || r.Header().Get("Cache-Control") != "no-store" || r.Header().Get("X-Terraform-Get") != "" {
		t.Errorf("download of a refused version: %d %q", r.Code, r.Header().Get("X-Terraform-Get"))
	}
	if slices.Contains(m.Asked(), "metadata "+LocationPath(moduleUpstreamPkg, moduleRefused)) {
		t.Errorf("a refused download asked the upstream: %v", m.Asked())
	}

	whole := moduleRemoteHost(moduleUpstream(), refuse(rules.Rule{Kind: rc.KindPackage, Name: moduleUpstreamPkg, Effect: rc.Block}))
	for _, p := range []string{base + "versions", base + moduleGitHub + "/download"} {
		if r, _ := whole.Serve(ctx, http.MethodGet, p, nil, false); r.Code != http.StatusForbidden || r.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s of a refused module: %d %s", p, r.Code, r.Body)
		}
	}
}

// TestR_AUTHZ_016_ADocumentTheUpstreamLacksAnswersAsAHiddenOne: a document the remote engine answers with its negative entry (a
// version list, a location, a provider's download answer) is the problem of a hidden item, code and detail, with its cause for the
// log. Unit, one read of the kit's empty upstream; microseconds.
func TestR_AUTHZ_016_ADocumentTheUpstreamLacksAnswersAsAHiddenOne(t *testing.T) {
	h := moduleRemoteHost(&formattest.MemRemote{NegativeMisses: true}, nil)
	rq, err := h.NewRequest(t.Context(), http.MethodGet, "v1/modules/acme/network/aws/versions", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = remoteDocument(t.Context(), h, rq, VersionsDocumentPath("acme/network/aws"))
	problem := func(err error) string {
		t.Helper()
		p, _ := errs.ProblemOf(err, "", "")
		b, jerr := json.Marshal(p)
		if jerr != nil {
			t.Fatal(jerr)
		}
		return string(b)
	}
	if got, hidden := problem(err), problem(authz.NotFound()); got != hidden {
		t.Errorf("a document the upstream lacks answers %s, a hidden item %s", got, hidden)
	}
	if e, _ := errs.As(err); e == nil || e.Err == nil {
		t.Errorf("the 404 lost its cause: %v", err)
	}
}

// statusOf is the HTTP status of a handler's error, 0 for none.
func statusOf(err error) int {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Status()
	}
	if err != nil {
		return http.StatusInternalServerError
	}
	return 0
}
