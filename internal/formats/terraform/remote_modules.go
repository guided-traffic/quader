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
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The modules of a remote (R-TF-017, Q-TF-12): a remote answers the module registry protocol of R-TF-005 for its upstream's modules,
// on a host bound to it as a local repository does. The upstream's documents are stored and revalidated by the remote engine below the
// module's folder; the archive of a version whose location is a GitHub source is its content, fetched once from codeload.github.com and
// stored without GitHub's top directory (module_repack.go): the whole repository also for a location with a subdirectory, which the
// download answer names as "//<dir>" (Q-TF-60), so a module's "../" sources inside the repository resolve as they do without Quader.
//
//	client                                  Quader (remote)                                 upstream
//	v1/modules/…/versions        ───────▶   modules/…/versions  ─────────────────────────▶  GET <modules.v1>…/versions
//	v1/modules/…/<v>/download    ───────▶   modules/…/<v>/location (the download answer) ─▶  GET <modules.v1>…/<v>/download
//	                                        204, X-Terraform-Get: Quader's archive[//<dir>]?grant, or the upstream's location unchanged
//	v1/modules/…/<v>/archive.tar.gz ────▶   modules/…/<v>/archive.tar.gz ────────────────▶  GET https://codeload.github.com/<o>/<r>/tar.gz/<ref>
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

// isModuleDocument reports whether p is a stored document of a remote's module: the version list or a download answer.
func isModuleDocument(p formats.Path) bool {
	s, ok := ParsePath(p.Path)
	return ok && (s.Document == fileVersions || s.Document == fileLocation)
}

// isModuleLocation reports whether p is a stored download answer.
func isModuleLocation(p formats.Path) bool {
	s, ok := ParsePath(p.Path)
	return ok && s.Document == fileLocation
}

// isRemoteModuleArchive reports whether p is the archive a remote stores of a module version: the gzip-compressed tar archive of a
// GitHub source.
func isRemoteModuleArchive(p formats.Path) bool {
	s, ok := ParsePath(p.Path)
	return ok && s.Archive == ArchiveTarGz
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
// one location. A GitHub location, with or without a subdirectory, maps the version's archive to its codeload address in the URL map
// (R-REPO-043), from where the engine fetches it once.
func prepareModule(p formats.Path, doc []byte) (formats.Prepared, error) {
	s, _ := ParsePath(p.Path)
	if s.Document == fileVersions {
		_, err := parseModuleVersions(doc)
		return formats.Prepared{}, err
	}
	loc, err := parseLocation(doc)
	if err != nil {
		return formats.Prepared{}, err
	}
	g, ok := parseGitHubLocation(loc)
	if !ok {
		return formats.Prepared{}, nil
	}
	return formats.Prepared{Mappings: []formats.URLMapping{
		{Path: formats.Path{Path: ArchivePath(s.Package, s.Version, ArchiveTarGz)}, Upstream: g.CodeloadURL()},
	}}, nil
}

// moduleBeforeArtifact is the gate of a remote's module archive (R-TF-017, H-2965): a stored archive is served as it is; for any other
// the version's download answer is read through the engine, which records the archive's codeload address, and a location that is no
// GitHub source has no archive in Quader (404): the client fetches it from where the download answer names it. Nothing announces a
// digest of a module, so none binds the fetch.
func moduleBeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	s, _ := ParsePath(p.Path)
	if s.Archive != ArchiveTarGz {
		return formats.Digests{}, notFound("A remote stores a module's archive as archive.tar.gz only.")
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	raw, err := remoteDocument(ctx, h, rq, LocationPath(s.Package, s.Version))
	if err != nil {
		return formats.Digests{}, err
	}
	loc, err := parseLocation(raw)
	if err != nil {
		return formats.Digests{}, err
	}
	if _, ok := parseGitHubLocation(loc); !ok {
		return formats.Digests{}, notFound("The upstream names a location outside GitHub for " + s.Package + " " + s.Version +
			"; the client fetches it from there, and this repository holds no archive of it.")
	}
	return formats.Digests{}, nil
}

// remoteModuleArchive is what InspectFill hands the commit of a fetched module archive.
type remoteModuleArchive struct {
	module  Module
	version string
	doc     moduledoc.Module
}

// inspectRemoteModule checks a stored archive of a remote's module as an uploaded one is checked (R-TF-004: every entry a regular file
// or a directory with a relative name inside the archive, the format's bounds). The archive is the rewrite of the upstream's
// (acceptGitHubArchive), whose top directory is gone, so no configuration file is required at its root: the archive is the whole
// repository, and the module's root is the subdirectory the version's download answer names, the repository's root without one. What
// the module documents is read at that root (R-TF-022, Q-TF-89), and the root is recorded on the archive (rows.PropertySubdirectory,
// Q-TF-99). A refusal is 502 naming the rule, and nothing is stored.
func inspectRemoteModule(ctx context.Context, rc formats.RemoteContext, sp formats.Spooled, l formats.Limits, p formats.Path) (*formats.Inspection, error) {
	s, _ := ParsePath(p.Path)
	m, _ := SplitPackage(s.Package)
	root, known, err := remoteModuleRoot(ctx, rc, s.Package, s.Version)
	if err != nil {
		return nil, err
	}
	rd, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rd.Close() }()
	actx, cancel := l.Context(ctx)
	defer cancel()
	var doc *moduledoc.Collector
	if known {
		doc = moduledoc.NewCollector(root)
	}
	if _, err := tarNames(actx, rd, l, doc); err != nil {
		return nil, refusedArchive(p, err)
	}
	a := &remoteModuleArchive{module: m, version: s.Version}
	props := properties(m, ArchiveTarGz)
	if doc != nil {
		a.doc = doc.Module()
		props[rows.PropertySubdirectory] = root
	}
	return &formats.Inspection{Package: s.Package, Version: s.Version, Properties: props, Payload: a}, nil
}

// remoteModuleRoot is the module's root in the stored archive of a remote's module version (Q-TF-89): the subdirectory of the GitHub
// location in the version's stored download answer, "" for none. The engine reads that answer before it fetches the archive
// (moduleBeforeArtifact asks the upstream when none is stored), so it is there when the archive is checked. known is false when it is
// not (gone meanwhile, or no GitHub location): the version is then stored without a README rather than with the repository's.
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
	g, ok := parseGitHubLocation(loc)
	return g.Dir, ok, nil
}
