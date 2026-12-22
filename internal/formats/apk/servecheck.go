package apk

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
)

// indexUnit is the directory whose published pair a path of a local repository belongs to, the unit of an index build (R-APK-009); ok is
// false for a package file, and for a remote's index, which is its upstream's. A virtual repository stores no index: its merge asks the
// members' units (vmerge.file).
func indexUnit(repo formats.RepoRef, path string) (dir string, ok bool) {
	ap, ok := parsePath(path)
	if repo.Class != formats.Local || !ok || ap.file != IndexV2 && ap.file != IndexV3 {
		return "", false
	}
	return ap.dir, true
}

// ServeCheck runs before the core serves a stored item of a local repository on any route, /files/ included: the two indexes of a
// directory a restore's replay took a package file out of answer 503 until the next build published them (indexhold.Check,
// Q-ARCH-1534). apk names the index and the status and goes on with the copy in its cache; without one the repository's packages are
// unknown to it, and `apk upgrade` stops (Q-APK-79).
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	dir, ok := indexUnit(repo, it.Path)
	if !ok {
		return nil
	}
	return indexhold.Check(ctx, h, ID, it, dir)
}

// ServeFactsKey implements [formats.ServeFactsKeyer]: the lookup of an index reads whether its directory is withheld in its own statement.
func (f *Format) ServeFactsKey(_ formats.DataPorts, repo formats.RepoRef, p formats.Path) formats.ServeKey {
	dir, ok := indexUnit(repo, p.Path)
	if !ok {
		return formats.ServeKey{}
	}
	return indexhold.Key(dir)
}

var _ formats.ServeFactsKeyer = (*Format)(nil)
