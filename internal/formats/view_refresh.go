package formats

import (
	"context"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// ViewRefresher is an optional interface of a [RemoteAdapter]: the stored documents a remote's package and version screens show its
// upstream's state of a package from (a yank, a deprecation, the mark of a version the upstream no longer offers), which a screen's read
// renews while it is past its period (repositories-and-proxy.md R-REPO-027, Q-REPO-625). The core asks ViewPages when a person's screen
// reads the package of a remote that holds it, and calls RefreshPage once for each named page that is stored and past its period, as a
// background request of the remote, in a goroutine of its own; the screen is answered at once with what is stored, and reads the new
// state when the fill has landed (api-and-ui.md R-UI-213). Register reads it off the adapter into RemoteCaps.Refresh.
type ViewRefresher interface {
	// ViewPages names the documents of pkg, the name as the format stores it, whose fills write what the screens show of the upstream's
	// state of its versions; version is "" for the package's screen and the version as the format stores it for a version's screen, which
	// adds the documents of that version (a tag's manifest, a version's own document). None for a name the format has no document of.
	ViewPages(pkg, version string) []PageRef
	// RefreshPage reads one of them through the upstream as the fill of a client's read would store it: most formats read the page
	// alone (up.Document); a format whose state is split over documents the page names reads those too (NuGet's registration pages).
	RefreshPage(ctx context.Context, r PageRefresh) error
}

// PageRef names a stored metadata document of a remote: its canonical path and its variant.
type PageRef struct {
	Path    Path
	Variant string
}

// PageRefresh is one call of [ViewRefresher.RefreshPage].
type PageRefresh struct {
	// Up is the remote's upstream for background requests (Host.BackgroundUpstream): a document it reads is filled through the remote
	// engine, with the remote's egress rules, its background share and the flight lock that joins a fill already running (R-REPO-026).
	Up discover.Upstream
	// Data is the format's bound data port of the replica; RepoID the remote's id.
	Data   any
	RepoID int64
	// Package and Version are what ViewPages was asked for, and Page the page it named.
	Package, Version string
	Page             PageRef
}

// RefreshDocument is RefreshPage of a format whose page holds the whole state: the page is read through the upstream, which fills it
// and runs the format's fill hooks; an upstream that no longer has it is no error.
func RefreshDocument(ctx context.Context, r PageRefresh) error {
	_, _, err := r.Up.Document(ctx, r.Page.Path.Path, r.Page.Variant)
	return err
}
