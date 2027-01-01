package app

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/formats/indexbuild"
)

// indexSource is what every format's source of an index build has in common: the repository model of this replica, which the build catches
// up before and after it reads the repository (indexbuild.ReadCurrent).
type indexSource struct{ a *App }

var _ indexbuild.Catcher = indexSource{}

// CatchUp implements [indexbuild.Catcher] with the replica's snapshot: the routing's claims follow the same change log.
func (s indexSource) CatchUp(ctx context.Context) error {
	rd := part[repositoryArea](s.a.parts).snapshot
	if rd == nil {
		return errors.New("index build: this replica has no repository reader")
	}
	return rd.CatchUp(ctx)
}
