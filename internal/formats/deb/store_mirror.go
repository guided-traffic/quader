package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// MirrorStore is the part of the data port that the mirror's lister reads (R-DEB-024, Mirror discovery): the package names and
// files its parsed indexes list in the scope of a pass, and the step that brings the release documents and the indexes of the scope
// into the cache and into rows.
type MirrorStore interface {
	// MirrorIndexes judges the releases of the scope's suites (Q-DEB-91, Q-DEB-182): it fetches each release document through the pass's
	// upstream, verifies it against the current keys and lists the indexes the scope names that it lists, the package lists before the
	// translations and the dep11 and cnf files. notes say which suite or index is left out (suite_unavailable, release_unverified, release_expired, release_rollback, index_unlisted).
	MirrorIndexes(ctx context.Context, up discover.Upstream, scope rows.MirrorScope) (list []rows.MirrorIndex, notes []string, err error)
	// MirrorReadIndex keeps one index in every variant its release lists and parses it into rows, from the cursor where an earlier read of
	// the same file was cut. note says why the release does not count or does not list it any more.
	MirrorReadIndex(ctx context.Context, up discover.Upstream, scope rows.MirrorScope, ix rows.MirrorIndex) (note string, err error)
	// MirrorNames lists the distinct package names that the parsed indexes of the scope list, in byte order after the cursor, at
	// most limit.
	MirrorNames(ctx context.Context, scope rows.MirrorScope, after string, limit int) ([]string, error)
	// MirrorEntries lists the files the parsed indexes of the scope list for a package name: the plan of a pass.
	MirrorEntries(ctx context.Context, scope rows.MirrorScope, name string) ([]rows.Entry, error)
}
