package nuget

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// DescribeCached is the work of the job nuget-remote-describe (R-NUGET-036, Q-NUGET-170): it reads the registration of an ID through
// the remote's engine, the stored copy while it is fresh, and writes the deprecation it states of every version the remote holds. A
// restore reads the flat container only, so without it a version that only a restore cached would show no deprecation until a client
// read the registration through the remote. The index is read, and of the pages it does not inline only those whose bounds hold a
// version the remote holds, within the bounds a mirror's plan reads them with. A repository that holds no version of the ID, or an
// upstream that has no registration of it, writes nothing.
func DescribeCached(ctx context.Context, up discover.Upstream, st Store, repoID int64, id string) error {
	lower, ok := lowerID(id)
	if !ok {
		return nil
	}
	held, err := st.Versions(ctx, repoID, lower)
	if err != nil || len(held) == 0 {
		return err
	}
	deps, err := registrationDeprecations(ctx, up, lower, held)
	if err != nil {
		return err
	}
	return st.SetRemoteDeprecations(ctx, nil, repoID, lower, deps)
}

// registrationDeprecations returns the deprecation the upstream's registration states of each held version it names, nil for one it
// names without; a held version the registration does not name is left out, so its row keeps what it holds.
func registrationDeprecations(ctx context.Context, up discover.Upstream, lower string, held []rows.VersionEntry) (map[string]*rows.Deprecation, error) {
	wanted := make(map[string]version.Version, len(held))
	for _, h := range held {
		if v, err := version.Parse(h.LowerVersion); err == nil {
			wanted[h.LowerVersion] = v
		}
	}
	doc, found, err := up.Document(ctx, RegistrationIndexPath(lower), documentVariant)
	if err != nil || !found {
		return nil, err
	}
	budget := remote.NewBudget(ctx, maxDiscoveryBytes) // one budget for the index and its pages, as a mirror's plan has (Q-NUGET-83)
	defer budget.Release()
	idx, err := budget.Index(doc)
	if err != nil {
		return nil, err
	}
	var leaves []remote.Leaf
	for _, pg := range idx.Pages {
		if pg.Inline {
			leaves = append(leaves, pg.Leaves...)
			continue
		}
		lo, err1 := version.Parse(pg.Lower)
		hi, err2 := version.Parse(pg.Upper)
		if err1 != nil || err2 != nil {
			return nil, invalidDocument("A page of the upstream's registration index has bounds that are no versions.")
		}
		if !holdsWithin(wanted, lo, hi) {
			continue // no held version on this page: it is not read
		}
		pageDoc, found, err := up.Document(ctx, RegistrationPagePath(lower, lo.URLForm(), hi.URLForm()), documentVariant)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		pageLeaves, err := budget.Page(pageDoc)
		if err != nil {
			return nil, err
		}
		leaves = append(leaves, pageLeaves...)
	}
	deps, err := upstreamDeprecations(lower, leaves, budget.Meter())
	if err != nil {
		return nil, err
	}
	out := map[string]*rows.Deprecation{}
	for v, d := range deps {
		if _, ok := wanted[v]; ok {
			out[v] = d
		}
	}
	return out, nil
}

// holdsWithin reports whether a held version lies within a page's bounds, both included.
func holdsWithin(held map[string]version.Version, lo, hi version.Version) bool {
	for _, v := range held {
		if version.Compare(v, lo) >= 0 && version.Compare(v, hi) <= 0 {
			return true
		}
	}
	return false
}
