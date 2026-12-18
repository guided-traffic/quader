package evaluate

import (
	"context"
	"slices"
	"sort"

	"github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// Key is one name and version a stored version is matched under, for an ecosystem whose advisories do not name the stored package.
type Key struct {
	Name, Version string
}

// Keys maps stored versions to the names their ecosystem's advisories use (R-VULN-009): Debian's advisories name a source package in
// one release, a stored package file is a binary package (formats/debian.md Q-DEB-149). An ecosystem without Keys matches a version
// under its own name and version.
type Keys interface {
	// Versions returns, by version id, the keys each version is matched under; a version absent has none and is not matched.
	Versions(ctx context.Context, ev *store.Eval, versions []store.StoredVersion) (map[int64][]Key, error)
	// Stored returns the stored package names that the advisory names concern: what the evaluation of a changed advisory reads.
	Stored(ctx context.Context, ev *store.Eval, names []string) ([]string, error)
	// Miss returns the keys of a version a remote miss names, and the stored versions that version is (the miss spells a version as
	// its path does, which may differ from the stored version).
	Miss(ctx context.Context, ev *store.Eval, repoID int64, name, version string) (keys []Key, stored []string, err error)
}

// DebianKeys are the [Keys] of the ecosystem Debian (formats/debian.md Q-DEB-149): a binary package is matched under its source
// package and source version in the release of every suite it is published in, by the rule of internal/formats/deb/advisorykey.
var DebianKeys Keys = debianKeys{}

type debianKeys struct{}

func (debianKeys) Versions(ctx context.Context, ev *store.Eval, versions []store.StoredVersion) (map[int64][]Key, error) {
	ids := make([]int64, 0, len(versions))
	byID := make(map[int64]store.StoredVersion, len(versions))
	for _, v := range versions {
		if _, seen := byID[v.VersionID]; !seen {
			ids = append(ids, v.VersionID)
			byID[v.VersionID] = v
		}
	}
	files, err := ev.DebVersionFiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64][]Key{}
	for _, f := range files {
		v := byID[f.VersionID]
		for _, m := range advisorykey.Keys(v.Name, v.Version, f.Source, f.Suites) {
			if k := (Key{m.Name, m.Version}); !slices.Contains(out[f.VersionID], k) {
				out[f.VersionID] = append(out[f.VersionID], k)
			}
		}
	}
	return out, nil
}

func (debianKeys) Stored(ctx context.Context, ev *store.Eval, names []string) ([]string, error) {
	var sources []string
	for _, n := range names {
		if _, src, ok := advisorykey.SplitKey(n); ok && !slices.Contains(sources, src) {
			sources = append(sources, src)
		}
	}
	if len(sources) == 0 {
		return nil, nil
	}
	return ev.DebStoredNames(ctx, sources)
}

func (debianKeys) Miss(ctx context.Context, ev *store.Eval, repoID int64, name, version string) ([]Key, []string, error) {
	entries, err := ev.DebMissEntries(ctx, repoID, name, version)
	if err != nil {
		return nil, nil, err
	}
	var keys []Key
	stored := []string{version}
	for _, e := range entries {
		if !slices.Contains(stored, e.Version) {
			stored = append(stored, e.Version)
		}
		for _, m := range advisorykey.Keys(name, e.Version, e.Source, []string{e.Suite}) {
			if k := (Key{m.Name, m.Version}); !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	return keys, stored, nil
}

// RPMKeys are the [Keys] of the ecosystems Rocky Linux and AlmaLinux (formats/rpm.md R-RPM-027, Q-RPM-32): a stored package is matched
// under "<major>/<name>" of the major release its release names, by the rule of internal/formats/rpm/advisorykey; a release that names
// none is matched by nothing.
var RPMKeys Keys = rpmKeys{}

type rpmKeys struct{}

func (rpmKeys) Versions(_ context.Context, _ *store.Eval, versions []store.StoredVersion) (map[int64][]Key, error) {
	out := map[int64][]Key{}
	for _, v := range versions {
		if k, ok := rpmkey.KeyOf(v.Name, v.Version); ok {
			out[v.VersionID] = []Key{{k, v.Version}}
		}
	}
	return out, nil
}

func (rpmKeys) Stored(_ context.Context, _ *store.Eval, names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		if _, name, ok := rpmkey.SplitKey(n); ok && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// Miss reads the <EVR> of the version from the remote's parsed rows, since a file name carries no epoch: a version the rows do not list
// has no key and is matched by nothing until its fill stores it, as Debian's (Q-DEB-149).
func (rpmKeys) Miss(ctx context.Context, ev *store.Eval, repoID int64, name, version string) ([]Key, []string, error) {
	evrs, err := ev.RPMMissVersions(ctx, repoID, name, version)
	if err != nil {
		return nil, nil, err
	}
	var keys []Key
	stored := []string{version}
	for _, evr := range evrs {
		if !slices.Contains(stored, evr) {
			stored = append(stored, evr)
		}
		if k, ok := rpmkey.KeyOf(name, evr); ok && !slices.Contains(keys, Key{k, evr}) {
			keys = append(keys, Key{k, evr})
		}
	}
	return keys, stored, nil
}

// keyNames is the set of names the keys of the versions name, in order.
func keyNames(keys map[int64][]Key) []string {
	set := map[string]bool{}
	for _, ks := range keys {
		for _, k := range ks {
			set[k.Name] = true
		}
	}
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// matchKeys evaluates one stored version under each of its keys and joins what they found: an advisory that affects the version
// under two keys (a package published in two releases) is one finding, its fixed versions and its fix joined.
func matchKeys(a match.Adapter, byName map[string]*nameAdvisories, keys []Key, st *stats) map[string]*matched {
	out := map[string]*matched{}
	for _, k := range keys {
		for id, m := range matchVersion(a, byName[k.Name], k.Version, st) {
			have := out[id]
			if have == nil {
				out[id] = m
				continue
			}
			if m.Kind == advisory.KindMalicious {
				have.Kind = advisory.KindMalicious
			}
			have.FixAvailable = have.FixAvailable || m.FixAvailable
			have.Fixed = union(have.Fixed, m.Fixed)
		}
	}
	return out
}

// withdrawnOf is the set of canonical identifiers withdrawn for every key of a version.
func withdrawnOf(byName map[string]*nameAdvisories, keys []Key) map[string]bool {
	out := map[string]bool{}
	for _, k := range keys {
		if na := byName[k.Name]; na != nil {
			for id := range na.withdrawn {
				out[id] = true
			}
		}
	}
	return out
}
