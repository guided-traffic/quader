package terraform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/providerdocs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The network mirror protocol of a remote (R-TF-015): the version list, a version's archives with their hashes, and the zips, below
// <repo URL>mirror/v1/<hostname>/<ns>/<type>/. A remote answers only for its upstream's host.

// The route names and the parameter of the network mirror.
const (
	RouteMirrorIndex   = "terraform.mirror.index"
	RouteMirrorVersion = "terraform.mirror.version"
	RouteMirrorArchive = "terraform.mirror.archive"

	paramHostname = "hostname"
	fileIndexJSON = "index.json"
)

// mirrorRoutes are the routes of the remote class, which a virtual repository serves by the provider's host (R-TF-020).
func (f Format) mirrorRoutes() []formats.Route {
	classes := []formats.Class{formats.Remote, formats.Virtual}
	return []formats.Route{
		{
			Name: RouteMirrorIndex, Method: http.MethodGet, Template: "/mirror/v1/{hostname}/{namespace}/{type}/index.json", Classes: classes,
			Examples: []string{"mirror/v1/registry.terraform.io/hashicorp/null/index.json", "mirror/v1/registry.terraform.io/HashiCorp/Null/index.json"},
			Action:   formats.ActionRead, Kind: formats.Metadata, Handler: f.mirrorIndex, Match: matchMirrorIndex,
		},
		{
			Name: RouteMirrorVersion, Method: http.MethodGet, Template: "/mirror/v1/{hostname}/{namespace}/{type}/{version}.json", Classes: classes,
			Examples: []string{"mirror/v1/registry.terraform.io/hashicorp/null/3.2.4.json"},
			// Its links carry the download grant of the caller (R-TF-015), so no Bastion keeps it for another (bastion.md R-BAS-013).
			Action: formats.ActionRead, Kind: formats.Volatile, Handler: f.mirrorVersion, Match: matchMirrorVersion,
		},
		{
			Name: RouteMirrorArchive, Method: http.MethodGet, Template: "/mirror/v1/{hostname}/{namespace}/{type}/{version}/{file}", Classes: classes,
			Examples: []string{"mirror/v1/registry.terraform.io/hashicorp/null/3.2.4/terraform-provider-null_3.2.4_linux_amd64.zip"},
			Action:   formats.ActionRead, Kind: formats.Download, Handler: f.mirrorArchive, Match: matchMirrorArchive,
			// The clients fetch the archive URLs of the version document without their credential (R-TF-015, endpoints.md R-EP-021).
			DownloadGrant: true,
		},
	}
}

// mirrorParams reads mirror/v1/<hostname>/<ns>/<type>/<rest…> with the grammars of R-TF-003 and R-TF-019: the parameters and the
// segments after the type.
func mirrorParams(escaped string) (formats.Params, []string, bool) {
	rest, ok := strings.CutPrefix(escaped, mirrorV1)
	if !ok {
		return nil, nil, false
	}
	seg := strings.Split(rest, "/")
	if len(seg) < 4 {
		return nil, nil, false
	}
	if _, ok := ParseMirrorProvider(seg[0], seg[1], seg[2]); !ok {
		return nil, nil, false
	}
	return formats.Params{paramHostname: seg[0], paramNamespace: seg[1], paramType: seg[2]}, seg[3:], true
}

func matchMirrorIndex(escaped string) (formats.Params, bool) {
	p, rest, ok := mirrorParams(escaped)
	return p, ok && len(rest) == 1 && rest[0] == fileIndexJSON
}

func matchMirrorVersion(escaped string) (formats.Params, bool) {
	p, rest, ok := mirrorParams(escaped)
	if !ok || len(rest) != 1 {
		return nil, false
	}
	v, ok := strings.CutSuffix(rest[0], ".json")
	if !ok || !version.Valid(v) {
		return nil, false
	}
	p[paramVersion] = v
	return p, true
}

// matchMirrorArchive takes a zip of a version, spelled as the version document spells it.
func matchMirrorArchive(escaped string) (formats.Params, bool) {
	p, rest, ok := mirrorParams(escaped)
	if !ok || len(rest) != 2 || !version.Valid(rest[0]) {
		return nil, false
	}
	mp := mirrorProviderOf(p)
	s, ok := ParseMirrorPath(MirrorFilePath(mp.Package(), rest[0], rest[1]))
	if !ok || s.Kind != providerFileZip {
		return nil, false
	}
	p[paramVersion], p[paramFile] = rest[0], rest[1]
	return p, true
}

// mirrorProviderOf is the provider the parameters of a mirror route name; the route's matcher checked the grammars.
func mirrorProviderOf(p formats.Params) MirrorProvider {
	mp, _ := ParseMirrorProvider(p.Get(paramHostname), p.Get(paramNamespace), p.Get(paramType))
	return mp
}

// mirrorProviderFor is the provider of a request to a remote, which answers only for its upstream's host (R-TF-015).
func mirrorProviderFor(rq *formats.Request) (MirrorProvider, error) {
	mp := mirrorProviderOf(rq.Params)
	if rq.Repo.Class == formats.Virtual {
		return mp, nil // a virtual repository answers every host by its members (R-TF-020)
	}
	r, ok := rq.Repo.Remote()
	if !ok {
		return MirrorProvider{}, notFound("The repository has no upstream.")
	}
	u, err := url.Parse(r.URL)
	host, hostOK := UpstreamHostname(u)
	if err != nil || !hostOK || host != mp.Hostname {
		return MirrorProvider{}, notFound("This repository mirrors the providers of " + host + ", not of " + mp.Hostname + ".")
	}
	return mp, nil
}

// heldOf reads the versions of a provider the remote holds.
func heldOf(ctx context.Context, rq *formats.Request, pkg string) ([]rows.Version, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	return st.Held(ctx, rq.RepoRef().ID, pkg)
}

// upstreamVersions reads the upstream's version list through the engine; a list the upstream does not have is none.
func upstreamVersions(ctx context.Context, rq *formats.Request, pkg string) ([]upstreamVersion, bool, error) {
	raw, err := remoteDocument(ctx, rq.Host, rq, MirrorVersionsPath(pkg))
	if errs.KindOf(err) == errs.NotFound {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	vs, err := parseUpstreamVersions(raw)
	return vs, err == nil, err
}

// mirrorIndex is GET mirror/v1/<hostname>/<ns>/<type>/index.json (R-TF-015, R-TF-016): the upstream's versions and the versions the
// remote holds, those the delivery rules refuse left out (R-CUR-003); 404 when there is none.
func (f Format) mirrorIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	mp, err := mirrorProviderFor(rq)
	if err != nil {
		return err
	}
	pkg := mp.Package()
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Path: MirrorVersionsPath(pkg), Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualMirrorIndex(ctx, rq, w, mp)
	}
	up, _, err := upstreamVersions(ctx, rq, pkg)
	if err != nil {
		return err
	}
	held, err := heldOf(ctx, rq, pkg)
	if err != nil {
		return err
	}
	set := formats.Delivery(rq)
	var list []string
	seen := make(map[string]bool, len(up)+len(held))
	add := func(v string) {
		if seen[v] {
			return
		}
		seen[v] = true
		if set == nil || set.Decide(pkg, v).Delivered {
			list = append(list, v)
		}
	}
	for _, v := range up {
		add(v.Version)
	}
	for _, v := range held {
		add(v.Version)
	}
	if len(list) == 0 {
		return errs.NotFoundBecause("the upstream has no version of " + mp.Display() + " this repository serves")
	}
	body, err := renderMirrorIndex(list)
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// mirrorVersion is GET mirror/v1/<hostname>/<ns>/<type>/<version>.json (R-TF-015): the version's platforms, each with the zip's URL
// relative to this document and its hashes, zh: from the verified SHA256SUMS and h1: once the zip is stored. A version the upstream
// lists is verified first (one platform's download answer, SHA256SUMS and its signature); a version the upstream no longer lists is
// served from what the remote holds.
func (f Format) mirrorVersion(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	mp, err := mirrorProviderFor(rq)
	if err != nil {
		return err
	}
	pkg, ver := mp.Package(), rq.Params.Get(paramVersion)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Version: ver, Path: MirrorVersionsPath(pkg), Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualMirrorVersion(ctx, rq, w, mp, ver)
	}
	if set := formats.Delivery(rq); set != nil {
		if d := set.Decide(pkg, ver); !d.Delivered {
			return formats.RefusalOf(rq, set, pkg, ver, d.Reason, rules.KindDocument)
		}
	}
	platforms, err := versionPlatforms(ctx, rq, mp, ver)
	if err != nil {
		return err
	}
	if len(platforms) == 0 {
		return errs.NotFoundBecause("the upstream has no version " + ver + " of " + mp.Display())
	}
	urls := map[string]string{}
	for _, p := range platforms {
		u, err := relativeGrantURL(rq, mp, ver, p.File)
		if err != nil {
			return err
		}
		urls[p.File] = u
	}
	body, err := renderMirrorVersion(platforms, func(file string) string { return urls[file] })
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// versionPlatforms are the platforms of a version: those the upstream lists with their verified SHA-256, and those whose zip the remote
// holds, with the h1: hash of each stored zip.
func versionPlatforms(ctx context.Context, rq *formats.Request, mp MirrorProvider, ver string) ([]mirrorPlatform, error) {
	pkg := mp.Package()
	held, err := heldOf(ctx, rq, pkg)
	if err != nil {
		return nil, err
	}
	byFile := map[string]mirrorPlatform{}
	for _, v := range held {
		if v.Version != ver {
			continue
		}
		for _, fl := range v.Files {
			if s, ok := ParseMirrorPath(MirrorFilePath(pkg, ver, fl.Name)); ok && s.Kind == providerFileZip {
				byFile[fl.Name] = mirrorPlatform{OS: s.OS, Arch: s.Arch, File: fl.Name, SHA256: fl.SHA256[:], H1: fl.H1}
			}
		}
	}
	up, _, err := upstreamVersions(ctx, rq, pkg)
	if err != nil {
		return nil, err
	}
	if uv, listed := findVersion(up, ver); listed && len(uv.Platforms) > 0 {
		s := MirrorStored{Provider: mp, Package: pkg, Version: ver}
		v, err := verifyPlatform(ctx, rq.Host, rq, s, uv.Platforms[0].OS, uv.Platforms[0].Arch)
		if err != nil {
			return nil, err
		}
		if err := renewSigner(ctx, rq, held, ver, v.SignedBy); err != nil {
			return nil, err
		}
		rel := mp.Release(ver)
		for _, p := range uv.Platforms {
			file := rel.ZipName(p.OS, p.Arch)
			sum, ok := v.Sums[file]
			if _, stored := byFile[file]; !ok || stored {
				continue
			}
			byFile[file] = mirrorPlatform{OS: p.OS, Arch: p.Arch, File: file, SHA256: sum}
		}
	}
	out := make([]mirrorPlatform, 0, len(byFile))
	for _, p := range byFile {
		out = append(out, p)
	}
	return sortedMirrorPlatforms(out), nil
}

// renewSigner records the key a check of a version named where the remote holds the version under another one (Q-TF-14790): the check of a
// version document stores the upstream's newest SHA256SUMS as the fetch of a zip does, and a held version's zips may all be stored.
func renewSigner(ctx context.Context, rq *formats.Request, held []rows.Version, ver, signer string) error {
	i := slices.IndexFunc(held, func(v rows.Version) bool { return v.Version == ver })
	if i < 0 || held[i].SignedBy == signer {
		return nil
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	v := held[i]
	v.SignedBy = signer
	return st.RecordVerified(ctx, v)
}

// relativeGrantURL is the URL of a zip relative to the version document, "<version>/<file>", with the grant of the request's token in
// its query (R-EP-021): the clients fetch it without their credential.
func relativeGrantURL(rq *formats.Request, mp MirrorProvider, ver, file string) (string, error) {
	abs := rq.Host.Links(rq).Path(mirrorV1 + mp.Display() + "/" + ver + "/" + file)
	g, err := rq.Host.DownloadGrants().URL(rq, abs)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(g)
	if err != nil {
		return "", errs.E(errs.Internal, errs.CodeInternal, "terraform: the grant's URL does not parse", errs.WithCause(err))
	}
	rel := url.PathEscape(ver) + "/" + url.PathEscape(file)
	if u.RawQuery != "" {
		rel += "?" + u.RawQuery
	}
	return rel, nil
}

// mirrorArchive is GET and HEAD of a zip (R-TF-015, R-TF-016): the stored zip, or one fetch from the address the upstream's download
// answer named after the version verified (BeforeArtifact). A HEAD names the version's one file and fetches none of it (R-REPO-065).
func (f Format) mirrorArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	mp, err := mirrorProviderFor(rq)
	if err != nil {
		return err
	}
	pkg, ver, file := mp.Package(), rq.Params.Get(paramVersion), rq.Params.Get(paramFile)
	path := MirrorFilePath(pkg, ver, file)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Version: ver, Path: path, Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualMirrorArchive(ctx, rq, w, mp, ver, file)
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: path}, formats.Digests{}, w); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: pkg, Version: ver, Files: []formats.Path{{Path: path}}})
	}
	return nil
}

// commitFill records a file a remote stored, by what InspectFill found it to be; a file it found nothing in is refused, so that nothing
// of an upstream is an item of a remote but what its check passed.
func commitFill(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent) error {
	var payload any
	if c.Inspection != nil {
		payload = c.Inspection.Payload
	}
	switch z := payload.(type) {
	case *mirrorZip:
		return commitMirrorZip(ctx, tx, st, c, z)
	case *remoteModuleArchive:
		return commitRemoteModule(ctx, tx, st, c, z)
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "A remote Terraform repository stores no file of this kind: "+c.Path.Path+".")
}

// commitMirrorZip records a zip a remote stored (R-TF-016): the row of the file beside the version's row, which the verification wrote,
// and the generic package and version rows the package screens list a remote's cache by. A zip of a version without a verified row is
// refused: nothing reaches the cache unverified.
func commitMirrorZip(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, z *mirrorZip) error {
	s := z.stored
	found, err := st.PutRemoteFile(ctx, tx, c.Repo.ID, s.Package, s.Version, rows.File{
		Name: s.File, ItemID: c.Item.ID, SHA256: sum32(c.Digests.SHA256), Size: c.Size, H1: z.h1,
	})
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.UpstreamFailed, errs.CodeTerraformUpstreamUnverified,
			"Quader did not take the provider version from the upstream: "+s.Provider.Display()+" "+s.Version+" has not been verified.")
	}
	// The version's documentation follows its zip, fetched in the background from an upstream whose documentation Quader takes
	// (R-TF-024, Q-TF-94); a further platform's zip goes on with a set fetched in part.
	if _, ok := providerdocs.SourceOf(s.Provider.Hostname); ok {
		if err := st.QueueProviderDocs(ctx, tx, c.Repo.ID, s.Package, s.Version); err != nil {
			return err
		}
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, s.Package, s.Provider.Display())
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
	// A further platform of a stored version joins it; the first zip is the version's lead.
	for _, v := range live {
		if v.Version == s.Version {
			return c.Packages.LinkItem(ctx, c.Item, v.ID, false)
		}
	}
	attrs, err := json.Marshal(mirrorAttributes{Kind: rows.KindProvider, Origin: s.Provider.Display()})
	if err != nil {
		return err
	}
	if _, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: s.Version, DisplayVersion: s.Version, LeadItem: &c.Item, Attributes: attrs, CreatedBy: c.Actor,
	}); err != nil {
		return err
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// mirrorAttributes are the attributes of a remote's generic provider version: its kind and origin address. Its platforms, hashes and
// signer are the format's rows, which the package view reads.
type mirrorAttributes struct {
	Kind   string `json:"kind"`
	Origin string `json:"origin"`
}
