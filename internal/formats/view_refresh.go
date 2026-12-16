package formats

import (
	"context"
	"net/url"

	"github.com/guided-traffic/quader/internal/errs"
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
	// alone ([RefreshDocument]); a format whose state is split over documents the page names reads those too, through
	// [PageRefresh.StoredUpstream] and so only those the remote stores (NuGet's registration pages).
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
	// Stored reports whether the remote stores a metadata document, whatever its period. A screen's read renews what the remote
	// stores and never fills what it does not (Q-REPO-626): a refresh reads every document through [PageRefresh.StoredUpstream].
	Stored func(ctx context.Context, path, variant string) (bool, error)
}

// RefreshDocument is RefreshPage of a format whose page holds the whole state: the page is read through the upstream, which fills it
// and runs the format's fill hooks; an upstream that no longer has it, or a page the remote no longer stores, is no error.
func RefreshDocument(ctx context.Context, r PageRefresh) error {
	_, _, err := r.StoredUpstream().Document(ctx, r.Page.Path.Path, r.Page.Variant)
	return err
}

// StoredUpstream is Up restricted to what the remote stores: Document reads a document the remote stores as Up does and answers found
// false for one it does not, with no request upstream; Get and Artifact are refused. A refresh with no Stored reads nothing.
func (r PageRefresh) StoredUpstream() discover.Upstream {
	return storedUpstream{Upstream: r.Up, stored: r.Stored}
}

// storedUpstream is [PageRefresh.StoredUpstream].
type storedUpstream struct {
	discover.Upstream
	stored func(ctx context.Context, path, variant string) (bool, error)
}

func (s storedUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	if s.stored == nil {
		return nil, false, nil
	}
	ok, err := s.stored(ctx, path, variant)
	if err != nil || !ok {
		return nil, false, err
	}
	return s.Upstream.Document(ctx, path, variant)
}

func (storedUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errNotStored
}

func (storedUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, errNotStored
}

var errNotStored = errs.E(errs.Internal, errs.CodeInternal, "A screen's refresh reads only the documents the remote stores.")
