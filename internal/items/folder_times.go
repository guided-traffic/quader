package items

import (
	"context"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// FolderRef names a folder by its repository and its path.
type FolderRef struct {
	Repo qname.Repo
	Path string
}

// revisionFolder is a folder the layout of a Conan repository names by a hash (formats/conan.md R-CONAN-005): a recipe revision's, a
// package's below it, or a package revision's.
type revisionFolder struct{ name, version, rrev, packageID, prev string }

// revisionFolderOf reads <name>/<version>/<user>/<channel>/<rrev>[/package/<pkgid>[/<prev>]]; ok is false for any other path.
func revisionFolderOf(path string) (f revisionFolder, ok bool) {
	p := strings.Split(path, "/")
	if (len(p) != 5 && len(p) != 7 && len(p) != 8) || (!isHex(p[4], 32) && !isHex(p[4], 40)) {
		return revisionFolder{}, false
	}
	f = revisionFolder{name: p[0], version: p[1], rrev: p[4]}
	// The version as Quader names it: 1.0, 1.0@team, 1.0@team/stable, "_" standing for no user and no channel.
	if p[2] != "_" {
		f.version += "@" + p[2]
		if p[3] != "_" {
			f.version += "/" + p[3]
		}
	}
	if len(p) > 5 {
		if p[5] != "package" || !isHex(p[6], 40) {
			return revisionFolder{}, false
		}
		f.packageID = p[6]
	}
	if len(p) > 7 {
		if !isHex(p[7], 32) {
			return revisionFolder{}, false
		}
		f.prev = p[7]
	}
	return f, true
}

func isHex(s string, n int) bool {
	return len(s) == n && strings.Trim(s, "0123456789abcdef") == ""
}

// FolderTimes reads the time of the revision each folder holds whose name is a hash, by which a screen tells it from the folders beside it
// (api-and-ui.md R-UI-283): a recipe revision's, a package revision's, and for a package's folder its newest revision's. A folder with a
// name of its own, and a revision that is not complete, are absent. One statement for all folders given, none where no path is such a
// folder's. The caller read the folders already, which decided their read.
func (s *Store) FolderTimes(ctx context.Context, folders []FolderRef) (map[FolderRef]time.Time, error) {
	var p q.FolderRevisionTimesParams
	var asked []FolderRef
	for _, r := range folders {
		f, ok := revisionFolderOf(r.Path)
		if !ok {
			continue
		}
		asked = append(asked, r)
		p.Repos, p.Names, p.Versions = append(p.Repos, r.Repo.String()), append(p.Names, f.name), append(p.Versions, f.version)
		p.Rrevs, p.PackageIds, p.Prevs = append(p.Rrevs, f.rrev), append(p.PackageIds, f.packageID), append(p.Prevs, f.prev)
	}
	if len(asked) == 0 {
		return nil, nil
	}
	out := make(map[FolderRef]time.Time, len(asked))
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.FolderRevisionTimes(ctx, p)
		for _, r := range rows {
			out[asked[r.Ord-1]] = r.RevisedAt.Time.UTC()
		}
		return err
	})
	return out, err
}
