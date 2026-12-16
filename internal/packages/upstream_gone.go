package packages

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// UpstreamListing is what a document a remote stored says of the versions its upstream offers (repositories-and-proxy.md R-REPO-079,
// formats.VersionListing): the packages it names with their versions; Partial when it names only some versions of them, Every when it
// names every package of the upstream.
type UpstreamListing struct {
	Packages []UpstreamPackage
	Partial  bool
	Every    bool
}

// UpstreamPackage is a package a document names, with the versions it names; Covers says which versions the list speaks for, nil for
// every version.
type UpstreamPackage struct {
	Name     string
	Versions []string
	Covers   func(version string) bool
}

// heldVersion is a version the repository holds, with whether it carries the mark.
type heldVersion struct {
	pkg     int64
	name    string
	version string
	marked  bool
}

// versionKey names a version by its package row.
type versionKey struct {
	pkg     int64
	version string
}

// RecordUpstreamListing marks the held versions a stored document leaves out as no longer offered by the upstream, and clears the mark
// of those it names again (R-REPO-079, Q-REPO-620), in the transaction of the fill that stored the document. Only versions the
// repository holds are marked; a mark keeps the time it was first set. It returns how many marks it set and cleared.
func RecordUpstreamListing(ctx context.Context, tx meta.Tx, repoID int64, l UpstreamListing) (marked, cleared int64, err error) {
	if len(l.Packages) == 0 && !l.Every {
		return 0, 0, nil
	}
	held, err := heldVersions(ctx, tx, repoID, l.Every, listedNames(l))
	if err != nil {
		return 0, 0, err
	}
	mark, clear := upstreamChanges(held, l)
	return applyUpstream(ctx, tx, mark, clear)
}

// RecordUpstreamDeleted marks what a document the upstream answered 404 or 410 for took with it (R-REPO-079): the held version, or every
// held version of the package when version is "". It returns how many marks it set.
func RecordUpstreamDeleted(ctx context.Context, tx meta.Tx, repoID int64, pkg, version string) (int64, error) {
	held, err := heldVersions(ctx, tx, repoID, false, []string{pkg})
	if err != nil {
		return 0, err
	}
	var mark []versionKey
	for _, h := range held {
		if !h.marked && (version == "" || h.version == version) {
			mark = append(mark, versionKey{pkg: h.pkg, version: h.version})
		}
	}
	n, _, err := applyUpstream(ctx, tx, mark, nil)
	return n, err
}

// upstreamChanges decides the marks a listing sets and clears among the held versions: a held version a package of the listing names is
// offered and loses its mark; one it does not name, that the list covers, is no longer offered and gets one, unless the listing is
// partial. With Every, a held package the listing does not name has none of its versions at the upstream.
func upstreamChanges(held []heldVersion, l UpstreamListing) (mark, clear []versionKey) {
	listed := map[string]map[string]bool{}
	covers := map[string]func(string) bool{}
	for _, p := range l.Packages {
		vs := listed[p.Name]
		if vs == nil {
			vs = map[string]bool{}
			listed[p.Name] = vs
		}
		for _, v := range p.Versions {
			vs[v] = true
		}
		if p.Covers != nil {
			covers[p.Name] = p.Covers
		}
	}
	for _, h := range held {
		vs, named := listed[h.name]
		switch {
		case named && vs[h.version]:
			if h.marked {
				clear = append(clear, versionKey{pkg: h.pkg, version: h.version})
			}
		case h.marked || l.Partial:
		case named && (covers[h.name] == nil || covers[h.name](h.version)):
			mark = append(mark, versionKey{pkg: h.pkg, version: h.version})
		case !named && l.Every:
			mark = append(mark, versionKey{pkg: h.pkg, version: h.version})
		}
	}
	return mark, clear
}

func listedNames(l UpstreamListing) []string {
	names := make([]string, 0, len(l.Packages))
	for _, p := range l.Packages {
		names = append(names, p.Name)
	}
	return names
}

func heldVersions(ctx context.Context, tx meta.Tx, repoID int64, every bool, names []string) ([]heldVersion, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.UpstreamHeldVersions(ctx, q.UpstreamHeldVersionsParams{RepoID: repoID, EveryPackage: every, Names: names})
	if err != nil {
		return nil, err
	}
	out := make([]heldVersion, len(rows))
	for i, r := range rows {
		out[i] = heldVersion{pkg: r.PackageID, name: r.Name, version: r.Version, marked: r.GoneAt.Valid}
	}
	return out, nil
}

func applyUpstream(ctx context.Context, tx meta.Tx, mark, clear []versionKey) (marked, cleared int64, err error) {
	if len(mark) == 0 && len(clear) == 0 {
		return 0, 0, nil
	}
	qs, err := queries(tx)
	if err != nil {
		return 0, 0, err
	}
	if len(mark) > 0 {
		ids, vs := keyColumns(mark)
		if marked, err = qs.UpstreamMarkGone(ctx, q.UpstreamMarkGoneParams{PackageIds: ids, Versions: vs}); err != nil {
			return 0, 0, err
		}
	}
	if len(clear) > 0 {
		ids, vs := keyColumns(clear)
		if cleared, err = qs.UpstreamClearGone(ctx, q.UpstreamClearGoneParams{PackageIds: ids, Versions: vs}); err != nil {
			return 0, 0, err
		}
	}
	return marked, cleared, nil
}

func keyColumns(keys []versionKey) ([]int64, []string) {
	ids := make([]int64, len(keys))
	vs := make([]string, len(keys))
	for i, k := range keys {
		ids[i], vs[i] = k.pkg, k.version
	}
	return ids, vs
}
