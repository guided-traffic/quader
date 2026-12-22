package testformat

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// PurgeByCoordinates lets the purge of a deletion take the version its file's name says and not the one the file belonged to, so the same
// version stored again since goes with it: check 36 (storage.md R-STOR-022, Q-STOR-857).
const PurgeByCoordinates Defect = "purge-by-coordinates"

// purgeCoordinates removes the live version of the coordinates in the path p (PurgeByCoordinates).
func (f Format) purgeCoordinates(ctx context.Context, e formats.ItemsEvent, p string) error {
	name, rest, ok := splitName(p)
	if !ok || len(rest) == 0 {
		return nil
	}
	version := versionOf(name, rest[len(rest)-1])
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, f.norm(name), f.norm(name))
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version != version {
			continue
		}
		if err := e.Packages.TrashOrDeleteVersion(ctx, v.ID, true); err != nil {
			return err
		}
	}
	return nil
}
