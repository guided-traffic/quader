package app

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/docserver"
	"github.com/guided-traffic/quader/internal/webui"
	"github.com/guided-traffic/quader/internal/webui/dist"
	"github.com/guided-traffic/quader/internal/webui/shared"
)

// AreaUIAssets is the UI's shared asset store (R-HA-020, Q-HA-120): a replica of a role that serves the UI publishes the
// hashed files of its embedded build before it turns ready, keeps them renewed while it runs, and serves the hashed files
// of the other release of a rolling upgrade from it.
const AreaUIAssets Area = "ui-assets"

// uiAssetsArea is the shared asset store the UI handler asks for a hashed file its build lacks.
type uiAssetsArea struct {
	store *shared.Store
	// keeper takes the documentation's search index once the site is rendered (wire_docs.go).
	keeper *shared.Keeper
}

// wireUIAssets builds the store over the database and the blob store and publishes the build (Q-HA-123): the replica is not
// ready while it waits for the publish, so a page that gets its index.html from it finds every file the index names on the
// replicas of the other release too. A store that cannot take the build within shared.PublishWait does not keep the
// replica from serving: it starts, says so, and the keeper tries again every minute.
func (a *App) wireUIAssets(ctx context.Context, in infra) (uiAssetsArea, error) {
	if err := requireInputs(AreaUIAssets, given("database", in.db), given("blob store", in.blobs)); err != nil {
		return uiAssetsArea{}, err
	}
	// The documentation site's hashed files, its screenshots' pictures among them, go to the store beside the UI's, under
	// docserver.StoreDir (R-API-054, R-UI-276).
	docs, err := a.docsAssets()
	if err != nil {
		return uiAssetsArea{}, fmt.Errorf("%s: the documentation's files: %w", AreaUIAssets, err)
	}
	tree := uiAndDocs{ui: a.uiTree(), docs: docs}
	files, err := webui.HashedFiles(tree.ui, config.Locales())
	if err != nil {
		return uiAssetsArea{}, fmt.Errorf("%s: %w", AreaUIAssets, err)
	}
	docsFiles, err := docserver.HashedFiles(tree.docs)
	if err != nil {
		return uiAssetsArea{}, fmt.Errorf("%s: the documentation's files: %w", AreaUIAssets, err)
	}
	files = append(files, docsFiles...)
	log := a.log.With("component", "ui-assets")
	bi := buildinfo.Get()
	store := shared.New(in.db, in.blobs, bi.Version+" "+bi.Commit, log)
	keeper := shared.NewKeeper(store, tree, files, log)
	if err := keeper.PublishAtStart(ctx, shared.PublishWait); err != nil {
		if ctx.Err() != nil {
			return uiAssetsArea{}, ctx.Err()
		}
		log.Error("the UI's hashed files are not in the shared asset store: the replica serves without them, and a page of "+
			"another release that asks it for one of them fails until the keeper has published them", "error", err, "files", len(files))
	}
	if err := a.startComponent(ctx, keeper); err != nil {
		return uiAssetsArea{}, err
	}
	return uiAssetsArea{store: store, keeper: keeper}, nil
}

// uiAndDocs is the tree the store publishes from: the UI's build, and the documentation's under docserver.StoreDir.
type uiAndDocs struct{ ui, docs fs.FS }

func (t uiAndDocs) Open(name string) (fs.File, error) {
	if rest, ok := strings.CutPrefix(name, docserver.StoreDir+"/"); ok {
		return t.docs.Open(rest)
	}
	return t.ui.Open(name)
}

// uiTree is the build the replica serves and publishes: the one the binary embeds (internal/webui/dist), or the test's.
func (a *App) uiTree() fs.FS {
	if a.o.UIAssets != nil {
		return a.o.UIAssets
	}
	return dist.FS()
}

// embeddedBuild names the build the binary embeds, read once per process: hashing it reads every file of every locale.
var embeddedBuild = sync.OnceValue(func() string { return webui.BuildOf(dist.FS()) })

// uiBuild names the build of uiTree (webui.BuildOf), which every document and every answer of the management API carry, so that a
// window of another build loads its next navigation from the server (R-UI-213); empty for a binary without the web build.
func (a *App) uiBuild() string {
	if a.o.UIAssets != nil {
		return webui.BuildOf(a.o.UIAssets)
	}
	return embeddedBuild()
}

// uiShared is the shared asset store of the UI handler: nil on a replica without the area (the role packages builds no
// UI, the shell profile has no infrastructure), so that the handler answers a missing hashed file 404 there.
func (a *App) uiShared() webui.Shared {
	s := part[uiAssetsArea](a.parts).store
	if s == nil {
		return nil // not the nil *shared.Store, which as a webui.Shared would not be nil
	}
	return s
}
