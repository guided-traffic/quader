package ollama

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Inspect reads a manifest or a tag item the upload pipeline stores, within the limits of R-OLL-004, and names its package. A blob is
// opaque bytes and is not read. The push handler has read the manifest already; this is the pipeline's own bound on what it stores.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	name, kind, tail, ok := splitLayout(in.Path.Path)
	if !ok || kind == dirBlobs || tail == "" {
		return nil, nil
	}
	r, err := in.Body.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := untrusted.ReadAll(r, MaxManifestBytes+1)
	if err != nil {
		if untrusted.IsTooLarge(err) {
			return nil, tooLarge(errs.WithCause(err))
		}
		return nil, err
	}
	// The pipeline's type is the client's Content-Type; a type that is none of the format's is read as either.
	types := []string{TypeModel, TypeList}
	if mt, err := MediaTypeOf(in.MediaType); err == nil {
		types = []string{mt}
	}
	var first error
	for _, mt := range types {
		if _, err := parseCharged(ctx, data, mt); err == nil {
			return &formats.Inspection{Package: name}, nil
		} else if untrusted.NoRoom(err) {
			return nil, err
		} else if first == nil {
			first = err
		}
	}
	return nil, first
}
