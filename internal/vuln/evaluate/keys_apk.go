package evaluate

import (
	"context"
	"path"
	"slices"

	apkkey "github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// AlpineKeys are the [Keys] of the ecosystem Alpine (formats/alpine.md R-APK-023, Q-APK-11): a stored package file is matched under
// "<branch>/<origin>" of the branch its directory names, after a remote's upstream URL, and its version, by the rule of
// internal/formats/apk/advisorykey; a file in a directory that names no branch is matched by nothing (no_release, H-4021).
var AlpineKeys Keys = alpineKeys{}

type alpineKeys struct{}

func (alpineKeys) Versions(ctx context.Context, ev *store.Eval, versions []store.StoredVersion) (map[int64][]Key, error) {
	ids := make([]int64, 0, len(versions))
	byID := make(map[int64]store.StoredVersion, len(versions))
	for _, v := range versions {
		if _, seen := byID[v.VersionID]; !seen {
			ids = append(ids, v.VersionID)
			byID[v.VersionID] = v
		}
	}
	files, err := ev.ApkVersionFiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64][]Key{}
	for _, f := range files {
		v := byID[f.VersionID]
		if k, ok := apkkey.KeyOf(f.Upstream, f.Dir, v.Name, f.Origin); ok && !slices.Contains(out[f.VersionID], Key{k, v.Version}) {
			out[f.VersionID] = append(out[f.VersionID], Key{k, v.Version})
		}
	}
	return out, nil
}

func (alpineKeys) Stored(ctx context.Context, ev *store.Eval, names []string) ([]string, error) {
	var origins []string
	for _, n := range names {
		if _, origin, ok := apkkey.SplitKey(n); ok && !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	if len(origins) == 0 {
		return nil, nil
	}
	return ev.ApkStoredNames(ctx, origins)
}

// Miss reads the directories and the origin of the version from the remote's index rows, since a miss names neither: a version the rows do
// not list has no key and is matched by nothing until its fill stores it, as Debian's (Q-DEB-149).
func (alpineKeys) Miss(ctx context.Context, ev *store.Eval, repoID int64, m vuln.Miss) (MissKeys, error) {
	entries, err := ev.ApkMissEntries(ctx, repoID, m.Name, m.Version)
	if err != nil {
		return MissKeys{}, err
	}
	return alpineMiss(m, entries), nil
}

// alpineMiss is what a miss is matched under when entries are the index rows of its name and version. A row of the file's directory that
// names no origin makes it provisional (Q-APK-11880): the row is keyed by the package's name, the stored file by the origin its own data
// names.
func alpineMiss(m vuln.Miss, entries []store.ApkFile) MissKeys {
	out := MissKeys{Name: m.Name, Stored: []string{m.Version}}
	for _, e := range entries {
		k, ok := apkkey.KeyOf(e.Upstream, e.Dir, m.Name, e.Origin)
		if !ok {
			continue // a directory that names no branch: the stored file has no key either
		}
		if !slices.Contains(out.Keys, Key{k, m.Version}) {
			out.Keys = append(out.Keys, Key{k, m.Version})
		}
		if e.Origin == "" && e.Dir == path.Dir(m.Path) {
			out.Provisional = true
		}
	}
	return out
}
