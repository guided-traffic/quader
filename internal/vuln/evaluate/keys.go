package evaluate

import (
	"context"
	"slices"
	"sort"

	"github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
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
	// Miss returns what a remote miss is matched under before its file is fetched: what the fill will store, as far as the upstream's
	// index and the path say it.
	Miss(ctx context.Context, ev *store.Eval, repoID int64, m vuln.Miss) (MissKeys, error)
}

// MissKeys is what a remote miss is matched under.
type MissKeys struct {
	Keys []Key
	// Name is the package the fill stores the file under, and Stored are the versions it may be stored as: the miss spells both as its
	// path does, which may differ. A finding of one of them is a finding of the miss.
	Name   string
	Stored []string
	// Version is the version of Name the row of the miss's path names, "" without such a row.
	Version string
	// Provisional says that a key rests on a name the file itself may replace, or that nothing names the file's version yet
	// (vuln.Block.Provisional).
	Provisional bool
	// Assumed says that the version is the one the path's file name says, which the file itself may replace by one with an epoch
	// (vuln.Block.Assumed).
	Assumed bool
}

// stores reports whether f is a finding of a version the miss may be stored as. Of an assumed version that is also a blocked one of the
// version with an epoch, which holds the fill until the stored file is judged.
func (k MissKeys) stores(f *store.Finding) bool {
	if slices.Contains(k.Stored, f.Version) {
		return true
	}
	return k.Assumed && (f.Status == vuln.StatusBlocked || isEvictedBlock(f)) && slices.Contains(k.Stored, rpmkey.WithoutEpoch(f.Version))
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

func (debianKeys) Miss(ctx context.Context, ev *store.Eval, repoID int64, m vuln.Miss) (MissKeys, error) {
	entries, err := ev.DebMissEntries(ctx, repoID, m.Name, m.Version)
	if err != nil {
		return MissKeys{}, err
	}
	out := MissKeys{Name: m.Name, Stored: []string{m.Version}}
	for _, e := range entries {
		if !slices.Contains(out.Stored, e.Version) {
			out.Stored = append(out.Stored, e.Version)
		}
		for _, n := range advisorykey.Keys(m.Name, e.Version, e.Source, []string{e.Suite}) {
			if k := (Key{n.Name, n.Version}); !slices.Contains(out.Keys, k) {
				out.Keys = append(out.Keys, k)
			}
		}
	}
	return out, nil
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
