package terraform

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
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
	// Credentials is true when the upstream's location carried a credential of its own, which the stored answer leaves out (Q-TF-108):
	// a fetch of the version's source reads the upstream's answer again.
	Credentials bool `json:"credentials,omitempty"`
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
	stripped, had := stripLocationSecrets(loc)
	doc, err := json.Marshal(locationDocument{Location: stripped, Credentials: had})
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

// parseLocation reads a stored download answer: the location without its credentials, and whether it had any (Q-TF-108).
func parseLocation(doc []byte) (string, bool, error) {
	var d locationDocument
	if len(doc) > maxLocationDocument || json.Unmarshal(doc, &d) != nil || d.Location == "" || len(d.Location) > maxLocationLength {
		return "", false, upstreamBroken("a module's download answer that names a location")
	}
	return d.Location, d.Credentials, nil
}

// parseModuleVersions reads the upstream's GET v1/modules/<ns>/<name>/<system>/versions: the versions of its first module. A version
// outside the grammar of R-TF-003 is left out, as Quader could neither store nor serve it; each version once.
func parseModuleVersions(doc []byte) ([]string, error) {
	entries, listed, err := readModuleVersions(doc)
	if err != nil || !listed {
		return nil, documentRefused("a module's version list", `{"modules":[{"versions":[…]}]}`, err)
	}
	out := make([]string, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, v := range entries {
		ver := strings.TrimPrefix(v, "v")
		if version.Valid(ver) && !seen[ver] {
			seen[ver] = true
			out = append(out, ver)
		}
	}
	return out, nil
}

// prepareModule checks a module document of the upstream before it is stored (R-TF-017): a version list must be one, a download answer
// one location, a refs document the refs of a Git repository. A download answer whose location Quader fetches records the address of
// the version's archive in the URL map (R-REPO-043), and of its refs for a Git location; the requests are built from the stored
// location (moduleSourceRequest), so the map records where each came from.
func prepareModule(ctx context.Context, p formats.Path, doc []byte) (formats.Prepared, error) {
	s, _ := ParsePath(p.Path)
	switch s.Document {
	case fileVersions:
		vs, err := parseModuleVersions(doc)
		if err != nil {
			return formats.Prepared{}, err
		}
		return formats.Prepared{Data: listedVersions{pkg: s.Package, versions: vs}}, workmem.Hold(ctx, workmem.Texts(vs))
	case fileRefs:
		_, err := parseRefsDocument(doc)
		return formats.Prepared{}, err
	}
	loc, secret, err := parseLocation(doc)
	if err != nil {
		return formats.Prepared{}, err
	}
	src := parseModuleSource(loc)
	archive, refs := formats.Path{Path: ArchivePath(s.Package, s.Version, src.Archive)}, formats.Path{Path: RefsPath(s.Package, s.Version)}
	if src.Kind != sourceRefused && (secret || src.Secret.Query || src.Kind == sourceSSH) {
		// The address that is fetched carries the location's credential, which the URL map never records, or is an SSH address, which is no
		// URL of the map: the request is built from the location (moduleSourceRequest), and no address of an earlier one replaces its.
		return formats.Prepared{Mappings: []formats.URLMapping{{Path: archive}, {Path: refs}}}, nil
	}
	switch src.Kind {
	case sourceGitHub:
		return formats.Prepared{Mappings: []formats.URLMapping{{Path: archive, Upstream: src.GitHub.CodeloadURL()}}}, nil
	case sourceArchive, sourceS3, sourceGCS, sourceHg:
		return formats.Prepared{Mappings: []formats.URLMapping{{Path: archive, Upstream: src.URL}}}, nil
	case sourceGit:
		pack := gitUploadPack(src.URL)
		return formats.Prepared{Mappings: []formats.URLMapping{
			{Path: archive, Upstream: pack}, {Path: refs, Upstream: pack},
		}}, nil
	}
	return formats.Prepared{}, nil // a location Quader does not fetch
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

// backgroundLocationAge is how old a stored location may be from which a fill without a client's archive request begins (Q-TF-15410).
const backgroundLocationAge = time.Minute

// storedLocationOf reads a version's stored download answer through the engine. A fill without a client's archive request cannot ask again
// after the location refused it (movedLocation), so it takes one the upstream gave or confirmed within the last minute.
func storedLocationOf(ctx context.Context, h formats.Host, rq *formats.Request, pkg, ver string) (loc string, secret bool, err error) {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: LocationPath(pkg, ver)}, "")
	raw, err := sourceDocument(ctx, h, rq, LocationPath(pkg, ver), doc, err)
	if err != nil {
		return "", false, err
	}
	loc, secret, err = parseLocation(raw)
	if err != nil || secret || rq.CacheView || hasPlace(ctx) {
		return loc, secret, err
	}
	doc, err = h.Remote().MetadataSince(ctx, rq, formats.Path{Path: LocationPath(pkg, ver)}, "", time.Now().Add(-backgroundLocationAge))
	if raw, err = sourceDocument(ctx, h, rq, LocationPath(pkg, ver), doc, err); err != nil {
		return "", false, err
	}
	return parseLocation(raw)
}

// sourceDocument is the body of a document the upstream request of a module's source reads from the store (moduleSourceRequest). One the
// object store did not take, and of which it holds no earlier copy, is refused as not stored: the request could not be built from it.
func sourceDocument(ctx context.Context, h formats.Host, rq *formats.Request, path string, doc *formats.RemoteDocument, err error) ([]byte, error) {
	raw, err := documentBytes(ctx, doc, err)
	if err != nil || doc.RowsMissing() == nil {
		return raw, err
	}
	st, err := hostPort(h)
	if err != nil {
		return nil, err
	}
	if _, found, err := st.StoredDocument(ctx, rq.RepoRef().ID, path, maxUpstreamDocument); err != nil || !found {
		return nil, cmp.Or(err, doc.RowsMissing())
	}
	return raw, nil
}

// moduleSourceOf reads a version's stored download answer through the engine and what its location names. A location that carried a
// credential of its own is read again from the upstream, outside the cache, and handed to the fetch that follows on this replica
// (Q-TF-108), on the request's context or, for a fill without a client's archive request, in the data port until the fill ends: the
// credential is never stored. A replica without room for it does not start the fill.
func moduleSourceOf(ctx context.Context, h formats.Host, rq *formats.Request, pkg, ver string) (moduleSource, error) {
	loc, secret, err := storedLocationOf(ctx, h, rq, pkg, ver)
	if err != nil {
		return moduleSource{}, err
	}
	if !secret || rq.CacheView {
		noteStoredLocation(ctx, pkg, ver, loc)
		return parseModuleSource(loc), nil
	}
	if full, ok := heldLocation(ctx, pkg, ver); ok {
		return parseUpstreamSource(full, upstreamOf(rq)), nil
	}
	full, err := freshLocation(ctx, h, rq, pkg, ver)
	if err != nil {
		return moduleSource{}, err
	}
	if hasPlace(ctx) {
		holdLocation(ctx, pkg, ver, full)
		return parseUpstreamSource(full, upstreamOf(rq)), nil
	}
	st, err := hostPort(h)
	if err != nil {
		return moduleSource{}, err
	}
	if !st.HoldLocation(ctx, rq.RepoRef().ID, pkg, ver, full) {
		return moduleSource{}, locationRoomless("This replica holds as many locations of modules with a credential as it may; the download of " +
			pkg + " " + ver + " waits for room.")
	}
	return parseUpstreamSource(full, upstreamOf(rq)), nil
}

// locationRoomless is the refusal of a download whose location with a credential this replica does not hold: Quader's own, never the
// upstream's. A download without a client waits after it and begins with its gate (formathost, internal/proxy).
func locationRoomless(detail string) error {
	return errs.E(errs.Unavailable, errs.CodeServerBusy, detail, errs.WithRetryAfter(time.Second))
}

// upstreamOf is the address of the request's remote, nil for none.
func upstreamOf(rq *formats.Request) *url.URL {
	s, ok := rq.Repo.Remote()
	if !ok {
		return nil
	}
	u, err := url.Parse(s.URL)
	if err != nil {
		return nil
	}
	return u
}

// addressedDiscovery reads the service discovery document of the remote's upstream. A stored copy of another address of the repository
// names none of this one's (Q-REPO-206370).
func addressedDiscovery(ctx context.Context, h formats.Host, rq *formats.Request) ([]byte, error) {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: UpstreamDiscoveryPath}, "")
	if err != nil {
		return nil, err
	}
	if doc.OfAnotherAddress {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The service discovery document of the upstream could not be read from the address the repository has now; a later attempt may succeed.")
	}
	return documentBytes(ctx, doc, nil)
}

// freshLocation asks the upstream for a version's download answer again, outside the cache: the location with the credential the
// stored answer leaves out (Q-TF-108). The answer is read as acceptLocation reads it and never stored.
func freshLocation(ctx context.Context, h formats.Host, rq *formats.Request, pkg, ver string) (string, error) {
	doc, err := addressedDiscovery(ctx, h, rq)
	if err != nil {
		return "", err
	}
	up := upstreamOf(rq)
	if up == nil {
		up = &url.URL{Scheme: "https", Host: "upstream.invalid"}
	}
	d, err := parseUpstreamDiscovery(doc, up)
	if err != nil {
		return "", err
	}
	if d.modules == nil {
		return "", notFound("The upstream serves no modules: its service discovery document names no modules.v1.")
	}
	m, _ := SplitPackage(pkg)
	u, err := upstreamurl.Join(d.modules, m.Namespace, m.Name, m.System, ver, fileDownload)
	if err != nil {
		return "", err
	}
	resp, err := h.Remote().Exchange(ctx, rq, formats.Exchange{Method: http.MethodGet, Base: u})
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return "", errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered "+strconv.Itoa(resp.StatusCode)+
			" when Quader asked again for the download answer of "+m.Display()+" "+ver+", whose location carries a credential.")
	}
	raw := strings.TrimSpace(resp.Header.Get("X-Terraform-Get"))
	if raw == "" {
		var ld locationDocument
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxLocationDocument+1))
		if len(body) > maxLocationDocument || json.Unmarshal(body, &ld) != nil {
			return "", upstreamBroken("a module's download answer (204 with X-Terraform-Get, or 200 with a JSON location)")
		}
		raw = strings.TrimSpace(ld.Location)
	}
	return resolveLocation(raw, u)
}

// movedLocation asks the upstream for a version's download answer once more, after the location the request read from the store refused
// the fetch with 401 or 403, and reports whether the answer names another one (Q-TF-15410): an upstream may name an address that works
// for a shorter time than the remote's metadata period. A location whose credential the request read again is as new as it can be, and an
// SSH address carries no access that ends: neither is asked for again. An answer the upstream gave since the request began, as another
// request's, is not asked for a second time.
func movedLocation(ctx context.Context, rq *formats.Request, pkg, ver string, since time.Time) bool {
	was, ok := notedLocation(ctx, pkg, ver)
	if !ok || parseModuleSource(was).Kind == sourceSSH {
		return false
	}
	doc, err := rq.Host.Remote().MetadataSince(ctx, rq, formats.Path{Path: LocationPath(pkg, ver)}, "", since)
	if err != nil || doc.Status.Negative {
		return false
	}
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return false
	}
	now, secret, err := parseLocation(raw)
	return err == nil && (secret || now != was)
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
	case src.Kind == sourceGit || src.Kind == sourceSSH:
		if _, err := gitCommitOf(ctx, h, rq, s.Package, s.Version, src); err != nil {
			return formats.Digests{}, err
		}
	case src.Packed != "":
		// A transcoded archive is stored as other bytes than it is fetched: its checksum binds the fetched bytes (acceptModuleArchive).
		return formats.Digests{}, nil
	}
	return formats.Digests{SHA256: src.SHA256}, nil
}

// gitCommitOf is the commit a Git location's ref names: a full object id as it is, else read from the version's refs document through
// the engine. A ref that names nothing is the upstream's broken location, 502.
func gitCommitOf(ctx context.Context, h formats.Host, rq *formats.Request, pkg, ver string, src moduleSource) (string, error) {
	if oid, _, ok := resolveRef(refsDocument{}, src.Ref); ok {
		return oid, nil
	}
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: RefsPath(pkg, ver)}, "")
	raw, err := sourceDocument(ctx, h, rq, RefsPath(pkg, ver), doc, err)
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
// answer (Q-TF-100): GET of codeload's archive, of an HTTP archive, of an S3 or GCS object or of a Mercurial archive; the ls-refs or the
// fetch of a Git repository over HTTP or SSH. The answer was stored by the request that reached the gate (moduleBeforeArtifact), so it
// is read from the store, as is the refs document of a Git location; a location with a credential is the one the gate of the same
// request read again (Q-TF-108). What the request needs beside itself (HTTP without TLS, the location's credential, the signature of a bucket) goes
// on its context as formats.SourceAccess.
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
	loc, secret, err := parseLocation(doc)
	if err != nil {
		return nil, err
	}
	if secret {
		full, ok := heldLocation(ctx, s.Package, s.Version)
		if !ok && !hasPlace(ctx) {
			full, ok = st.HeldLocation(rc.Repo.NumericID(), s.Package, s.Version)
		}
		if !ok {
			return nil, locationRoomless("The location of " + s.Package + " " + s.Version +
				" carries a credential, which Quader keeps only for the download that read it and holds no more; a new request reads it again.")
		}
		loc = full
	}
	src := parseUpstreamSource(loc, rc.Upstream)
	m, _ := SplitPackage(s.Package)
	switch {
	case src.Kind == sourceRefused:
		return nil, sourceRefusedError(m, s.Version, src)
	case s.Document == fileRefs && (src.Kind == sourceGit || src.Kind == sourceSSH):
		return gitRequest(withAccess(ctx, src), src, lsRefsRequest(src.Ref))
	case s.Document != "" || src.Archive != s.Archive:
		return nil, notFound("The upstream of this repository serves no such path.")
	case src.Kind == sourceGitHub:
		return getRequest(ctx, src.GitHub.CodeloadURL())
	case src.Kind == sourceArchive || src.Kind == sourceS3 || src.Kind == sourceGCS || src.Kind == sourceHg:
		return getRequest(withAccess(ctx, src), src.URL)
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
	return gitRequest(withAccess(ctx, src), src, fetchRequest(oid))
}

// withAccess is ctx with what the request of src needs beside itself, and the note acceptModuleArchive reads back.
func withAccess(ctx context.Context, src moduleSource) context.Context {
	a := formats.SourceAccess{Cleartext: src.Cleartext, Basic: src.Secret.User, SSHKey: src.Secret.SSHKey}
	switch src.Kind {
	case sourceS3:
		a.Sign, a.Region = formats.SignS3, src.Region
		a.AWS = formats.AWSKey{ID: src.Secret.AWS.ID, Secret: src.Secret.AWS.Secret, Token: src.Secret.AWS.Token}
	case sourceGCS:
		a.Sign = formats.SignGCS
	}
	a.Note = packingNote(src)
	return formats.WithSourceAccess(ctx, a)
}

func getRequest(ctx context.Context, u string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// gitRequest is a POST of a protocol version 2 command to a repository's upload-pack service: its smart HTTP address, or for an SSH
// repository its ssh:// address, whose transport runs git-upload-pack and writes the body after the capability advertisement.
func gitRequest(ctx context.Context, src moduleSource, body []byte) (*http.Request, error) {
	addr := src.URL
	if src.Kind != sourceSSH {
		addr = gitUploadPack(src.URL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, bytes.NewReader(body))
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
// first (a redirect does not change it): a POST of a Git repository's fetch, over HTTP or SSH, becomes the archive of its commit's tree;
// an answer of codeload.github.com, and a Mercurial archive, is rewritten without its top directory; a tar.xz or tar.bz2 is transcoded
// into tar.gz (Q-TF-110); any other archive is stored as it came, checked by the fill's inspection.
func acceptModuleArchive(p formats.Path, resp *http.Response) error {
	first := resp.Request
	for first != nil && first.Response != nil && first.Response.Request != nil {
		first = first.Response.Request
	}
	var note packing
	if resp.Request != nil {
		// Every hop of the request shares its context, which carries the request's access with the note (withAccess).
		if a, ok := formats.SourceAccessOf(resp.Request.Context()); ok {
			note = parsePackingNote(a.Note)
		}
	}
	var log *slog.Logger
	var work workmem.Charger
	if resp.Request != nil {
		log, work = observability.LoggerFrom(resp.Request.Context()), workmem.From(resp.Request.Context())
	}
	switch {
	case first != nil && first.Method == http.MethodPost:
		return acceptGitPack(p, first, resp)
	case first != nil && strings.EqualFold(first.URL.Hostname(), codeloadHost):
		acceptGitHubArchive(p, resp)
	case note.packed == packedHg:
		resp.Body = stripTopDirectory(log, work, resp.Body, Format{}.Descriptor().Limits, p, func(name string) bool { return name == hgArchival })
		dropLength(resp)
	case note.packed == packedXz || note.packed == packedBzip2:
		resp.Body = transcodeArchive(log, work, resp.Body, note, Format{}.Descriptor().Limits, p)
		dropLength(resp)
	}
	return nil
}

// hgArchival is the record of its revision a Mercurial archive holds below its top directory (archival.py, ui.archivemeta).
const hgArchival = ".hg_archival.txt"

// dropLength marks an answer whose body a rewrite changes: its announced length, encoding and validator no longer hold.
func dropLength(resp *http.Response) {
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("ETag")
	resp.Header.Set("Content-Type", "application/gzip")
}

// remoteModuleArchive is what InspectFill hands the commit of a fetched module archive.
type remoteModuleArchive struct {
	module  Module
	version string
	// archive is the stored archive's type, ArchiveTarGz or ArchiveZip.
	archive string
	doc     moduledoc.Module
	// unread is the error that ended the read of a zip's documentation before its end; doc holds what was read until then.
	unread error
}

// inspectRemoteModule checks a stored archive of a remote's module as an uploaded one is checked (R-TF-004: every entry a regular file
// or a directory with a relative name inside the archive, the format's bounds; a tar archive may also hold links that stay inside it,
// Q-TF-122), of the type its path names. The archive is the whole tree
// the location names (GitHub's without its top directory, an HTTPS archive as served, a Git commit's tree), so no configuration file is
// required at its root: the module's root is the subdirectory of the version's download answer, the archive's root without one. What the
// module documents is read at that root (R-TF-022, Q-TF-89), and the root is recorded on the archive (rows.PropertySubdirectory,
// Q-TF-99). A refusal is 502 naming the rule, and nothing is stored.
func inspectRemoteModule(ctx context.Context, rc formats.RemoteContext, sp formats.Spooled, l formats.Limits, p formats.Path) (*formats.Inspection, error) {
	s, _ := ParsePath(p.Path)
	m, _ := SplitPackage(s.Package)
	root, known, cleartext, err := remoteModuleRoot(ctx, rc, s.Package, s.Version)
	if err != nil {
		return nil, err
	}
	actx, cancel := l.Context(ctx)
	defer cancel()
	a := &remoteModuleArchive{module: m, version: s.Version, archive: s.Archive}
	if err := readRemoteArchive(actx, sp, l, s.Archive, root, known, a); err != nil {
		return nil, refusedArchive(p, err)
	}
	if a.unread != nil {
		observability.LoggerFrom(ctx).Warn("terraform: a module is stored without a part of what its archive documents, whose read ended early",
			"repo", rc.Repo.Name.String(), "path", p.Path, "error", observability.Scrub(a.unread.Error()))
	}
	props := properties(m, s.Archive)
	if known {
		props[rows.PropertySubdirectory] = root
	}
	if cleartext {
		props[rows.PropertyUnencryptedSource] = "true"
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
		z, _, err := zipNames(ctx, ra, sp.Size(), l)
		if err != nil {
			return err
		}
		defer z.Close()
		if known {
			a.doc, a.unread, err = zipDocs(ctx, z, root)
		}
		return err
	case typ == ArchiveTarGz && bytes.HasPrefix(head, []byte(magicGzip)):
		var doc *moduledoc.Collector
		if known {
			doc = moduledoc.NewCollector(root)
		}
		// An archive `git archive` wrote (a forge's archive of a tag) starts with a PAX global header that names the commit; go-getter
		// passes it over when it unpacks (decompress_tar.go of v1.8.10), so it is no entry of the module here either (Q-TF-65).
		// Any other global header is refused (Q-ARCH-1599). An archive stored as its upstream served it may hold links that stay inside
		// it: the client gets the bytes it gets from the upstream (Q-TF-122). One Quader wrote holds none (module_links.go).
		if _, err := tarNames(ctx, io.MultiReader(bytes.NewReader(head), rd), l, doc, untrusted.GlobalHeaders(), untrusted.ContainedSymlinks()); err != nil {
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
func remoteModuleRoot(ctx context.Context, rc formats.RemoteContext, pkg, ver string) (root string, known, cleartext bool, err error) {
	st, err := portOf(rc.Data)
	if err != nil || rc.Repo == nil {
		return "", false, false, err
	}
	doc, found, err := st.StoredDocument(ctx, rc.Repo.NumericID(), LocationPath(pkg, ver), maxLocationDocument)
	if err != nil || !found {
		return "", false, false, err
	}
	loc, _, err := parseLocation(doc)
	if err != nil {
		return "", false, false, nil //nolint:nilerr // an answer that names no location stores the version without a README, it fails no fill
	}
	src := parseModuleSource(loc)
	return src.Dir, src.Kind != sourceRefused, src.Cleartext, nil
}
