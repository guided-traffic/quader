package deb

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
)

// BuildStore is the part of the data port that the index builder reads and writes (R-DEB-010 to R-DEB-014): the suites of a
// repository, the inputs of a build in one snapshot and the record of a generation. Built by the work package of the index builder.
type BuildStore interface {
	// Suites lists the suites of a repository with their state: the index state read of R-DEB-014.
	Suites(ctx context.Context, repoID int64) ([]rows.Suite, error)
	// WaitPublished returns the suite once its built_seq has reached seq, or with the state it has reached after max
	// (deb.index_wait_max) or as soon as no build can bring seq before: the waitFor of R-DEB-014. found is false for a suite the repository does not have.
	WaitPublished(ctx context.Context, repoID int64, suite string, seq int64, max time.Duration) (s rows.Suite, found bool, err error)
	// DueSuites names the suites a build is for: those whose change_seq exceeds their built_seq, every suite when full (R-DEB-010).
	DueSuites(ctx context.Context, repoID int64, full bool) ([]string, error)
	// SuiteInputs reads one suite in the build's REPEATABLE READ snapshot tx: its row, its generations and the keys of the files it
	// lists, never their control data (R-DEB-010). due is false for a suite that another build published meanwhile or that is gone.
	SuiteInputs(ctx context.Context, tx formats.Tx, repoID int64, suite string, full bool) (in rows.BuildSuite, due bool, err error)
	// IndexEntries reads the paragraphs of the files among items that are live, by item id: a batch of an index a build writes, outside
	// its snapshot (R-DEB-010). A file removed since the snapshot is missing. A build never reads a package file.
	IndexEntries(ctx context.Context, repoID int64, items []int64) (map[int64]rows.IndexEntry, error)
	// RecordGeneration writes a build's own rows in the publication's transaction: the deb_generations row, the previous generation
	// marked superseded, the generations retention gave up deleted, and built_seq, generation, release_date, published_at and state
	// of the suite, each only while the suite's built_seq is still below the change_seq the build read
	// (rows.GenerationRecord.ReadSeq). applied is false when a newer build has published already; the caller then returns
	// items.ErrSuperseded from its commit function.
	RecordGeneration(ctx context.Context, tx formats.Tx, in rows.GenerationRecord) (applied bool, err error)
	// IndexHold reports whether the index files of a suite are not served until its next build, because a restore's replay took a file
	// out that they name (R-DEB-032, Q-ARCH-1534).
	indexhold.Port
	// FailBuild records that a build published nothing for a suite: state failed with the reason, the generation kept (R-DEB-010).
	FailBuild(ctx context.Context, in rows.BuildFailure) error
}
