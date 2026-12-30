package pypi

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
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

// propUnread marks a remote's file whose metadata Quader did not read, or whose metadata names another project or version than its name,
// with the code an upload of it is refused with (formats.PropertyUnread).
const propUnread = "pypi." + formats.PropertyUnread

// filledFile is the payload of a cached file's inspection: its core metadata, or the code of the upload's refusal for a file whose
// metadata is not taken, and the yank the project's stored page lists for the file (Q-PYPI-63).
type filledFile struct {
	meta   dist.Metadata
	unread string
	yank   formats.DocumentRead[pageYank]
}

// InspectsFill declares the hook for a wheel and an sdist; a wheel's .metadata and a project's page are stored as the upstream sent them.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, ok := fileOf(p.Path)
	return ok
}

// StreamsFill: a wheel may be gigabytes (a CUDA build), so it reaches the client while it arrives.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill reads the core metadata of the spooled file within the bounds of an upload (R-ARCH-028). A file whose metadata Quader's
// reader refuses, or whose metadata names another project or version than its file name, is stored as the upstream sent it: the
// page's SHA-256 already bound it, and a remote serves what its upstream serves. Such a file gives its version no facts and carries the
// property pypi.unread, for which a copy out of the remote is refused (storage.md Q-STOR-2210); so does one the reader did not get through
// within its deadline. A failure of the spool fails the fill.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	file, ok := fileOf(p.Path)
	if !ok {
		return nil, nil //nolint:nilnil // InspectsFill declares no other path
	}
	m, err := readDistribution(ctx, sp, file, untrusted.DefaultLimits().Tighten(a.f.Descriptor().Limits))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		code, ok := untrusted.UnreadCode(err)
		switch {
		case ok:
		case errors.Is(err, context.DeadlineExceeded):
			code = errs.CodeInvalidDistribution
		default:
			return nil, err
		}
		return &formats.Inspection{Package: file.Project, Version: file.Version.Canonical(), Payload: &filledFile{
			unread: code, yank: storedYank(ctx, rc, file.Project, pathBase(p.Path)),
		}}, nil
	}
	return &formats.Inspection{Package: file.Project, Version: file.Version.Canonical(), Properties: properties(m), Payload: &filledFile{
		meta: m, yank: storedYank(ctx, rc, file.Project, pathBase(p.Path)),
	}}, nil
}

// inspected is what the fill read of a committed file: its core metadata, or nil and the code of the refusal (unread), "" where nothing
// read the file.
func inspected(c formats.CommitEvent) (meta *dist.Metadata, unread string) {
	if c.Inspection == nil {
		return nil, ""
	}
	ff, ok := c.Inspection.Payload.(*filledFile)
	switch {
	case !ok:
		return nil, ""
	case ff.unread != "":
		return nil, ff.unread
	}
	return &ff.meta, ""
}
