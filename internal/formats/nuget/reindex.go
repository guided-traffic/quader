package nuget

import (
	"context"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// StoredPackages reads the stored packages of a local repository for the reindex (formats/nuget.md R-NUGET-025, Q-NUGET-182): every
// package is read by readLocal, the reading of a push, within the replica's archive bounds, so what a fix of the reader changes is what
// the reindex writes. The composition root gives it to the data port's job.
func StoredPackages(cfg config.NuGet) rows.PackageReader {
	return storedPackages{lim: archiveLimitsOf(cfg.Archive)}
}

type storedPackages struct{ lim nupkg.Limits }

// ReadPackage implements rows.PackageReader. A package the reader refuses today (an archive or a .nuspec its rules no longer accept,
// a symbol package, an ID or a range the rules refuse) answers an error that wraps rows.ErrRefused.
func (s storedPackages) ReadPackage(ctx context.Context, ra io.ReaderAt, size int64) (rows.PackageFacts, error) {
	in, err := readLocal(ctx, ra, size, s.lim)
	if err != nil {
		if refused(err) {
			return rows.PackageFacts{}, errors.Join(rows.ErrRefused, err)
		}
		return rows.PackageFacts{}, err
	}
	return in.facts()
}

// refused reports whether err is a refusal of the package's content, the 400 a push of the same bytes would answer.
func refused(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.Invalid
}
