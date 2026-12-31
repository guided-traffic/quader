package deb

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// What a client sees of a virtual repository besides its generated index (handlers_dists.go): the package files, by the member paths
// its merged index names and by their own path (R-DEB-027).
func init() {
	registerHandler(routeMemberGet, func(f *Format) formats.HandlerFunc { return f.handleMember })
}

// resolvedFromHeader names the member that served a package file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// handleVirtualPool is GET pool/<path> on a virtual repository: a client with an index from elsewhere asks for a package file by its
// own path, and the artifact tiers of R-REPO-019 step 6 resolve it among the members: the local ones in order, the caches of the remote
// ones, then their upstreams for a caller who may fill them (R-DEB-027).
func (f *Format) handleVirtualPool(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := rq.Host.Resolver().Artifact(ctx, rq, rq.Path, info, immutableWriter{ResponseWriter: w, mediaType: MediaType}); err != nil {
		return err
	}
	probeFile(ctx, rq, rq.Path, info)
	return nil
}

// probeFile tells the host of a HEAD of a package file (R-REPO-065, Q-DEB-122): through a virtual repository the host finds the
// member that serves it (Q-REPO-367); by a member's path it is that member's probe.
func probeFile(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo) {
	if rq.Method == http.MethodHead && info.Package != "" {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: info.Package, Version: info.Version, Files: []formats.Path{p}})
	}
}

// isMemberFile reports whether a member's path names a file of its pool, or a package file outside it, where its archive keeps it: below
// dists/, in a directory of its own (Q-DEB-17220) or below members/, where the member is a remote of another Quader's virtual repository
// (R-DEB-022).
func isMemberFile(p string) bool {
	return strings.HasPrefix(p, dirPool+"/") || isBinaryPackage(p[strings.LastIndexByte(p, '/')+1:]) && analyzeRemote(p).kind == rkContent
}

// handleMember is GET members/<member tag>/<path>: a package file of one member, the one whose paragraph the client read (R-DEB-027). The
// member must be a member of the virtual repository (404 otherwise) and take part for the package: the virtual repository's patterns, pin
// rules and claims, the caller's read on the member for the coordinate and, for a remote member, the cache-fill check decide as for any
// request through the repository (R-REPO-019); a file the caller may neither read from a cache nor fill is a 404.
func (f *Format) handleMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := rq.Params.Get("path")
	if rq.Repo.Class != formats.Virtual || !isMemberFile(p) {
		return errNoSuchFile()
	}
	mrq, err := formats.MemberByTag(rq, rq.Params.Get("member"))
	if err != nil {
		return err
	}
	if mrq == nil {
		return errNoSuchFile()
	}
	mp := formats.Path{Path: p}
	info := f.Classify(mp)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, mp, info)
	if err != nil {
		return err
	}
	var pm *formats.PlannedMember
	if plan.Admitted {
		for i := range plan.Members {
			if plan.Members[i].Member.ID == mrq.RepoRef().ID {
				pm = &plan.Members[i]
				break
			}
		}
	}
	if pm == nil {
		return errNoSuchFile()
	}
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, mrq.Repo.Name.Key)
	}
	out := immutableWriter{ResponseWriter: w, mediaType: MediaType}
	if pm.Tier == formats.TierLocal {
		it, found, err := rq.Host.Items().Stat(ctx, pm.Member, mp)
		if err != nil {
			return err
		}
		if !found || it.Folder {
			w.Header().Del(resolvedFromHeader)
			return errNoSuchFile()
		}
		return rq.Host.Items().Serve(ctx, mrq, out, it, formats.ServeStored)
	}
	if pm.MayFill {
		if err := rq.Host.Remote().Artifact(ctx, mrq, mp, formats.Digests{}, out); err != nil {
			return err
		}
		probeFile(ctx, mrq, mp, info)
		return nil
	}
	it, ok, err := rq.Host.Remote().Cached(ctx, mrq, mp)
	if err != nil {
		return err
	}
	if !ok {
		w.Header().Del(resolvedFromHeader)
		return errNoSuchFile()
	}
	if err := rq.Host.Remote().Gate(ctx, mrq, mp); err != nil {
		return err
	}
	return rq.Host.Items().Serve(ctx, mrq, out, it, formats.ServeStored)
}
