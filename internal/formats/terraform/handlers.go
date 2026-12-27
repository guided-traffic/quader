package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// discoveryDocument is the service discovery document of R-TF-002: the service URLs are paths below the repository's address, which
// the client resolves against the discovery URL, so that every later request stays on the host the client asked: modules.v1 for the
// module protocol (R-TF-005), providers.v1 for the provider protocol (R-TF-007), login.v1 for terraform login and tofu login where the
// endpoint offers the login (R-TF-009, Q-TF-91). A service a repository does not serve is left out.
type discoveryDocument struct {
	Modules   string        `json:"modules.v1,omitempty"`
	Providers string        `json:"providers.v1,omitempty"`
	Login     *loginService `json:"login.v1,omitempty"`
}

// loginService is login.v1 as the login protocol defines it and both clients read it (ServiceOAuthClient of their svchost): the client
// ID, the authorization code grant, the two endpoints as paths on the host the client asked, and the loopback ports.
type loginService struct {
	Client     string   `json:"client"`
	GrantTypes []string `json:"grant_types"`
	Authz      string   `json:"authz"`
	Token      string   `json:"token"`
	Ports      [2]int   `json:"ports"`
}

// discovery is GET .well-known/terraform.json (R-TF-002): a read of the repository, decided like every read of it. An anonymous caller
// who may not read the repository gets login.v1 alone where the endpoint offers the login, so that terraform login reaches the login
// of a private repository's host and learns nothing of the repository (the route answers anonymous callers, Q-TF-92, ADR-550).
func (f Format) discovery(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	login := loginOf(ctx, rq)
	doc := discoveryDocument{Login: login}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: DiscoveryPath, Actions: readAction()}); err != nil {
		if login == nil || errs.KindOf(err) != errs.Unauthenticated {
			return err
		}
	} else {
		doc = servicesOf(rq.Repo.Class, repositoryPath(rq.Host.Links(rq).Repository()))
		doc.Login = login
	}
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// loginOf is login.v1 of the request's endpoint, nil where it offers no login.
func loginOf(ctx context.Context, rq *formats.Request) *loginService {
	l, ok := rq.Host.Logins().CodeLogin(ctx, rq)
	if !ok {
		return nil
	}
	return &loginService{
		Client: l.Client, GrantTypes: []string{"authz_code"}, Authz: l.AuthorizationPath, Token: l.TokenPath, Ports: [2]int{l.PortMin, l.PortMax},
	}
}

// servicesOf names the services a repository of the class serves below its address base. A local repository serves both registry
// protocols, and so does a virtual one, under its own address, from its members (R-TF-020). A remote serves its upstream's modules through
// the module protocol (R-TF-017); its providers keep the upstream's host in their address and are installed through the network mirror
// (R-TF-015, Q-TF-11), which a client's configuration names and no discovery document announces.
func servicesOf(class formats.Class, base string) discoveryDocument {
	modules := base + protocolV1 + dirModules + "/"
	switch class {
	case formats.Local, formats.Virtual:
		return discoveryDocument{Modules: modules, Providers: base + protocolV1 + dirProviders + "/"}
	case formats.Remote:
		return discoveryDocument{Modules: modules}
	}
	return discoveryDocument{}
}

// repositoryPath is the path of the repository's address: "/api/terraform/infra/tf-local/".
func repositoryPath(repoURL string) string {
	u, err := url.Parse(repoURL)
	if err != nil || u.EscapedPath() == "" {
		return "/"
	}
	return u.EscapedPath()
}

// readAction is the action of every read route (R-TF-010).
func readAction() []formats.Action { return []formats.Action{formats.ActionRead} }

// moduleOf is the module the parameters of a protocol route name; the route's matcher checked the grammars.
func moduleOf(p formats.Params) Module {
	return Module{Namespace: p.Get(paramNamespace), Name: p.Get(paramName), System: p.Get(paramSystem)}
}

type versionEntry struct {
	Version string `json:"version"`
}

type moduleVersions struct {
	Versions []versionEntry `json:"versions"`
}

type versionsDocument struct {
	Modules []moduleVersions `json:"modules"`
}

// versions is GET v1/modules/<ns>/<name>/<system>/versions (R-TF-005): the stored versions, newest first by precedence; 404 when the
// repository holds none.
func (f Format) versions(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	m := moduleOf(rq.Params)
	pkg := m.Package()
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Path: VersionsDocumentPath(pkg), Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Remote {
		return f.remoteModuleVersions(ctx, rq, w, m)
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualList(ctx, rq, w, VersionsDocumentPath(pkg), errs.NotFoundBecause("no member of this repository has a version of the module "+m.Display()))
	}
	live, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), pkg)
	if err != nil {
		return err
	}
	if len(live) == 0 {
		return errs.NotFoundBecause("the repository holds no version of the module " + m.Display())
	}
	vs := make([]string, 0, len(live))
	for _, v := range live {
		vs = append(vs, v.Version)
	}
	return writeModuleVersions(rq, w, vs)
}

// download is GET v1/modules/<ns>/<name>/<system>/<version>/download (R-TF-005, Q-TF-5): 204 with X-Terraform-Get, the absolute address
// of the version's archive on the response base URL. The clients fetch that address without the registry's credentials.
func (f Format) download(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	m := moduleOf(rq.Params)
	pkg, ver := m.Package(), rq.Params.Get(paramVersion)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Version: ver, Path: DownloadPath(pkg, ver), Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Remote {
		return f.remoteModuleDownload(ctx, rq, w, m, ver)
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualDownload(ctx, rq, w, m, ver)
	}
	typ, found, err := storedArchive(ctx, rq, pkg, ver)
	if err != nil {
		return err
	}
	if !found {
		return errs.NotFoundBecause("the repository holds no version " + ver + " of the module " + m.Display())
	}
	// The clients fetch the archive without their credential, so the URL carries the grant of the request's token (R-EP-021); an
	// anonymous request and a session get it unchanged.
	loc, err := rq.Host.DownloadGrants().URL(rq, rq.Host.Links(rq).Path(protocolV1+ArchivePath(pkg, ver, typ)))
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("X-Terraform-Get", loc)
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// storedArchive is the type of the archive of a live version, which its generic row carries; found is false for a version the
// repository does not hold.
func storedArchive(ctx context.Context, rq *formats.Request, pkg, ver string) (string, bool, error) {
	live, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), pkg)
	if err != nil {
		return "", false, err
	}
	for _, v := range live {
		if v.Version == ver {
			return archiveOf(v.Attributes), true, nil
		}
	}
	return "", false, nil
}

// versionAttributes are the attributes of a module's generic version row: the type of its archive.
type versionAttributes struct {
	Archive string `json:"archive"`
}

func archiveOf(raw json.RawMessage) string {
	var a versionAttributes
	if json.Unmarshal(raw, &a) == nil && a.Archive == ArchiveZip {
		return ArchiveZip
	}
	return ArchiveTarGz
}

// archive is GET and HEAD v1/modules/<ns>/<name>/<system>/<version>/archive.<type> (R-TF-005): the stored archive with the streaming,
// range and conditional rules of the core; the suffix of the other type answers 404.
func (f Format) archive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	ctx = withHeldLocations(ctx)
	m := moduleOf(rq.Params)
	pkg, ver := m.Package(), rq.Params.Get(paramVersion)
	path := ArchivePath(pkg, ver, rq.Params.Get(paramArchive))
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Version: ver, Path: path, Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Remote {
		return f.remoteArchive(ctx, rq, w, m, ver, path)
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualArchive(ctx, rq, w, m, ver, path)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return errs.NotFoundBecause("the repository holds no " + archiveFile(rq.Params.Get(paramArchive)) + " of " + m.Display() + " " + ver)
	}
	return rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeMayRevalidate)
}

// writeDocument answers a JSON document of the protocol with its validator (R-TF-002, R-TF-005): the ETag is the SHA-256 of the body,
// a matching If-None-Match answers 304, and Cache-Control no-cache makes a client ask again every time.
func writeDocument(rq *formats.Request, w http.ResponseWriter, status int, body []byte) error {
	return writeTyped(rq, w, status, "application/json", body)
}

// writeTyped is writeDocument with another media type: the armored keys of signing-key.asc.
func writeTyped(rq *formats.Request, w http.ResponseWriter, status int, contentType string, body []byte) error {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-cache")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return nil
}

// ifNoneMatch reports whether a client's If-None-Match names the ETag (weak comparison) or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// sameDigest compares two SHA-256 digests.
func sameDigest(a, b []byte) bool { return len(a) == sha256.Size && bytes.Equal(a, b) }
