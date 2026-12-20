package terraform

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, R-CUR-029, R-TF-016, R-TF-017): a package is looked up by its
// address and its versions read from the upstream's version list; the registry protocols have no search and no levels. The lookup takes
// a name as the registry's page shows it (Q-CUR-275):
//
//	gitlabhq/gitlab                          a provider, completed with the upstream's host: registry.terraform.io/gitlabhq/gitlab
//	registry.terraform.io/gitlabhq/gitlab    a provider's origin address, in any case, of the upstream's host
//	terraform-aws-modules/vpc/aws            a module, read through the module registry protocol's version list
//	registry.terraform.io/terraform-aws-modules/vpc/aws   a module's address with the upstream's host
//
// Any other shape answers 422 validation_failed on /name (formats.NameShapeError); a well-formed name the upstream does not have is not found.

// The searches of the registries' own sites (R-CUR-029): the Terraform Registry's take the text as q; OpenTofu's search lists providers
// and modules and searches as one types, without a query in its address.
func registrySites(preset string) []discover.SiteSearch {
	switch preset {
	case PresetTerraformRegistry:
		return []discover.SiteSearch{
			{Kind: discover.SiteProviders, URL: "https://registry.terraform.io/search/providers", Query: "q"},
			{Kind: discover.SiteModules, URL: "https://registry.terraform.io/search/modules", Query: "q"},
		}
	case PresetOpenTofuRegistry:
		return []discover.SiteSearch{
			{Kind: discover.SiteProviders, URL: "https://search.opentofu.org/providers"},
			{Kind: discover.SiteModules, URL: "https://search.opentofu.org/modules"},
		}
	}
	return nil
}

// sitesOf are the site searches of the preset whose URL the upstream's is; none for a registry without a preset.
func sitesOf(u discover.Upstream) []discover.SiteSearch {
	for _, p := range (Format{}).Descriptor().UpstreamPresets {
		if discover.SameUpstream(u.Base(), p.URL) {
			return registrySites(p.ID)
		}
	}
	return nil
}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(_ context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch,
		LevelsReason: "An address names its host, namespace and type at once.",
		Sizes:        "unknown",
		Guide:        discover.NameGuideTerraform, Sites: sitesOf(u),
	}, nil
}

// Search implements [discover.Catalogue]: the protocol has none.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: the protocol has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// lookupName is what a name of the lookup addresses at the upstream: a provider by its origin address, or a module.
type lookupName struct {
	provider MirrorProvider
	module   Module
	isModule bool
}

// pkg is the package name the remote stores the lookup's package under (R-TF-019).
func (l lookupName) pkg() string {
	if l.isModule {
		return l.module.Package()
	}
	return l.provider.Package()
}

// shapeError names the shapes the lookup takes, with the upstream's host in the origin address (R-CUR-029).
func shapeError(host string) error {
	return formats.NameShapeError("A Terraform lookup takes a provider as <namespace>/<type>, for example gitlabhq/gitlab, or as its origin address " +
		host + "/gitlabhq/gitlab, and a module as <namespace>/<name>/<system>, for example terraform-aws-modules/vpc/aws.")
}

// readLookup reads a name of the lookup at the upstream u in one of its shapes. A name with a host that is not the upstream's names
// another registry, which this remote does not reach.
func readLookup(base *url.URL, name string) (lookupName, error) {
	host, hostOK := UpstreamHostname(base)
	if !hostOK {
		return lookupName{}, shapeError("registry.terraform.io")
	}
	if strings.Contains(name, "://") {
		return lookupName{}, shapeError(host)
	}
	seg := strings.Split(strings.TrimSpace(name), "/")
	if len(seg) >= 3 && strings.ContainsAny(seg[0], ".:") {
		if strings.ToLower(seg[0]) != host {
			return lookupName{}, formats.NameShapeError("The name names a package of " + strings.ToLower(seg[0]) + "; this repository's upstream is " + host +
				". Enter the name without the host, for example gitlabhq/gitlab or terraform-aws-modules/vpc/aws.")
		}
		seg = seg[1:]
		if len(seg) == 2 {
			// <host>/<namespace>/<type>: the origin address of a provider.
			if mp, ok := ParseMirrorProvider(host, seg[0], seg[1]); ok {
				return lookupName{provider: mp}, nil
			}
			return lookupName{}, shapeError(host)
		}
	}
	switch len(seg) {
	case 2:
		if mp, ok := ParseMirrorProvider(host, seg[0], seg[1]); ok {
			return lookupName{provider: mp}, nil
		}
	case 3:
		if m, ok := ParseModule(seg[0], seg[1], strings.ToLower(seg[2])); ok {
			return lookupName{module: m, isModule: true}, nil
		}
	}
	return lookupName{}, shapeError(host)
}

// upstreamProvider is the provider a stored package name of a remote addresses at the upstream u: ok is false for a name of no provider
// or of another host.
func upstreamProvider(u discover.Upstream, name string) (MirrorProvider, bool) {
	n, ok := names{}.Normalize(name)
	if !ok {
		return MirrorProvider{}, false
	}
	mp, ok := SplitMirrorProvider(n)
	host, hostOK := UpstreamHostname(u.Base())
	return mp, ok && hostOK && mp.Hostname == host
}

// upstreamModule is the module a stored package name of a remote names: ok is false for a name of no module.
func upstreamModule(name string) (Module, bool) {
	n, ok := names{}.Normalize(name)
	if !ok {
		return Module{}, false
	}
	return SplitPackage(n)
}

// Package implements [discover.Catalogue]: the upstream's version list of the provider or the module, newest first, a provider's
// versions each with its platforms.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	l, err := readLookup(u.Base(), name)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	var all []discover.VersionFacts
	if l.isModule {
		all, err = catalogueModuleVersions(ctx, u, l.pkg())
	} else {
		all, err = providerVersions(ctx, u, l.pkg())
	}
	if err != nil || len(all) == 0 {
		return discover.PackageInfo{}, err
	}
	info := discover.PackageInfo{Found: true, Name: l.pkg()}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(all, rq)
	return info, nil
}

// providerVersions are a provider's versions the upstream lists, newest first; none where it lists none or does not have the provider.
func providerVersions(ctx context.Context, u discover.Upstream, pkg string) ([]discover.VersionFacts, error) {
	doc, found, err := u.Document(ctx, MirrorVersionsPath(pkg), "")
	if err != nil || !found {
		return nil, err
	}
	vs, err := parseUpstreamVersions(doc)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(vs, func(a, b upstreamVersion) int { return version.Compare(b.Version, a.Version) })
	all := make([]discover.VersionFacts, 0, len(vs))
	for _, v := range vs {
		f := discover.VersionFacts{Version: v.Version}
		for _, p := range v.Platforms {
			f.Platforms = append(f.Platforms, p.OS+"_"+p.Arch)
		}
		slices.Sort(f.Platforms)
		all = append(all, f)
	}
	return all, nil
}

// catalogueModuleVersions are a module's versions the module registry protocol lists (R-TF-017), newest first; none where it lists
// none or does not have the module.
func catalogueModuleVersions(ctx context.Context, u discover.Upstream, pkg string) ([]discover.VersionFacts, error) {
	vs, found, err := listedModuleVersions(ctx, u, pkg)
	if err != nil || !found {
		return nil, err
	}
	slices.SortFunc(vs, func(a, b string) int { return version.Compare(b, a) })
	all := make([]discover.VersionFacts, len(vs))
	for i, v := range vs {
		all[i] = discover.VersionFacts{Version: v}
	}
	return all, nil
}

// listedModuleVersions reads a module's version list through u.
func listedModuleVersions(ctx context.Context, u discover.Upstream, pkg string) ([]string, bool, error) {
	doc, found, err := u.Document(ctx, VersionsDocumentPath(pkg), "")
	if err != nil || !found {
		return nil, false, err
	}
	vs, err := parseModuleVersions(doc)
	return vs, err == nil, err
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a provider version's zips of every platform the
// upstream lists for it; a module version's archive where its download answer names a source Quader fetches, the one archive a remote
// stores of a module (R-TF-017). A version the upstream does not list, and a module version whose source Quader refuses, is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, ver string) (formats.Probe, bool, error) {
	if !version.Valid(ver) {
		return formats.Probe{}, false, nil
	}
	if m, ok := upstreamModule(name); ok {
		return moduleProbe(ctx, u, m.Package(), ver)
	}
	mp, ok := upstreamProvider(u, name)
	if !ok {
		return formats.Probe{}, false, nil
	}
	pkg := mp.Package()
	doc, found, err := u.Document(ctx, MirrorVersionsPath(pkg), "")
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	vs, err := parseUpstreamVersions(doc)
	if err != nil {
		return formats.Probe{}, false, err
	}
	uv, listed := findVersion(vs, ver)
	if !listed || len(uv.Platforms) == 0 {
		return formats.Probe{}, false, nil
	}
	rel := mp.Release(ver)
	p := formats.Probe{Name: pkg, Version: ver}
	for _, pl := range uv.Platforms {
		if len(p.Files) < formats.ProbeFilesListed {
			p.Files = append(p.Files, formats.Path{Path: MirrorFilePath(pkg, ver, rel.ZipName(pl.OS, pl.Arch))})
		}
	}
	return p, true, nil
}

// moduleProbe is the probe of a module version: its download answer is read and stored through u, which maps the archive to where it is
// fetched from (prepareModule), and the archive, of the type its source gives, is the version's one file; a location Quader does not
// fetch (Q-TF-100) is not there.
func moduleProbe(ctx context.Context, u discover.Upstream, pkg, ver string) (formats.Probe, bool, error) {
	vs, found, err := listedModuleVersions(ctx, u, pkg)
	if err != nil || !found || !slices.Contains(vs, ver) {
		return formats.Probe{}, false, err
	}
	doc, found, err := u.Document(ctx, LocationPath(pkg, ver), "")
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	loc, _, err := parseLocation(doc)
	if err != nil {
		return formats.Probe{}, false, err
	}
	src := parseModuleSource(loc)
	if src.Kind == sourceRefused {
		return formats.Probe{}, false, nil
	}
	return formats.Probe{Name: pkg, Version: ver, Files: []formats.Path{{Path: ArchivePath(pkg, ver, src.Archive)}}}, true, nil
}
