package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// A distribution file a remote caches says what it is in its own core metadata, which the screens, the scans and the version's facts read
// as they read an upload's (R-PYPI-013, R-PYPI-005). The fill reads it from the spooled file before the commit; the file streams to the
// client that leads the fetch meanwhile, and the hook runs before its last bytes go out.

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// fillMetadata is the payload of a cached file's inspection: its core metadata.
type fillMetadata struct{ meta dist.Metadata }

// InspectsFill declares the hook for a wheel and an sdist; a wheel's .metadata and a project's page are stored as the upstream sent them.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, ok := fileOf(p.Path)
	return ok
}

// StreamsFill: a wheel may be gigabytes (a CUDA build), so it reaches the client while it arrives.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill reads the core metadata of the spooled file within the bounds of an upload (R-ARCH-028). A file whose metadata Quader's
// reader refuses, or whose metadata names another project or version than its file name, is stored as the upstream sent it with no
// inspection: the page's SHA-256 already bound it, and a remote serves what its upstream serves; such a version has no facts.
func (a remoteAdapter) InspectFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	file, ok := fileOf(p.Path)
	if !ok {
		return nil, nil //nolint:nilnil // InspectsFill declares no other path
	}
	m, err := readDistribution(ctx, sp, file, untrusted.DefaultLimits().Tighten(a.f.Descriptor().Limits))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, nil //nolint:nilnil,nilerr // no inspection: the file is stored as it came and described by its name
	}
	return &formats.Inspection{Package: file.Project, Version: file.Version.Canonical(), Properties: properties(m), Payload: &fillMetadata{meta: m}}, nil
}

// inspectedMetadata is the core metadata the fill read of a committed file, nil when it read none.
func inspectedMetadata(c formats.CommitEvent) *dist.Metadata {
	if c.Inspection == nil {
		return nil
	}
	if fm, ok := c.Inspection.Payload.(*fillMetadata); ok {
		return &fm.meta
	}
	return nil
}
