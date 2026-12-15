package terraform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The modules of a remote (R-TF-017, Q-TF-12, Q-TF-100): a remote answers the module registry protocol of R-TF-005 for its upstream's
// modules, on a host bound to it as a local repository does. The upstream's documents are stored and revalidated by the remote engine
// below the module's folder; the archive of a version is its content, fetched once from where the version's location says
// (module_location.go) and stored: GitHub's archive without its top directory (module_repack.go), an HTTPS archive as it is, a Git
// repository's tree at the ref as Quader writes it (git_source.go, git_pack.go). A client is never handed the upstream's location: the
// download answer is Quader's archive address, with the location's subdirectory as "//<dir>", or the refusal
// terraform_module_source_refused for a location Quader does not fetch.
//
//	client                                  Quader (remote)                                 upstream, or where its location points
//	v1/modules/…/versions        ───────▶   modules/…/versions  ─────────────────────────▶  GET <modules.v1>…/versions
//	v1/modules/…/<v>/download    ───────▶   modules/…/<v>/location (the download answer) ─▶  GET <modules.v1>…/<v>/download
//	                                        204, X-Terraform-Get: Quader's archive[//<dir>]?grant
//	                                        modules/…/<v>/refs (a Git location's refs) ─────▶  POST <repository>/git-upload-pack ls-refs
//	v1/modules/…/<v>/archive.<type> ────▶   modules/…/<v>/archive.<type> ────────────────▶  GET codeload.github.com/<o>/<r>/tar.gz/<ref>,
//	                                                                                         GET <the archive>, or
//	                                                                                         POST <repository>/git-upload-pack fetch
//
// The download answer is stored as {"location": "<the upstream's location>"}, whether the upstream sent the header X-Terraform-Get
// (registry.terraform.io, 204) or a JSON body (registry.opentofu.org, 200); a relative location is resolved against the upstream's
// download URL, as the clients resolve it.

// fileLocation is the last segment of a version's stored download answer.
const fileLocation = "location"

// LocationPath is the stored download answer of a module version of a remote.
func LocationPath(pkg, ver string) string {
	return dirModules + "/" + pkg + "/" + ver + "/" + fileLocation
}

// fileRefs is the last segment of the refs of a version's Git location.
const fileRefs = "refs"

// RefsPath is the stored refs document of a module version whose location is a Git repository (Q-TF-102): the refs the location's ref
// may name, as the repository's ls-refs answered.
func RefsPath(pkg, ver string) string {
	return dirModules + "/" + pkg + "/" + ver + "/" + fileRefs
}

// Bounds of the module documents of an upstream: a download answer names one address.
const (
	maxLocationDocument = 64 << 10
	maxLocationLength   = 4 << 10
)

// locationDocument is a stored download answer, and the JSON body registry.opentofu.org answers with.
type locationDocument struct {
	Location string `json:"location"`
}

// moduleUpstreamURL is the upstream's address of a stored module path: below the modules.v1 base of the upstream's discovery document.
// ok is false for a path that is no module path. The archive's address is the URL map's, which the download answer filled
// (PrepareFill); the one built here is the default the map replaces and is never asked.
func moduleUpstreamURL(rc formats.RemoteContext, p formats.Path) (*url.URL, bool, error) {
	s, ok := ParsePath(p.Path)
	if !ok {
		return nil, false, nil
	}
	d, err := discoveryOf(rc)
	if err != nil {
		return nil, true, err
	}
	if d.modules == nil {
		return nil, true, notFound("The upstream serves no modules: its service discovery document names no modules.v1.")
	}
	m, _ := SplitPackage(s.Package)
	switch {
	case s.Document == fileVersions:
		u, err := upstreamurl.Join(d.modules, m.Namespace, m.Name, m.System, fileVersions)
		return u, true, err
	case s.Document == fileLocation:
		u, err := upstreamurl.Join(d.modules, m.Namespace, m.Name, m.System, s.Version, fileDownload)
		return u, true, err
	case s.Archive != "":
		u, err := upstreamurl.Join(d.modules, m.Namespace, m.Name, m.System, s.Version, archiveFile(s.Archive))
		return u, true, err
	}
	return nil, true, notFound("The upstream of this repository serves no such path.")
}

// isModuleDocument reports whether p is a stored document of a remote's module: the version list, a download answer or a Git location's
// refs.
func isModuleDocument(p formats.Path) bool {
	s, ok := ParsePath(p.Path)
	return ok && (s.Document == fileVersions || s.Document == fileLocation || s.Document == fileRefs)
}

// isModuleRefs reports whether p is a stored refs document.
func isModuleRefs(p formats.Path) bool {
	s, ok := ParsePath(p.Path)
	return ok && s.Document == fileRefs
}

// isModuleLocation reports whether p is a stored download answer.
func isModuleLocation(p formats.Path) bool {
	s, ok := ParsePath(p.Path)
	return ok && s.Document == fileLocation
}

// isRemoteModuleArchive reports whether p is the archive a remote stores of a module version: archive.tar.gz, or archive.zip of an HTTPS
// location that names a zip archive.
func isRemoteModuleArchive(p formats.Path) bool {
	s, ok := ParsePath(p.Path)
	return ok && s.Archive != ""
}

// acceptLocation turns the upstream's download answer into the stored document {"location": …} before a byte is stored (R-TF-017):
// the header X-Terraform-Get, or the JSON body's location, resolved against the URL of the request. An answer that names no location is
// refused with 502, and nothing is stored.
func acceptLocation(resp *http.Response) error {
	var base *url.URL
	if resp.Request != nil {
		base = resp.Request.URL
	}
	raw := strings.TrimSpace(resp.Header.Get("X-Terraform-Get"))
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxLocationDocument+1))
	_ = resp.Body.Close()
	if err != nil {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's download answer could not be read.", errs.WithCause(err))
	}
	if raw == "" {
		var d locationDocument
		if len(body) > maxLocationDocument || json.Unmarshal(body, &d) != nil {
			return upstreamBroken("a module's download answer (204 with X-Terraform-Get, or 200 with a JSON location)")
		}
		raw = strings.TrimSpace(d.Location)
	}
	loc, err := resolveLocation(raw, base)
	if err != nil {
		return err
	}
	doc, err := json.Marshal(locationDocument{Location: loc})
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	resp.Body = io.NopCloser(bytes.NewReader(doc))
	resp.ContentLength = int64(len(doc))
	resp.Header.Set("Content-Length", strconv.Itoa(len(doc)))
	resp.Header.Set("Content-Type", "application/json")
	resp.Header.Del("Content-Encoding")
	return nil
}

// resolveLocation checks a location and resolves one that starts with "/", "./" or "../" against the download URL, as Terraform's and
// OpenTofu's registry clients do; every other location is kept as the upstream wrote it.
func resolveLocation(raw string, base *url.URL) (string, error) {
	switch {
	case raw == "":
		return "", upstreamBroken("a module's download answer that names a location")
	case len(raw) > maxLocationLength:
		return "", upstreamBroken("a module location of at most 4 KiB")
	case hasControl(raw):
		return "", upstreamBroken("a module location without control characters")
	}
	if base != nil && (strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../")) {
		ref, err := url.Parse(raw)
		if err != nil {
			return "", upstreamBroken("a module location that is a URL")
		}
		return base.ResolveReference(ref).String(), nil
	}
	return raw, nil
}

// parseLocation reads a stored download answer.
func parseLocation(doc []byte) (string, error) {
	var d locationDocument
	if len(doc) > maxLocationDocument || json.Unmarshal(doc, &d) != nil || d.Location == "" || len(d.Location) > maxLocationLength {
		return "", upstreamBroken("a module's download answer that names a location")
	}
	return d.Location, nil
}

// moduleVersionsJSON is the module protocol's version list.
type moduleVersionsJSON struct {
	Modules []struct {
		Versions []struct {
			Version string `json:"version"`
		} `json:"versions"`
	} `json:"modules"`
}

// parseModuleVersions reads the upstream's GET v1/modules/<ns>/<name>/<system>/versions: the versions of its first module. A version
// outside the grammar of R-TF-003 is left out, as Quader could neither store nor serve it; each version once.
func parseModuleVersions(doc []byte) ([]string, error) {
	var d moduleVersionsJSON
	if len(doc) > maxUpstreamDocument || json.Unmarshal(doc, &d) != nil || d.Modules == nil {
		return nil, upstreamBroken(`a module's version list ({"modules":[{"versions":[…]}]})`)
	}
	var out []string
	if len(d.Modules) == 0 {
		return out, nil
	}
	for _, v := range d.Modules[0].Versions {
		ver := strings.TrimPrefix(v.Version, "v")
		if version.Valid(ver) && !slices.Contains(out, ver) {
			out = append(out, ver)
		}
	}
	return out, nil
}

// prepareModule checks a module document of the upstream before it is stored (R-TF-017): a version list must be one, a download answer
// one location, a refs document the refs of a Git repository. A download answer whose location Quader fetches records the address of
// the version's archive in the URL map (R-REPO-043), and of its refs for a Git location; the requests are built from the stored
// location (moduleSourceRequest), so the map records where each came from.
func prepareModule(p formats.Path, doc []byte) (formats.Prepared, error) {
	s, _ := ParsePath(p.Path)
	switch s.Document {
	case fileVersions:
		_, err := parseModuleVersions(doc)
		return formats.Prepared{}, err
	case fileRefs:
		_, err := parseRefsDocument(doc)
		return formats.Prepared{}, err
	}
	loc, err := parseLocation(doc)
	if err != nil {
		return formats.Prepared{}, err
	}
	src := parseModuleSource(loc)
	archive := formats.Path{Path: ArchivePath(s.Package, s.Version, src.Archive)}
	switch src.Kind {
	case sourceGitHub:
		return formats.Prepared{Mappings: []formats.URLMapping{{Path: archive, Upstream: src.GitHub.CodeloadURL()}}}, nil
	case sourceArchive:
		return formats.Prepared{Mappings: []formats.URLMapping{{Path: archive, Upstream: src.URL}}}, nil
	case sourceGit:
		pack := gitUploadPack(src.URL)
		return formats.Prepared{Mappings: []formats.URLMapping{
			{Path: archive, Upstream: pack}, {Path: formats.Path{Path: RefsPath(s.Package, s.Version)}, Upstream: pack},
		}}, nil
	}
	return formats.Prepared{}, nil
}

// gitUploadPack is the address of a Git repository's upload-pack service over smart HTTP.
func gitUploadPack(repo string) string {
	return strings.TrimSuffix(repo, "/") + "/git-upload-pack"
}

// sourceRefused is the refusal of a module version whose location Quader does not fetch (Q-TF-100): 502
// terraform_module_source_refused, the location's form and why in the detail. The location is never handed to the client.
func sourceRefusedError(m Module, ver string, src moduleSource) error {
	return errs.E(errs.UpstreamFailed, errs.CodeTerraformModuleSourceRefused,
		"Quader cannot serve "+m.Display()+" "+ver+": "+src.Reason+" A client installs a module of a remote only from an archive Quader stores.")
}

// moduleSourceOf reads a version's stored download answer through the engine and what its location names.
func moduleSourceOf(ctx context.Context, h formats.Host, rq *formats.Request, pkg, ver string) (moduleSource, error) {
	raw, err := remoteDocument(ctx, h, rq, LocationPath(pkg, ver))
	if err != nil {
		return moduleSource{}, err
	}
	loc, err := parseLocation(raw)
	if err != nil {
		return moduleSource{}, err
	}
	return parseModuleSource(loc), nil
}

// moduleBeforeArtifact is the gate of a remote's module archive (R-TF-017, H-2965): a stored archive is served as it is; for any other
// the version's download answer is read through the engine. A location Quader does not fetch refuses the archive
// (terraform_module_source_refused), one stored as the other archive type has none of this name (404), a Git location's ref is resolved
// first through the refs document, and an archive whose location gives checksum=sha256:<hex> is held to that digest. No other location
// announces a digest of a module, so none binds the fetch.
func moduleBeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	s, _ := ParsePath(p.Path)
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	m, _ := SplitPackage(s.Package)
	src, err := moduleSourceOf(ctx, h, rq, s.Package, s.Version)
	switch {
	case err != nil:
		return formats.Digests{}, err
	case src.Kind == sourceRefused:
		return formats.Digests{}, sourceRefusedError(m, s.Version, src)
	case src.Archive != s.Archive:
		return formats.Digests{}, notFound("This repository stores " + m.Display() + " " + s.Version + " as " + archiveFile(src.Archive) + ".")
	case src.Kind == sourceGit:
		if _, err := gitCommitOf(ctx, h, rq, s.Package, s.Version, src); err != nil {
			return formats.Digests{}, err
		}
	}
	return formats.Digests{SHA256: src.SHA256}, nil
}

// gitCommitOf is the commit a Git location's ref names: a full object id as it is, else read from the version's refs document through
// the engine. A ref that names nothing is the upstream's broken location, 502.
func gitCommitOf(ctx context.Context, h formats.Host, rq *formats.Request, pkg, ver string, src moduleSource) (string, error) {
	if oid, _, ok := resolveRef(refsDocument{}, src.Ref); ok {
		return oid, nil
	}
	raw, err := remoteDocument(ctx, h, rq, RefsPath(pkg, ver))
	if err != nil {
		return "", err
	}
	d, err := parseRefsDocument(raw)
	if err != nil {
		return "", err
	}
	oid, _, ok := resolveRef(d, src.Ref)
	if !ok {
		return "", errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The Git repository "+quoteLocation(src.URL)+" has no tag or branch "+
			strconv.Quote(src.Ref)+", which the upstream's location of "+pkg+" "+ver+" names.")
	}
	return oid, nil
}

// moduleSourceRequest builds the upstream request of a Git location's refs and of a version's archive from the version's stored download
// answer (Q-TF-100): GET of codeload's archive or of an HTTPS archive, the ls-refs or the fetch of a Git repository. The answer was stored
// by the request that reached the gate (moduleBeforeArtifact), so it is read from the store, as is the refs document of a Git location.
func moduleSourceRequest(ctx context.Context, rc formats.RemoteContext, s Stored) (*http.Request, error) {
	st, err := portOf(rc.Data)
	if err != nil {
		return nil, err
	}
	if rc.Repo == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "terraform: a module's source was requested without its repository")
	}
	doc, found, err := st.StoredDocument(ctx, rc.Repo.NumericID(), LocationPath(s.Package, s.Version), maxLocationDocument)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The download answer of "+s.Package+" "+s.Version+" is not stored; ask for the download again.")
	}
	loc, err := parseLocation(doc)
	if err != nil {
		return nil, err
	}
	src := parseModuleSource(loc)
	m, _ := SplitPackage(s.Package)
	switch {
	case src.Kind == sourceRefused:
		return nil, sourceRefusedError(m, s.Version, src)
	case s.Document == fileRefs && src.Kind == sourceGit:
		return gitRequest(ctx, src.URL, lsRefsRequest(src.Ref))
	case s.Document != "" || src.Archive != s.Archive:
		return nil, notFound("The upstream of this repository serves no such path.")
	case src.Kind == sourceGitHub:
		return getRequest(ctx, src.GitHub.CodeloadURL())
	case src.Kind == sourceArchive:
		return getRequest(ctx, src.URL)
	}
	oid, _, ok := resolveRef(refsDocument{}, src.Ref)
	if !ok {
		raw, found, err := st.StoredDocument(ctx, rc.Repo.NumericID(), RefsPath(s.Package, s.Version), maxUpstreamDocument)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The refs of "+s.Package+" "+s.Version+" are not stored; ask for the archive again.")
		}
		d, err := parseRefsDocument(raw)
		if err != nil {
			return nil, err
		}
		if oid, _, ok = resolveRef(d, src.Ref); !ok {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The Git repository has no tag or branch "+strconv.Quote(src.Ref)+".")
		}
	}
	return gitRequest(ctx, src.URL, fetchRequest(oid))
}

func getRequest(ctx context.Context, u string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// gitRequest is a POST of a protocol version 2 command to a repository's upload-pack service.
func gitRequest(ctx context.Context, repo string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gitUploadPack(repo), bytes.NewReader(body))
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	req.Header.Set("Git-Protocol", "version=2")
	req.Header.Set("Content-Type", "application/x-git-upload-pack-request")
	req.Header.Set("Accept", "application/x-git-upload-pack-result")
	return req, nil
}

// acceptModuleRefs turns a ls-refs answer into the stored refs document before a byte is stored.
func acceptModuleRefs(resp *http.Response) error {
	doc, err := acceptRefs(resp.Body)
	if err != nil {
		return gitFailure(err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(doc))
	resp.ContentLength = int64(len(doc))
	resp.Header.Set("Content-Length", strconv.Itoa(len(doc)))
	resp.Header.Set("Content-Type", "application/json")
	resp.Header.Del("Content-Encoding")
	return nil
}

// acceptModuleArchive puts the reader of a module archive's source around the answer (Q-TF-100), told by the request that was sent
// first (a redirect does not change it): a POST of a Git repository's fetch becomes the archive of its commit's tree, an answer of
// codeload.github.com is rewritten without its top directory, and an HTTPS archive is stored as it came, checked by the fill's
// inspection.
func acceptModuleArchive(p formats.Path, resp *http.Response) error {
	first := resp.Request
	for first != nil && first.Response != nil && first.Response.Request != nil {
		first = first.Response.Request
	}
	switch {
	case first != nil && first.Method == http.MethodPost:
		return acceptGitPack(p, first, resp)
	case first != nil && strings.EqualFold(first.URL.Hostname(), codeloadHost):
		acceptGitHubArchive(p, resp)
	}
	return nil
}

// remoteModuleArchive is what InspectFill hands the commit of a fetched module archive.
type remoteModuleArchive struct {
	module  Module
	version string
	// archive is the stored archive's type, ArchiveTarGz or ArchiveZip.
	archive string
	doc     moduledoc.Module
}

// inspectRemoteModule checks a stored archive of a remote's module as an uploaded one is checked (R-TF-004: every entry a regular file
// or a directory with a relative name inside the archive, the format's bounds), of the type its path names. The archive is the whole tree
// the location names (GitHub's without its top directory, an HTTPS archive as served, a Git commit's tree), so no configuration file is
// required at its root: the module's root is the subdirectory of the version's download answer, the archive's root without one. What the
// module documents is read at that root (R-TF-022, Q-TF-89), and the root is recorded on the archive (rows.PropertySubdirectory,
// Q-TF-99). A refusal is 502 naming the rule, and nothing is stored.
func inspectRemoteModule(ctx context.Context, rc formats.RemoteContext, sp formats.Spooled, l formats.Limits, p formats.Path) (*formats.Inspection, error) {
	s, _ := ParsePath(p.Path)
	m, _ := SplitPackage(s.Package)
	root, known, err := remoteModuleRoot(ctx, rc, s.Package, s.Version)
	if err != nil {
		return nil, err
	}
	actx, cancel := l.Context(ctx)
	defer cancel()
	a := &remoteModuleArchive{module: m, version: s.Version, archive: s.Archive}
	if err := readRemoteArchive(actx, sp, l, s.Archive, root, known, a); err != nil {
		return nil, refusedArchive(p, err)
	}
	props := properties(m, s.Archive)
	if known {
		props[rows.PropertySubdirectory] = root
	}
	return &formats.Inspection{Package: s.Package, Version: s.Version, Properties: props, Payload: a}, nil
}

// readRemoteArchive reads a stored archive of the type typ by its first bytes and keeps what the module at root documents in a, when the
// root is known.
func readRemoteArchive(ctx context.Context, sp formats.Spooled, l formats.Limits, typ, root string, known bool, a *remoteModuleArchive) error {
	rd, err := sp.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rd.Close() }()
	head := make([]byte, len(magicZip))
	n, _ := io.ReadFull(rd, head)
	head = head[:n]
	switch {
	case typ == ArchiveZip && bytes.HasPrefix(head, []byte(magicZip)):
		ra, err := sp.ReaderAt()
		if err != nil {
			return err
		}
		z, err := untrusted.NewZip(ctx, ra, sp.Size(), l)
		if err != nil {
			return err
		}
		if _, _, err := zipNames(ctx, ra, sp.Size(), l); err != nil {
			return err
		}
		if known {
			if doc, err := moduledoc.FromZipReader(z, root); err == nil {
				a.doc = doc
			}
		}
		return nil
	case typ == ArchiveTarGz && bytes.HasPrefix(head, []byte(magicGzip)):
		var doc *moduledoc.Collector
		if known {
			doc = moduledoc.NewCollector(root)
		}
		// An archive `git archive` wrote (a forge's archive of a tag) starts with a PAX global header that names the commit; go-getter
		// passes it over when it unpacks (decompress_tar.go of v1.8.10), so it is no entry of the module here either (Q-TF-65).
		if _, err := tarNames(ctx, io.MultiReader(bytes.NewReader(head), rd), l, doc, untrusted.GlobalHeaders()); err != nil {
			return err
		}
		if doc != nil {
			a.doc = doc.Module()
		}
		return nil
	}
	return invalidArchive("The archive is not the " + typ + " archive its location names: it does not start as one.")
}

// remoteModuleRoot is the module's root in the stored archive of a remote's module version (Q-TF-89): the subdirectory of the location in
// the version's stored download answer, "" for none. The engine reads that answer before it fetches the archive (moduleBeforeArtifact asks
// the upstream when none is stored), so it is there when the archive is checked. known is false when it is not (gone meanwhile): the
// version is then stored without a README rather than with the archive root's.
func remoteModuleRoot(ctx context.Context, rc formats.RemoteContext, pkg, ver string) (root string, known bool, err error) {
	st, err := portOf(rc.Data)
	if err != nil || rc.Repo == nil {
		return "", false, err
	}
	doc, found, err := st.StoredDocument(ctx, rc.Repo.NumericID(), LocationPath(pkg, ver), maxLocationDocument)
	if err != nil || !found {
		return "", false, err
	}
	loc, err := parseLocation(doc)
	if err != nil {
		return "", false, nil //nolint:nilerr // an answer that names no location stores the version without a README, it fails no fill
	}
	src := parseModuleSource(loc)
	return src.Dir, src.Kind != sourceRefused, nil
}
