package terraform

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The module protocol of a remote (R-TF-005, R-TF-017): the same three routes as a local repository's, answered from the upstream's
// documents and the archives the remote holds. The include and exclude patterns of the remote are its delivery rules (R-TF-019,
// remote-curation.md R-CUR-003): a version they refuse is left out of the version list, and its download answer is refused.

// remoteModuleVersions is GET v1/modules/<ns>/<name>/<system>/versions of a remote: the upstream's versions and those the remote holds,
// newest first, those the delivery rules refuse left out; 404 when none is left.
func (f Format) remoteModuleVersions(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m Module) error {
	pkg := m.Package()
	up, err := upstreamModuleVersions(ctx, rq, pkg)
	if err != nil {
		return err
	}
	held, err := heldOf(ctx, rq, pkg)
	if err != nil {
		return err
	}
	entries := make([]listEntry, 0, len(up)+len(held))
	for _, v := range up {
		entries = append(entries, listEntry{version: v})
	}
	for _, v := range held {
		entries = append(entries, listEntry{version: v.Version})
	}
	entries = remoteList(pkg, entries, formats.Delivery(rq))
	if len(entries) == 0 {
		return errs.NotFoundBecause("the upstream has no version of the module " + m.Display() + " this repository serves")
	}
	vs := make([]string, len(entries))
	for i, e := range entries {
		vs[i] = e.version
	}
	return writeModuleVersions(rq, w, vs)
}

// remoteList is a remote's version list as the remote answers it (R-TF-017): the entries in order, the upstream's first and then those
// of the versions the remote holds, each version once, less every version the delivery rules refuse (R-TF-019, remote-curation.md
// R-CUR-003 point 3; set nil refuses none). The remote's own list answers it, and a virtual repository's merge takes it as a remote
// member's part (remoteEntries), so the two never differ.
func remoteList(pkg string, entries []listEntry, set *rules.Set) []listEntry {
	out := make([]listEntry, 0, len(entries))
	for _, e := range entries {
		if !slices.ContainsFunc(out, func(o listEntry) bool { return o.version == e.version }) && (set == nil || set.Decide(pkg, e.version).Delivered) {
			out = append(out, e)
		}
	}
	return out
}

// upstreamModuleVersions reads the upstream's version list of a module through the engine; a list the upstream does not have is none.
func upstreamModuleVersions(ctx context.Context, rq *formats.Request, pkg string) ([]string, error) {
	raw, err := remoteDocument(ctx, rq.Host, rq, VersionsDocumentPath(pkg))
	if errs.KindOf(err) == errs.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseModuleVersions(raw)
}

// writeModuleVersions answers the module protocol's version list, newest first by precedence.
func writeModuleVersions(rq *formats.Request, w http.ResponseWriter, vs []string) error {
	slices.SortFunc(vs, func(a, b string) int { return version.Compare(b, a) })
	doc := versionsDocument{Modules: []moduleVersions{{Versions: make([]versionEntry, 0, len(vs))}}}
	for _, v := range vs {
		doc.Modules[0].Versions = append(doc.Modules[0].Versions, versionEntry{Version: v})
	}
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// remoteModuleDownload is GET v1/modules/<ns>/<name>/<system>/<version>/download of a remote (R-TF-017, Q-TF-12, Q-TF-60): 204 with
// X-Terraform-Get. A version whose archive the remote holds, and one whose upstream location is a GitHub source, are answered with
// Quader's archive address, the stored archive without GitHub's top directory (acceptGitHubArchive, Q-TF-61), with the location's
// subdirectory as "//<dir>"; the client fetches it with the grant of the request's token, as from a local repository, and descends into
// the subdirectory itself. Every other location is passed on as the upstream wrote it, and the client fetches it from there (H-2963).
func (f Format) remoteModuleDownload(ctx context.Context, rq *formats.Request, w http.ResponseWriter, m Module, ver string) error {
	pkg := m.Package()
	if set := formats.Delivery(rq); set != nil {
		if d := set.Decide(pkg, ver); !d.Delivered {
			return formats.RefusalOf(rq, set, pkg, ver, d.Reason, rules.KindDocument)
		}
	}
	loc, err := remoteModuleLocation(ctx, rq, pkg, ver)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("X-Terraform-Get", loc)
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// remoteModuleLocation is the location a remote answers for a module version: Quader's archive when it holds it or can fetch it from
// GitHub, with the module's subdirectory, else the upstream's location unchanged. A held version names the subdirectory its fill recorded
// on the archive, without the stored download answer and without the upstream (Q-TF-99), so it is served after the upstream removed it.
// An archive whose fill did not know the subdirectory reads it from the stored download answer (Q-TF-62), and only when none is stored
// asks the upstream, so that the subdirectory of a module is never guessed.
func remoteModuleLocation(ctx context.Context, rq *formats.Request, pkg, ver string) (string, error) {
	archive, held, err := heldArchive(ctx, rq, pkg, ver)
	if err != nil {
		return "", err
	}
	if held {
		dir, found, err := recordedSubdirectory(ctx, rq, archive.ItemID)
		if err != nil {
			return "", err
		}
		if found {
			return archiveAddress(rq, pkg, ver, dir)
		}
	}
	var raw []byte
	if held {
		cached := *rq
		cached.CacheView = true
		raw, err = remoteDocument(ctx, rq.Host, &cached, LocationPath(pkg, ver))
	}
	if !held || err != nil {
		if raw, err = remoteDocument(ctx, rq.Host, rq, LocationPath(pkg, ver)); err != nil {
			return "", err
		}
	}
	loc, err := parseLocation(raw)
	if err != nil {
		return "", err
	}
	g, ok := parseGitHubLocation(loc)
	if !ok && !held {
		return loc, nil
	}
	return archiveAddress(rq, pkg, ver, g.Dir)
}

// recordedSubdirectory is the subdirectory the fill recorded on a held archive (rows.PropertySubdirectory); one outside the grammar of a
// translated location counts as none.
func recordedSubdirectory(ctx context.Context, rq *formats.Request, itemID int64) (string, bool, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return "", false, err
	}
	dir, found, err := st.ModuleSubdirectory(ctx, itemID)
	return dir, err == nil && found && (dir == "" || validDirectory(dir)), err
}

// archiveAddress is Quader's address of a module version's archive with the grant of the request's token, and the module's subdirectory
// as "//<dir>".
func archiveAddress(rq *formats.Request, pkg, ver, dir string) (string, error) {
	addr, err := rq.Host.DownloadGrants().URL(rq, rq.Host.Links(rq).Path(protocolV1+ArchivePath(pkg, ver, ArchiveTarGz)))
	return withDirectory(addr, dir), err
}

// heldArchive is the stored archive of a module version the remote holds; held is false when it holds none.
func heldArchive(ctx context.Context, rq *formats.Request, pkg, ver string) (archive rows.File, held bool, err error) {
	vs, err := heldOf(ctx, rq, pkg)
	if err != nil {
		return rows.File{}, false, err
	}
	for _, v := range vs {
		if v.Version != ver || v.Kind != rows.KindModule {
			continue
		}
		for _, fl := range v.Files {
			if fl.Name == archiveFile(ArchiveTarGz) {
				return fl, true, nil
			}
		}
	}
	return rows.File{}, false, nil
}

// remoteArchive is GET and HEAD v1/modules/<ns>/<name>/<system>/<version>/archive.tar.gz of a remote (R-TF-017, H-2965): the
// stored archive, or one fetch from codeload.github.com through the remote's egress after the download answer named a GitHub source
// (BeforeArtifact). archive.zip and a version whose location is no GitHub source answer 404.
func (f Format) remoteArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter, path string) error {
	return rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: path}, formats.Digests{}, w)
}

// commitRemoteModule records a module archive a remote stored (R-TF-017): the generic package and version with the archive as its lead,
// the archive's properties, and the format's rows of the version and its file, which the version list and the download answer read as
// what the remote holds. A remote claims no name and records no publish: the archive came from its upstream.
func commitRemoteModule(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, a *remoteModuleArchive) error {
	pkgName := a.module.Package()
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, pkgName, a.module.Display())
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if c.Inspection != nil {
		if err := c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties); err != nil {
			return err
		}
	}
	linked := false
	for _, v := range live {
		if v.Version == a.version {
			if err := c.Packages.LinkItem(ctx, c.Item, v.ID, true); err != nil {
				return err
			}
			linked = true
			break
		}
	}
	if !linked {
		attrs, err := json.Marshal(versionAttributes{Archive: ArchiveTarGz})
		if err != nil {
			return err
		}
		if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: a.version, DisplayVersion: a.version, LeadItem: &c.Item, Attributes: attrs, CreatedBy: c.Actor,
		}); err != nil {
			return err
		}
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return st.PutVersion(ctx, tx, rows.Version{
		RepoID: c.Repo.ID, Name: pkgName, Version: a.version, Kind: rows.KindModule, SortKey: version.Key(a.version),
		PublishedBy: publisherOf(c), PublishedAt: at,
		Readme: a.doc.Readme, Interface: a.doc.Interface, Views: a.doc.Views,
		Files: []rows.File{{Name: archiveFile(ArchiveTarGz), ItemID: c.Item.ID, SHA256: sum32(c.Digests.SHA256), Size: c.Size}},
	})
}
