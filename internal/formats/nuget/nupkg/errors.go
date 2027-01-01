package nupkg

import (
	"context"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/nuspec"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The reasons of a refusal, kept as the cause of the *errs.Error (see the
// package comment). The reasons of the .nuspec itself are those of package
// nuspec.
var (
	// ErrNotZip: the content is no ZIP archive or its structure is damaged.
	ErrNotZip = errors.New("the content is not a valid ZIP archive")
	// ErrMultiDisk: a split or multi-disk archive.
	ErrMultiDisk = errors.New("a ZIP archive in several parts is not accepted")
	// ErrEncrypted: an entry is encrypted.
	ErrEncrypted = errors.New("an entry of the archive is encrypted")
	// ErrLocalMismatch: what the central directory states of an entry differs from
	// its local header or its data descriptor, or the two readers of the archive
	// would see different entries.
	ErrLocalMismatch = errors.New("the central directory and the local headers disagree")
	// ErrName: an entry name breaks the name rules.
	ErrName = errors.New("an entry name breaks the name rules")
	// ErrDuplicateName: two entries share a name compared case-insensitively.
	ErrDuplicateName = errors.New("two entries share a name")
	// ErrOverlap: the data of two entries overlap.
	ErrOverlap = errors.New("the data of two entries overlap")
	// ErrNoNuspec: no .nuspec at the archive root.
	ErrNoNuspec = errors.New("the archive holds no .nuspec at its root")
	// ErrNuspecCount: several .nuspec files at the archive root.
	ErrNuspecCount = errors.New("the archive holds more than one .nuspec at its root")
	// ErrLimit: a bound on entries, sizes or compression ratio is crossed.
	ErrLimit = errors.New("a bound on the archive is crossed")
	// ErrEntry: an entry cannot be read as its header declares.
	ErrEntry = errors.New("an entry cannot be read as its header declares")
)

func invalid(reason error, detail string, opts ...errs.Option) *errs.Error {
	return nuspec.Invalid(reason, detail, opts...)
}

// pastRatio is the refusal of an entry past Limits.MaxRatio. An operator raises it only where nuget.archive.max_compression_ratio lowers
// it: its default is its maximum.
func (a *Archive) pastRatio(e Entry) *errs.Error {
	name := shorten(e.Name)
	opts := []errs.BoundOption{errs.AtEntry(name)}
	if a.lim.MaxRatio < DefaultMaxRatio {
		opts = append(opts, errs.RaisedBy(errs.RaisedByOperator, "nuget.archive.max_compression_ratio"))
	}
	return invalid(ErrLimit, fmt.Sprintf("entry %q compresses by more than %d:1", name, a.lim.MaxRatio),
		untrusted.PastRatio(a.lim.MaxRatio, e.Size, e.CompressedSize, opts...))
}

// ended is the end of ctx as this package answers it: the reader's own time is a bound crossed like every other, any other end is
// ctx.Err().
func ended(ctx context.Context) error { return asLimit(untrusted.Ended(ctx)) }

// endedBy is [untrusted.EndedBy] likewise.
func endedBy(ctx context.Context, err error) error { return asLimit(untrusted.EndedBy(ctx, err)) }

func asLimit(err error) error {
	b, bounded := errs.BoundOf(err)
	if e, ok := errs.As(err); ok && bounded {
		return invalid(ErrLimit, e.Detail, errs.WithBound(b.Key, b.Limit, b.Value))
	}
	return err
}

func invalidName(detail string) *errs.Error { return invalid(ErrName, detail) }
