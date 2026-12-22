package testformat

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// mirroringRemote is the remote adapter of a format whose remote mirrors (Mirrors, PlanFlagsPrereleases, PlanFiltersByOwnRule): the floor of
// a mirror's discovery, by names alone, and a plan of a package's tarballs.
type mirroringRemote struct{ remoteAdapter }

var _ formats.MirrorLister = mirroringRemote{}

// MirrorMethods implements discover.Lister: the include patterns' names alone.
func (mirroringRemote) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorNames implements discover.Lister: the engine takes the names of the include patterns itself.
func (mirroringRemote) MirrorNames(context.Context, discover.Upstream, discover.PageRequest) (discover.Page, error) {
	return discover.Page{Done: true}, nil
}

// MirrorReach implements discover.Lister: whole names alone.
func (mirroringRemote) MirrorReach() discover.Reach { return discover.ReachNames }

// MirrorHosts implements discover.Lister: none beside the upstream's.
func (mirroringRemote) MirrorHosts(*url.URL) []string { return nil }

// MirrorPlan implements discover.Lister: the tarball of each version of the package's document, newest first by the versions' text, less
// what the engine's bounds leave out. Under PlanFlagsPrereleases every item is marked a pre-release; under PlanFiltersByOwnRule a version
// with a hyphen is left out as one, whatever the bounds say of it.
func (a mirroringRemote) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	d, found, err := a.document(ctx, u, name)
	if err != nil || !found {
		return plan, err
	}
	vs := slices.Collect(maps.Keys(d.Versions))
	sort.Sort(sort.Reverse(sort.StringSlice(vs)))
	bounds := discover.BoundsOf(u)
	for _, v := range vs {
		leaves := bounds.LeavesOut(v, false)
		if a.f.has(string(PlanFiltersByOwnRule)) {
			leaves = !bounds.IncludePrereleases && strings.Contains(v, "-")
		}
		if leaves {
			continue
		}
		plan.Items = append(plan.Items, discover.Item{
			Version: v, Path: name + "/-/" + name + "-" + v + ".tgz", Prerelease: a.f.has(string(PlanFlagsPrereleases)),
		})
	}
	return plan, nil
}
