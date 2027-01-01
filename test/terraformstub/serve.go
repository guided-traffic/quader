package terraformstub

import (
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/test/gitstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The kinds a request is counted as (stubkit.Entry.Kind).
const (
	KindDiscovery        = "discovery"
	KindProviderVersions = "provider-versions"
	KindProviderDownload = "provider-download"
	KindSums             = "sums"
	KindSumsSig          = "sums-sig"
	KindZip              = "zip"
	KindModuleVersions   = "module-versions"
	KindModuleDownload   = "module-download"
	KindCodeload         = "codeload"
	KindGitHub           = "github"
	KindArchive          = "archive"
	KindGit              = "git"
	KindDocsIndex        = "docs-index"
	KindDocsPage         = "docs-page"
	KindOther            = "other"
)

const controlPrefix = "/-/stub/"

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	host := stubkit.HostName(r.Host)
	seg := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	var kind string
	var serve func(http.ResponseWriter, *http.Request, []string)
	switch host {
	case s.cfg.ReleaseHost:
		kind, serve = releaseKind(seg), s.serveRelease
	case s.cfg.CodeloadHost:
		kind, serve = KindCodeload, s.serveCodeload
	case s.cfg.GitHubHost:
		kind, serve = KindGitHub, s.serveGitHub
	case s.cfg.DocsHost:
		kind, serve = docsKind(seg), s.serveDocs
	case s.cfg.GitHost:
		// Git's smart HTTP is a POST: the Git host answers it before the read-only rule of the other hosts.
		cw, done := s.counter.Record(w, r, KindGit)
		defer done()
		s.cfg.Logger.Info("request", "method", r.Method, "host", r.Host, "path", r.URL.EscapedPath())
		if s.Mode().Down {
			writeText(cw, http.StatusServiceUnavailable, "the test upstream is down")
			return
		}
		s.gitServer().ServeHTTP(cw, r)
		return
	default:
		kind, serve = registryKind(r.URL.Path, seg), s.serveRegistry
	}
	cw, done := s.counter.Record(w, r, kind)
	defer done()
	s.cfg.Logger.Info("request", "method", r.Method, "host", r.Host, "path", r.URL.EscapedPath())
	switch {
	case s.Mode().Down:
		writeText(cw, http.StatusServiceUnavailable, "the test upstream is down")
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		cw.Header().Set("Allow", "GET, HEAD")
		writeText(cw, http.StatusMethodNotAllowed, "the test upstream serves reads only")
	default:
		serve(cw, r, seg)
	}
}

func registryKind(path string, seg []string) string {
	switch {
	case path == "/.well-known/terraform.json":
		return KindDiscovery
	case len(seg) == 5 && seg[0] == "v1" && seg[1] == "providers" && seg[4] == "versions":
		return KindProviderVersions
	case len(seg) == 8 && seg[0] == "v1" && seg[1] == "providers" && seg[5] == "download":
		return KindProviderDownload
	case len(seg) == 6 && seg[0] == "v1" && seg[1] == "modules" && seg[5] == "versions":
		return KindModuleVersions
	case len(seg) == 7 && seg[0] == "v1" && seg[1] == "modules" && seg[6] == "download":
		return KindModuleDownload
	case len(seg) == 5 && seg[0] == "archives" && strings.HasSuffix(seg[4], ".tar.gz"):
		return KindArchive
	}
	return KindOther
}

func releaseKind(seg []string) string {
	if len(seg) != 4 {
		return KindOther
	}
	switch f := seg[3]; {
	case strings.HasSuffix(f, ".zip"):
		return KindZip
	case strings.HasSuffix(f, ".sig"):
		return KindSumsSig
	case strings.HasSuffix(f, "_SHA256SUMS"):
		return KindSums
	}
	return KindOther
}

func (s *Server) serveRegistry(w http.ResponseWriter, r *http.Request, seg []string) {
	switch registryKind(r.URL.Path, seg) {
	case KindDiscovery:
		writeJSON(w, map[string]string{"modules.v1": "/v1/modules/", "providers.v1": "/v1/providers/"})
	case KindProviderVersions:
		s.serveProviderVersions(w, seg[2], seg[3])
	case KindProviderDownload:
		s.serveProviderDownload(w, r, seg[2], seg[3], seg[4], Platform{OS: seg[6], Arch: seg[7]})
	case KindModuleVersions:
		s.serveModuleVersions(w, seg[2], seg[3], seg[4])
	case KindModuleDownload:
		s.serveModuleDownload(w, r, seg[2], seg[3], seg[4], seg[5])
	case KindArchive:
		s.serveArchive(w, r, seg[1], seg[2], seg[3], strings.TrimSuffix(seg[4], ".tar.gz"))
	default:
		writeErrors(w, http.StatusNotFound, "not found")
	}
}

type platformDoc struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

type versionDoc struct {
	Version   string        `json:"version"`
	Protocols []string      `json:"protocols"`
	Platforms []platformDoc `json:"platforms"`
}

// protocols is what every provider version of the stub speaks.
var protocols = []string{"5.0"}

func (s *Server) serveProviderVersions(w http.ResponseWriter, ns, typ string) {
	p, _ := s.lookup(ns, typ, "")
	if p == nil || len(p.versions) == 0 {
		writeErrors(w, http.StatusNotFound, "Not Found")
		return
	}
	out := make([]versionDoc, 0, len(p.versions))
	for _, v := range p.versions {
		d := versionDoc{Version: v.version, Protocols: protocols}
		for _, pl := range v.platforms {
			d.Platforms = append(d.Platforms, platformDoc(pl))
		}
		out = append(out, d)
	}
	writeJSON(w, map[string]any{"id": p.name(), "versions": out, "warnings": nil})
}

// gpgKey is one entry of signing_keys.gpg_public_keys.
type gpgKey struct {
	KeyID          string  `json:"key_id"`
	ASCIIArmor     string  `json:"ascii_armor"`
	TrustSignature string  `json:"trust_signature"`
	Source         string  `json:"source"`
	SourceURL      *string `json:"source_url"`
}

type downloadDoc struct {
	Protocols           []string `json:"protocols"`
	OS                  string   `json:"os"`
	Arch                string   `json:"arch"`
	Filename            string   `json:"filename"`
	DownloadURL         string   `json:"download_url"`
	ShasumsURL          string   `json:"shasums_url"`
	ShasumsSignatureURL string   `json:"shasums_signature_url"`
	Shasum              string   `json:"shasum"`
	SigningKeys         struct {
		GPGPublicKeys []gpgKey `json:"gpg_public_keys"`
	} `json:"signing_keys"`
}

// serveProviderDownload answers a platform's download in the shape of registry.terraform.io: absolute URLs on the release host, on the
// port the request came in on.
func (s *Server) serveProviderDownload(w http.ResponseWriter, r *http.Request, ns, typ, ver string, pl Platform) {
	p, v := s.lookup(ns, typ, ver)
	if v == nil || !slices.Contains(v.platforms, pl) {
		writeErrors(w, http.StatusNotFound, "Not Found")
		return
	}
	rel, err := s.release(p, v)
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}
	base := "https://" + withPort(s.cfg.ReleaseHost, r.Host) + "/" + p.ns + "/" + p.typ + "/" + v.version + "/"
	zip := ZipName(p.typ, v.version, pl)
	d := downloadDoc{
		Protocols: protocols, OS: pl.OS, Arch: pl.Arch, Filename: zip, DownloadURL: base + zip,
		ShasumsURL: base + SumsName(p.typ, v.version), ShasumsSignatureURL: base + SumsSigName(p.typ, v.version), Shasum: rel.SHA256[zip],
	}
	d.SigningKeys.GPGPublicKeys = []gpgKey{}
	if m := s.Mode(); !listed(m.NoKeys, p.name()) {
		fingerprint, key := UpstreamFingerprint, s.upstream
		if listed(m.OtherKey, p.name()) {
			fingerprint, key = StrayFingerprint, s.stray
		}
		d.SigningKeys.GPGPublicKeys = append(d.SigningKeys.GPGPublicKeys, gpgKey{
			KeyID: KeyID(fingerprint), ASCIIArmor: key.publicArm, Source: "Quader test upstream",
		})
	}
	writeJSON(w, d)
}

// serveRelease serves a zip, SHA256SUMS or its signature below /<ns>/<type>/<version>/, with the switches of the mode.
func (s *Server) serveRelease(w http.ResponseWriter, r *http.Request, seg []string) {
	if len(seg) != 4 {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	p, v := s.lookup(seg[0], seg[1], seg[2])
	if v == nil {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	rel, err := s.release(p, v)
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}
	m := s.Mode()
	var body []byte
	switch file := seg[3]; {
	case file == SumsName(p.typ, v.version):
		body = rel.Sums
		if listed(m.AlteredSums, p.name()) {
			body = append(append([]byte(nil), body...), []byte(strings.Repeat("0", 64)+"  terraform-provider-"+p.typ+"_"+v.version+"_plan9_amd64.zip\n")...)
		}
	case file == SumsSigName(p.typ, v.version):
		body = rel.SumsSig
		if listed(m.UnknownKey, p.name()) || listed(m.OtherKey, p.name()) {
			if body, err = s.stray.sign(rel.Sums); err != nil {
				writeText(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	default:
		z, ok := rel.Zips[file]
		if !ok {
			writeText(w, http.StatusNotFound, "not found")
			return
		}
		body = z
		if listed(m.AlteredZip, p.name()) {
			body = append(append([]byte(nil), z...), 0)
		}
	}
	writeBytes(w, r, "application/octet-stream", body)
}

func (s *Server) serveModuleVersions(w http.ResponseWriter, ns, name, system string) {
	m := s.module(ns, name, system)
	if m == nil {
		writeErrors(w, http.StatusNotFound, "Not Found")
		return
	}
	vs := make([]map[string]string, 0, len(m.versions))
	for _, v := range m.versions {
		vs = append(vs, map[string]string{"version": v})
	}
	writeJSON(w, map[string]any{"modules": []any{map[string]any{"source": m.path(), "versions": vs}}})
}

// serveModuleDownload answers 204 with the location of the version's source: for a module on GitHub the location registry.terraform.io
// gives, a Git address pinned to a commit with "//<dir>" for a module of a subdirectory; for one of an HTTPS archive the archive on the
// registry's host; for one of a Git repository the repository at the version's tag.
func (s *Server) serveModuleDownload(w http.ResponseWriter, r *http.Request, ns, name, system, ver string) {
	m := s.module(ns, name, system)
	if m == nil || !slices.Contains(m.versions, ver) {
		writeErrors(w, http.StatusNotFound, "Not Found")
		return
	}
	var loc string
	if set, ok := s.locationOf(m.path(), ver); ok {
		w.Header().Set("X-Terraform-Get", set)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch m.source {
	case sourceArchive:
		loc = "https://" + r.Host + "/archives/" + m.path() + "/" + ver + ".tar.gz"
	case sourceGit:
		loc = "git::https://" + withPort(s.cfg.GitHost, r.Host) + m.gitPath() + "?ref=v" + ver
	default:
		loc = "git::https://" + withPort(s.cfg.GitHubHost, r.Host) + "/" + m.owner + "/" + m.repo
		if m.dir != "" {
			loc += "//" + m.dir
		}
		loc += "?ref=" + m.ref(ver)
	}
	w.Header().Set("X-Terraform-Get", loc)
	w.WriteHeader(http.StatusNoContent)
}

// serveArchive answers /archives/<ns>/<name>/<system>/<version>.tar.gz with the version's tree of a module of the archive source.
func (s *Server) serveArchive(w http.ResponseWriter, r *http.Request, ns, name, system, ver string) {
	m := s.module(ns, name, system)
	if m == nil || m.source != sourceArchive || !slices.Contains(m.versions, ver) {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	body, err := plainArchive(m, ver)
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeBytes(w, r, "application/x-gzip", body)
}

// gitServer is the Git host's server of the moment; DropModuleVersion and ResetAll change its repositories.
func (s *Server) gitServer() *gitstub.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.git
}

// moduleByRepo finds a module version by its repository and the ref of its location.
func (s *Server) moduleByRepo(owner, repo, ref string) (*moduleDef, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.modules {
		if m.source != sourceGitHub || m.owner != owner || m.repo != repo {
			continue
		}
		for _, v := range m.versions {
			if m.ref(v) == ref {
				return m, v
			}
		}
	}
	return nil, ""
}

// serveCodeload answers /<owner>/<repo>/tar.gz/<ref> with the module version's archive.
func (s *Server) serveCodeload(w http.ResponseWriter, r *http.Request, seg []string) {
	if len(seg) != 4 || seg[2] != "tar.gz" {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	m, v := s.moduleByRepo(seg[0], seg[1], seg[3])
	if m == nil {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	body, err := moduleArchive(m, v, listed(s.Mode().LooseArchive, m.path()))
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeBytes(w, r, "application/x-gzip", body)
}

// serveGitHub redirects /<owner>/<repo>/archive/<ref>.tar.gz to the codeload host, as github.com does.
func (s *Server) serveGitHub(w http.ResponseWriter, r *http.Request, seg []string) {
	if len(seg) != 4 || seg[2] != "archive" || !strings.HasSuffix(seg[3], ".tar.gz") {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	ref := strings.TrimSuffix(seg[3], ".tar.gz")
	// The target is the stub's own codeload host; the path segments are the request's, as github.com redirects them.
	http.Redirect(w, r, "https://"+withPort(s.cfg.CodeloadHost, r.Host)+"/"+seg[0]+"/"+seg[1]+"/tar.gz/"+ref, http.StatusFound) //nolint:gosec // see above
}

// withPort is host with the port of the Host header the request came with, if it had one.
func withPort(host, requestHost string) string {
	if _, port, err := net.SplitHostPort(requestHost); err == nil && port != "" {
		return net.JoinHostPort(host, port)
	}
	return host
}

func writeJSON(w http.ResponseWriter, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// writeErrors is the error shape of the registries: {"errors":["..."]}.
func writeErrors(w http.ResponseWriter, status int, msg string) {
	body, _ := json.Marshal(map[string][]string{"errors": {msg}})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeText(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(msg + "\n"))
}

func writeBytes(w http.ResponseWriter, r *http.Request, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}
