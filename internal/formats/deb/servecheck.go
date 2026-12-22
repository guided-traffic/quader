package deb

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
)

// ServeCheck runs before the core serves a stored item of a local or a virtual repository on any route, /files/ included (R-DEB-032): an
// index file of a suite a restore's replay took a package file out of answers 503 until the suite's next build published
// (indexhold.Check, Q-ARCH-1526, Q-ARCH-1534). apt keeps the lists it has on a 503. Package files are let through: the ones a
// replay took out are in the trash can.
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	key := f.ServeFactsKey(h, repo, formats.Path{Path: it.Path})
	if key.Kind != formats.ServeIndexUnit {
		return nil
	}
	return indexhold.Check(ctx, h, ID, it, key.Package)
}

// ServeFactsKey implements [formats.ServeFactsKeyer]: the rows the item lookup of a download reads with the item (R-ARCH-027). An index
// file of a local or a virtual repository (a path below dists/<suite>/) reads whether the suite's index files are withheld
// (servefacts.IndexUnit); a file of a remote repository that is no index and no release document reads the digest and size its newest
// parsed index lists for the path (servefacts.DebRemote), which the remote adapter's gate announces (R-DEB-022). The zero key is a path
// the check lets through.
func (f *Format) ServeFactsKey(_ formats.DataPorts, repo formats.RepoRef, p formats.Path) formats.ServeKey {
	switch repo.Class {
	case formats.Local, formats.Virtual:
		rest, ok := strings.CutPrefix(p.Path, dirDists+"/")
		suite, _, inSuite := strings.Cut(rest, "/")
		if !ok || !inSuite {
			return formats.ServeKey{}
		}
		return indexhold.Key(suite)
	case formats.Remote:
		if f.Classify(p).Kind != formats.Content || strings.HasPrefix(p.Path, dirDists+"/") {
			return formats.ServeKey{}
		}
		return formats.ServeKey{Kind: formats.ServeDebRemote}
	}
	return formats.ServeKey{}
}

var _ formats.ServeFactsKeyer = (*Format)(nil)
