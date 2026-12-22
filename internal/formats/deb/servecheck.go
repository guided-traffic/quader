package deb

import (
	"context"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// ServeCheck runs before the core serves a stored item of a local or a virtual repository on any route, /files/ included (R-DEB-032,
// Q-ARCH-1526). A restore's replay that takes a package file out of a suite leaves the generation published before the backup, which
// still names it; until the next build published, every index file of the suite answers 503, so no client reads an index that names a
// file the repository does not serve. apt keeps the lists it has on a 503. Package files are let through: the ones a replay took out are
// in the trash can.
//
// The item lookup of the download read the suite's state with the item when the route asked for it ([Format.ServeFactsKey]), so the check
// costs no statement of its own (R-ARCH-027, Q-ARCH-381); it reads through the data port when the facts were not read for its key, and
// keeps no state of its own (R-ARCH-032).
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	key := f.ServeFactsKey(h, repo, formats.Path{Path: it.Path})
	if key.Kind != formats.ServeDebSuite {
		return nil
	}
	withheld := it.Facts.Tombstoned
	if !it.Facts.For(key) {
		st, err := storeOf(h.FormatData(ID))
		if err != nil {
			return err
		}
		if withheld, err = st.IndexWithheld(ctx, repo.ID, key.Package); err != nil {
			return err
		}
	}
	if withheld {
		return errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The indexes of the suite "+key.Package+" are being built again after a restore; try again in a moment.", errs.WithRetryAfter(indexRetryAfter))
	}
	return nil
}

// indexRetryAfter is the Retry-After of a suite whose indexes wait for a build after a restore: a build starts within seconds of the
// first worker (deb.index_delay).
const indexRetryAfter = 5 * time.Second

// ServeFactsKey implements [formats.ServeFactsKeyer]: the rows the item lookup of a download reads with the item (R-ARCH-027). An index
// file of a local or a virtual repository (a path below dists/<suite>/) reads whether the suite's index files are withheld
// (servefacts.DebSuite); a file of a remote repository that is no index and no release document reads the digest and size its newest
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
		return formats.ServeKey{Kind: formats.ServeDebSuite, Package: suite}
	case formats.Remote:
		if f.Classify(p).Kind != formats.Content || strings.HasPrefix(p.Path, dirDists+"/") {
			return formats.ServeKey{}
		}
		return formats.ServeKey{Kind: formats.ServeDebRemote}
	}
	return formats.ServeKey{}
}

var _ formats.ServeFactsKeyer = (*Format)(nil)
