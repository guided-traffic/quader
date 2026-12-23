package nuget

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// MirrorPlan fills the documents of an ID that a restore reads, through the remote engine, and returns the .nupkg of
// every version of the version list (Q-NUGET-97, R-REPO-051): the version list (`{lower_id}/index.json`) and the
// registration index with the pages it does not inline. The versions come newest first by NuGet's SemVer 2.0.0
// precedence, each with the canonical path of its package, whether it carries a release label, and the size the
// registration announced where it announced one. Unlisted versions are in the list like listed ones: a lock file that
// pins one stays restorable. An ID the upstream does not have, or that is gone, is an empty plan. Of a v2 upstream the plan
// is read from the pages of the ID's feed (v2MirrorPlan).
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	lower, ok := lowerID(name)
	if !ok {
		return discover.Plan{Name: name}, nil // no ID: nothing is requested for it
	}
	// Which protocol the upstream speaks is what its stored service index is (Q-NUGET-219): a document the engine resolves before
	// every fetch of the remote anyway, revalidated at most once per attempt of the pass.
	d, err := feedDiscovery(ctx, u)
	if err != nil {
		return discover.Plan{}, err
	}
	if d != nil && d.V2 {
		return v2MirrorPlan(ctx, u, lower)
	}
	plan := discover.Plan{Name: lower}
	doc, found, err := u.Document(ctx, PackageDocumentPath(lower), documentVariant)
	if err != nil || !found {
		return plan, err
	}
	m := remote.NewMeter(ctx)
	defer m.Release()
	list, err := remote.VersionListBounded(doc, maxDiscoveryBytes, remote.MaxLeaves, m)
	if err != nil {
		return discover.Plan{}, err
	}
	sizes, err := announcedSizes(ctx, u, lower)
	if err != nil {
		return discover.Plan{}, err
	}
	plan.Items = planItems(lower, list, sizes)
	return plan, nil
}

// planItems are the items of the versions of an ID, newest first, each with the canonical path of its package, whether it carries a
// release label and the size announced for it. A string that is no version names no package; a version named twice is one item.
func planItems(lower string, list []string, sizes map[string]int64) []discover.Item {
	type entry struct {
		v    version.Version
		item discover.Item
	}
	seen := map[string]bool{}
	var entries []entry
	for _, s := range list {
		v, err := version.Parse(s)
		if err != nil || seen[v.URLForm()] {
			continue
		}
		seen[v.URLForm()] = true
		entries = append(entries, entry{v: v, item: discover.Item{
			Version: v.URLForm(),
			Path:    NupkgPath(lower, v.URLForm()),
			Size:    sizes[v.URLForm()],
		}})
	}
	sort.SliceStable(entries, func(i, j int) bool { return version.Compare(entries[i].v, entries[j].v) > 0 })
	items := make([]discover.Item, 0, len(entries))
	for _, e := range entries {
		items = append(items, e.item)
	}
	return items
}

// v2MirrorPlan reads the plan of an ID of a v2 upstream from the pages of its feed (R-NUGET-045, Q-NUGET-227), which a v2 upstream
// holds in place of the version list and the registration: page n+1 only when page n names a next page, through the engine, which
// asks a later page at the address the page before named (the URL map), within the bounds of one ID's feed (Q-NUGET-237). Every
// version the feed names is planned, the unlisted ones included, with the size its entry announces. A first page the upstream does
// not have, or a feed without an entry, is an ID the upstream does not have: an empty plan.
func v2MirrorPlan(ctx context.Context, u discover.Upstream, lower string) (discover.Plan, error) {
	plan := discover.Plan{Name: lower}
	budget := remote.NewBudget(ctx, remote.MaxV2FeedBytes) // one budget for every page, as the remote's own read has
	defer budget.Release()
	var list []string
	sizes := map[string]int64{}
	for n := 0; ; n++ {
		doc, found, err := u.Document(ctx, V2PagePath(lower, n), documentVariant)
		if err != nil {
			return discover.Plan{}, err
		}
		if !found {
			if n == 0 {
				return plan, nil
			}
			return discover.Plan{}, invalidDocument("A page of the upstream's NuGet v2 feed of " + lower + " names a next page the upstream does not have.")
		}
		page, err := budget.V2Page(doc, lower, u.Base())
		if err != nil {
			return discover.Plan{}, err
		}
		list = append(list, page.Versions...)
		for v, size := range page.Sizes {
			sizes[v] = size
		}
		if page.Next == nil {
			break
		}
		if n+1 >= remote.MaxV2Pages {
			return discover.Plan{}, invalidDocument("The upstream's NuGet v2 feed of " + lower + " has more than " +
				strconv.Itoa(remote.MaxV2Pages) + " pages; Quader reads at most that many of one ID.")
		}
	}
	plan.Items = planItems(lower, list, sizes)
	return plan, nil
}

// announcedSizes fills the registration index of the ID and the pages it does not inline and returns the package sizes
// its entries announce, by version in URL form. A registration the upstream does not have gives none: the plan stands on
// the version list, and the client's own request fills the registration later.
func announcedSizes(ctx context.Context, u discover.Upstream, lower string) (map[string]int64, error) {
	sizes := map[string]int64{}
	doc, found, err := u.Document(ctx, RegistrationIndexPath(lower), documentVariant)
	if err != nil || !found {
		return sizes, err
	}
	budget := remote.NewBudget(ctx, maxDiscoveryBytes) // one budget for the index and its pages, as a rendering has (Q-NUGET-83)
	defer budget.Release()
	idx, err := budget.Index(doc)
	if err != nil {
		return nil, err
	}
	for _, pg := range idx.Pages {
		leaves := pg.Leaves
		if !pg.Inline {
			lo, ok1 := urlForm(pg.Lower)
			hi, ok2 := urlForm(pg.Upper)
			if !ok1 || !ok2 {
				return nil, invalidDocument("A page of the upstream's registration index has bounds that are no versions.")
			}
			pageDoc, found, err := u.Document(ctx, RegistrationPagePath(lower, lo, hi), documentVariant)
			if err != nil {
				return nil, err
			}
			if !found {
				continue
			}
			if leaves, err = budget.Page(pageDoc); err != nil {
				return nil, err
			}
		}
		for _, l := range leaves {
			var e struct {
				Version     string `json:"version"`
				PackageSize int64  `json:"packageSize"`
			}
			if json.Unmarshal(l.Entry, &e) != nil || e.PackageSize <= 0 {
				continue
			}
			if v, err := version.Parse(e.Version); err == nil {
				sizes[v.URLForm()] = e.PackageSize
			}
		}
	}
	return sizes, nil
}
