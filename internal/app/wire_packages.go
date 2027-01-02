package app

import (
	"context"
	"fmt"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// AreaPackagesAPI is the services of the package screens' operations of the management
// API (R-API-029, R-API-030).
const AreaPackagesAPI Area = "packages-api"

// guideMaxSourceBytes bounds one rendered guide section (R-API-053).
const guideMaxSourceBytes = 256 << 10

// packagesAPIArea is the package operations' services of a replica with a client listener.
type packagesAPIArea struct{ services v1.PackageServices }

// wirePackagesAPI builds the services of the package operations of the management API: the
// read model over the registered formats' view adapters, the decision point as the
// classifier of what a caller may read, the README renderer with the operator's image
// origins, and the keys of ui.client_setup. A part that cannot be built, such as a README
// renderer the ui.readme keys do not allow, stops the start-up: the operations are not served
// as 503 by a replica that says it is ready (Q-ARCH-209).
func (a *App) wirePackagesAPI(_ context.Context, in infra, az authzArea, repo repositoryArea, vr virtualArea, fp formatPortsArea) (packagesAPIArea, error) {
	if err := requireInputs(AreaPackagesAPI, given("decision point", az.engine),
		given("repository reader", repo.reader), given("claim routing", vr.routing), given("format view adapters", fp.views)); err != nil {
		return packagesAPIArea{}, err
	}
	// What a request's examination stored is the deciders' until an allow (remote-curation.md Q-CUR-283), and what a remote stored of a
	// claimed name its managers' (repositories-and-proxy.md Q-REPO-18850).
	svc, err := view.New(view.Options{DB: in.db, Adapters: fp.views, Withheld: a.examinedReader(), Claims: vr.routing})
	if err != nil {
		return packagesAPIArea{}, fmt.Errorf("%s: the read model: %w", AreaPackagesAPI, err)
	}
	rd, err := readme.New(readme.Options{
		MaxSourceBytes: int(a.cfg.UI.Readme.MaxSourceBytes),
		ImageOrigins:   a.cfg.UI.Readme.ExternalImageOrigins,
		OwnOrigins:     a.ownOrigins(),
		Work:           a.markupWork(in.caches),
	})
	if err != nil {
		return packagesAPIArea{}, fmt.Errorf("%s: the README renderer: %w", AreaPackagesAPI, err)
	}
	// The guides are the formats' own text, not untrusted content: ui.readme.max_source_bytes
	// (as low as 1 KiB) must not cut them, and they carry no images.
	guides, err := readme.New(readme.Options{MaxSourceBytes: guideMaxSourceBytes, OwnOrigins: a.ownOrigins(), Work: a.markupWork(in.caches)})
	if err != nil {
		return packagesAPIArea{}, fmt.Errorf("%s: the guide renderer: %w", AreaPackagesAPI, err)
	}
	return packagesAPIArea{services: v1.PackageServices{
		View: svc, Decider: az.engine, Scoper: authz.ReadScoper(az.engine), Reader: repo.reader, Readme: rd, Guides: guides,
		TokenEnvVar: a.cfg.UI.ClientSetup.TokenEnvVar, TokenTTL: a.cfg.UI.ClientSetup.TokenTTL,
		Bastions: bastionBaseURLs{db: in.db}, AdditionalBaseURLs: a.cfg.Server.AdditionalBaseURLs, OwnOrigins: a.ownOrigins(),
		Refresh: upstreamRefresh{a},
		// The audience of a CI job's ID token for the exchange, which a trusted-publishing snippet names (formats/vsx.md R-VSX-034).
		CIAudience: a.trustedPublishing().Audience(),
	}}, nil
}

// fileNames is what names the files at a content address in the answers that list files (R-UI-283): the registered formats, nil in a role
// without their ports.
func (a *App) fileNames() v1.FileNamer {
	v := part[formatPortsArea](a.parts).views
	if v == nil {
		return nil // no interface around a nil pointer
	}
	return v
}

// folderVersions is what names the folders named by a commit in the answers that list files (R-UI-283): the formats whose versions are
// hashes, over the repositories of the replica's snapshot; nil in a role without them.
func (a *App) folderVersions() v1.FolderVersioner {
	views, repos := part[formatPortsArea](a.parts).views, part[repositoryArea](a.parts).reader
	if views == nil || repos == nil {
		return nil
	}
	return folderVersions{views: views, repos: repos}
}

type folderVersions struct {
	views *formathost.ViewAdapters
	repos repository.Reader
}

func (v folderVersions) FolderVersions(ctx context.Context, folders []formats.FileRef, shown formats.Shown) (map[formats.FileRef]formats.VersionName, error) {
	return v.views.FolderVersions(ctx, func(ctx context.Context, name qname.Repo) (formats.RepoRef, bool, error) {
		r, err := v.repos.ByName(ctx, name)
		if errs.KindOf(err) == errs.NotFound {
			return formats.RepoRef{}, false, nil
		}
		return formats.RepoRef{ID: r.NumericID(), Name: r.Name, Class: r.Class, Format: formats.ID(r.Format)}, err == nil, err
	}, folders, shown)
}

// folderTimes is what tells the folders named by a revision's hash apart (R-UI-283): the item store, nil in a role without it.
func (a *App) folderTimes() v1.FolderTimer {
	s := part[filesArea](a.parts).items
	if s == nil {
		return nil // no interface around a nil pointer
	}
	return s
}

// packageScripts reads the scripts the package files of the registered formats carry (R-UI-221), nil in a role without their ports.
func (a *App) packageScripts() v1.PackageScriptReader {
	p := part[formatPortsArea](a.parts).scripts
	if p == nil {
		return nil // no interface around a nil pointer
	}
	return p
}

// upstreamRefresh renews a remote's stale pages of a package a screen reads (repositories-and-proxy.md Q-REPO-625) through the mirror
// host, which every role has and which is built on its first use (wire_mirror_host.go): in role all the engine of the client path, in
// role api its own engine for background requests.
type upstreamRefresh struct{ a *App }

var _ v1.UpstreamRefresh = upstreamRefresh{}

// RefreshView implements [v1.UpstreamRefresh]; a mirror host that cannot be built renews nothing.
func (u upstreamRefresh) RefreshView(ctx context.Context, repo repository.Repository, pkg, version string) bool {
	area := part[mirrorEngineArea](u.a.parts)
	if area.b == nil {
		return false
	}
	mh, err := area.b.get()
	if err != nil {
		u.a.log.Warn("the mirror host cannot be built; a screen renews no remote's page", "error", err)
		return false
	}
	return mh.RefreshView(ctx, repo, pkg, version)
}

// ownOrigins are the origins of quader itself: the base URL of the server, its
// additional base URLs and the base URL of every further endpoint. A README image
// from one of them is dropped (R-UI-008).
func (a *App) ownOrigins() []string {
	out := []string{a.cfg.Server.BaseURL}
	out = append(out, a.cfg.Server.AdditionalBaseURLs...)
	for _, e := range a.cfg.Server.Endpoints {
		out = append(out, e.BaseURL)
	}
	return out
}
