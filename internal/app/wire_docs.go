package app

import (
	"context"
	"io/fs"
	"net/http"
	"sync"
	"time"

	docsmanual "github.com/guided-traffic/quader/docs/manual"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/docserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/manual"
	"github.com/guided-traffic/quader/internal/manual/dist"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/webui"
)

// docsLookTimeout bounds what reading the caller's stored scheme and theme may cost a page of the documentation: a slow database
// turns into the browser's colour scheme and the installation's theme, never into a slow page.
const docsLookTimeout = 2 * time.Second

// docsHandler is the documentation site under /docs/ (R-API-054, Q-UI-1669, ADR-318), shared by every endpoint that serves the
// family ui. The site is the binary's own text; the test of internal/manual loads the same files, so a site that fails here
// never passed CI. It is rendered when the first request needs it, not before the replica is ready: rendering the pages is the
// largest single cost of a start-up otherwise (Q-OPS-157).
func (a *App) docsHandler() (*docserver.Handler, error) {
	log := a.log.With("component", "docs")
	assets, err := a.docsAssets()
	if err != nil {
		return nil, err
	}
	keeper := part[uiAssetsArea](a.parts).keeper
	load := sync.OnceValues(func() (*manual.Site, error) {
		m, err := manual.Load(docsmanual.Files, docserver.MountPath)
		if err != nil {
			return nil, err
		}
		found, err := manual.FindAssets(assets)
		if err != nil {
			return nil, err
		}
		site, err := manual.NewSite(m, found)
		if err != nil {
			return nil, err
		}
		// The search index exists from here on, so the replica publishes it beside the site's other hashed files, for a page
		// of this release that asks a replica of another for it during a rolling upgrade (R-HA-020, Q-UI-1675).
		if keeper != nil {
			name, data := m.SearchIndex()
			keeper.Add(webui.File{Locale: docserver.StoreDir, Path: name, Size: int64(len(data))}, data)
		}
		return site, nil
	})
	return docserver.New(docserver.Options{
		Load:   load,
		Assets: assets,
		// The gate of the management API's public reads (Q-UI-1676, R-AUTH-037) and of GET /api/v1/system/version.
		PublicContent: a.publicContent,
		Version:       buildinfo.Get().Version,
		PublicVersion: a.cfg.System.PublicVersion,
		Look:          a.docsLook(),
		Shared:        a.uiShared(),
		OnSharedError: func(path string, err error) {
			log.Warn("a hashed file of the documentation of another release could not be read from the shared asset store; "+
				"the request is answered 503", "file", path, "error", err)
		},
		OnLoadError: func(err error) {
			log.Error("the documentation could not be rendered; its pages answer 503", "error", err)
		},
	})
}

// docsAssets is what the site serves below /docs/_/: the build of its styles and script and its screenshots' pictures under
// their hashed names (R-UI-276), which the replicas also publish to the UI's shared asset store; Options.DocsAssets when set.
func (a *App) docsAssets() (fs.FS, error) {
	if a.o.DocsAssets != nil {
		return a.o.DocsAssets, nil
	}
	return manual.SiteAssets(dist.FS(), docsmanual.Files)
}

// docsLook is docserver.Options.Look: the colour scheme and the theme stored in the preferences of the signed-in user (R-API-021),
// and the installation's theme (R-UI-294) for a reader without a choice, an anonymous caller, a replica without a database and
// any failure.
func (a *App) docsLook() func(*http.Request) (scheme, theme string) {
	db := a.database()
	return func(r *http.Request) (string, string) {
		p := caller.PrincipalFrom(r.Context())
		var scheme, theme string
		if db != nil && !p.Anonymous && (p.Kind == caller.KindUser || p.Kind == caller.KindBreakGlass) {
			ctx, cancel := context.WithTimeout(r.Context(), docsLookTimeout)
			err := db.Read(ctx, func(tx q.DBTX) error {
				var err error
				scheme, theme, err = v1.PreferredLook(ctx, tx, p.ID)
				return err
			})
			cancel()
			if err != nil {
				scheme, theme = "", ""
			}
		}
		if theme == "" {
			theme = a.installationTheme(r.Context())
		}
		return scheme, theme
	}
}
