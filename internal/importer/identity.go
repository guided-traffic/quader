package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// An archive is published only when the identity it states is the one the source listed (R-IMP-004, Q-IMP-50): the target takes the
// identity from the archive alone, so another one would be published under a name nobody asked for. The readers are the ones the target
// itself reads a publish with, so the two cannot see different identities. npm's check is tarballManifest.

// nugetIdentity compares the ID and the version of the .nuspec with the listed ones as NuGet does: the ID without regard to case, the
// version by its numbers, so that 1.0 is 1.0.0 and build metadata does not count.
func nugetIdentity(ctx context.Context, name, listed string, f *File) error {
	res, err := nupkg.Inspect(ctx, f.File, f.Size, nupkg.Limits{})
	if err != nil {
		return unreadable(ctx, err)
	}
	m := res.Metadata
	have, herr := version.Parse(m.Version)
	want, werr := version.Parse(listed)
	if !strings.EqualFold(m.ID, name) || herr != nil || werr != nil || !have.Equal(want) {
		return otherIdentity("the .nuspec", m.ID, m.Version, name, listed)
	}
	return nil
}

// collectionIdentity compares the collection_info of the archive's MANIFEST.json with the listed name and version, byte for byte.
func collectionIdentity(ctx context.Context, name, listed string, f *File) error {
	a, err := collection.ReadArchive(ctx, io.NewSectionReader(f.File, 0, f.Size), collection.DefaultLimits())
	if err != nil {
		return unreadable(ctx, err)
	}
	if have := a.Namespace + "." + a.Name; have != name || a.Version != listed {
		return otherIdentity("the MANIFEST.json", have, a.Version, name, listed)
	}
	return nil
}

func otherIdentity(where, name, v, wantName, wantVersion string) error {
	return &ItemError{Code: CodeIdentityMismatch, Detail: fmt.Sprintf("%s names %q %q, the source listed %q %q", where, name, v, wantName, wantVersion)}
}

// unreadable is an archive whose identity the reader cannot give, with the reader's sentence. A run that ended is no fault of the archive.
func unreadable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	detail := err.Error()
	var ce *collection.Error
	if e, ok := errs.As(err); ok {
		detail = e.Detail
	}
	if errors.As(err, &ce) {
		detail = ce.Detail
	}
	return &ItemError{Code: CodeIdentityMismatch, Detail: detail}
}
