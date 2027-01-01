// Package cachedversions settles the version rows of a remote repository when files leave its cache, for the formats whose version is no
// more than its stored files: a remote lists what it holds (api-and-ui.md R-API-081).
package cachedversions

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

// Settle takes out the versions of a remote's cache that the event left without a live file; the next fetch lists a version again. A
// version with a file left stays, led by the first of them where its lead went. classify names the package of a removed file's path
// ([formats.Format].Classify); a file without a version is passed over. The packages are locked in the order of their names, and the
// revision of each rises. What the format keeps of a version beyond its files stays the format's to remove.
func Settle(ctx context.Context, e formats.ItemsEvent, classify func(formats.Path) formats.PathInfo) error {
	versions := map[string][]formats.VersionID{}
	for _, it := range e.Items {
		name := classify(formats.Path{Path: it.Item.Path}).Package
		if it.Version != 0 && name != "" && !slices.Contains(versions[name], it.Version) {
			versions[name] = append(versions[name], it.Version)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(versions)) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, v := range versions[name] {
			kept, err := e.Packages.KeepVersion(ctx, v)
			if err != nil {
				return err
			}
			if kept {
				continue
			}
			if err := e.Packages.TrashOrDeleteVersion(ctx, v, e.Reason != "trash"); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
