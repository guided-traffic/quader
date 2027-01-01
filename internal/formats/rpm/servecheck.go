package rpm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
)

// indexUnit is the root whose published metadata a path of a local or a virtual repository belongs to, the unit of an index build
// (R-RPM-012); ok is false for a package file, for repomd.xml.key, which no build writes, and for a remote, whose metadata are its
// upstream's.
func indexUnit(repo formats.RepoRef, path string) (root string, ok bool) {
	rp, ok := parsePath(path)
	if repo.Class == formats.Remote || !ok || rp.kind != kindRepodata || rp.file == RepoMDKey {
		return "", false
	}
	return rp.root, true
}

// ServeCheck runs before the core serves a stored item of a local or a virtual repository on any route, /files/ included: every file
// below the repodata/ of a root a restore's replay took a package file out of answers 503 until the next build published the root
// (indexhold.Check, Q-ARCH-1534). Each client names repomd.xml and that the server had none for it: dnf stops, dnf5 and zypper go on
// without the repository or with the copy they hold (Q-RPM-203).
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	root, ok := indexUnit(repo, it.Path)
	if !ok {
		return nil
	}
	return indexhold.Check(ctx, h, ID, it, root)
}

// ServeFactsKey implements [formats.ServeFactsKeyer]: the lookup of a metadata file reads whether its root is withheld in its own
// statement, and that of a remote's package file what the repository knows of it (servefacts.RPMRemote), which the remote adapter's gate
// announces and the delivery rules decide by (R-RPM-016).
func (f *Format) ServeFactsKey(repo formats.RepoRef, p formats.Path) formats.ServeKey {
	if repo.Class == formats.Remote && isPackagePath(p) {
		return formats.ServeKey{Kind: formats.ServeRPMRemote}
	}
	root, ok := indexUnit(repo, p.Path)
	if !ok {
		return formats.ServeKey{}
	}
	return indexhold.Key(root)
}

var _ formats.ServeFactsKeyer = (*Format)(nil)
