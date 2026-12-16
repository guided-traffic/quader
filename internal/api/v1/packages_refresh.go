package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// UpstreamRefresh renews in the background the pages a remote stores of a package that are past their period, when a screen reads the
// package (repositories-and-proxy.md Q-REPO-625, formathost.MirrorHost.RefreshView). RefreshView reports whether a refresh of one of
// them runs on this replica now.
type UpstreamRefresh interface {
	RefreshView(ctx context.Context, repo repository.Repository, pkg, version string) bool
}

// refreshUpstream starts the refresh of the stale pages of pkg of each remote repository among holders whose populate check the reader
// passes as a screen's read (edge.Access.MayPopulateOnView: the remote's cacheFillAction, the endpoint's cache_fill, no anonymous caller
// through a Bastion), and reports whether one runs. A holder of another class, and a replica without the refresh, start nothing.
func refreshUpstream(ctx context.Context, ps PackageServices, topo view.Topology, format, pkg, version string, holders []qname.Repo) bool {
	acc, ok := edge.AccessFrom(ctx)
	if ps.Refresh == nil || !ok || acc == nil {
		return false
	}
	running := false
	for _, name := range holders {
		repo, ok := topo.Repository(topo.ID(name))
		if !ok || repo.Class != repository.Remote || repo.Format != format {
			continue
		}
		c := authz.Coordinate{
			Repository: name, Class: repository.Remote, Format: repo.Format, Kind: authz.KindMetadata, Package: pkg,
			Actions: []authz.Action{authz.Read},
		}
		if !acc.MayPopulateOnView(ctx, c).Allowed() {
			continue
		}
		if ps.Refresh.RefreshView(ctx, repo, pkg, version) {
			running = true
		}
	}
	return running
}

// remoteHolders are the repositories of a version's holder entries that are remote.
func remoteHolders(entries []view.RepositoryEntry) []qname.Repo {
	var out []qname.Repo
	for _, e := range entries {
		if e.Class == string(repository.Remote) {
			out = append(out, e.Repo)
		}
	}
	return out
}

// refreshingRep is the member refreshing of an answer: present only while a refresh runs.
func refreshingRep(running bool) *bool {
	if !running {
		return nil
	}
	return &running
}
