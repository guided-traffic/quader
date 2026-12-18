package evaluate

import (
	"context"
	"slices"

	apkkey "github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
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
func (alpineKeys) Miss(ctx context.Context, ev *store.Eval, repoID int64, name, version string) ([]Key, []string, error) {
	entries, err := ev.ApkMissEntries(ctx, repoID, name, version)
	if err != nil {
		return nil, nil, err
	}
	var keys []Key
	for _, e := range entries {
		if k, ok := apkkey.KeyOf(e.Upstream, e.Dir, name, e.Origin); ok && !slices.Contains(keys, Key{k, version}) {
			keys = append(keys, Key{k, version})
		}
	}
	return keys, []string{version}, nil
}
