package indexbuild

import "context"

// Catcher catches the replica's copies of the stored configuration up (repository.SnapshotReader.CatchUp).
type Catcher interface {
	// CatchUp returns once what the replica answers from holds every change stored before the call.
	CatchUp(ctx context.Context) error
}

// ReadCurrent runs read, in which a build reads the repository it is for and then the digest of the claims it is named after, between two
// catch-ups (R-REPO-081): before it, so that the build holds the change that asked for it, and after it, so that no name is decided by
// claims older than the digest. A claim stored later asks for a build of its own where the format has a claims hook (Debian, RPM,
// RubyGems); Conda's next build is the one a request asks for. read reports whether there is something to build; the second catch-up is
// left out where there is not.
func ReadCurrent(ctx context.Context, c Catcher, read func(ctx context.Context) (build bool, err error)) error {
	if err := c.CatchUp(ctx); err != nil {
		return err
	}
	if build, err := read(ctx); err != nil || !build {
		return err
	}
	return c.CatchUp(ctx)
}
