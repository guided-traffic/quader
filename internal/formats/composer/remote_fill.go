package composer

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/archive"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a remote reads of an archive it fetched (R-COMPOSER-016, R-COMPOSER-025): the upstream's entry tells everything the version page
// shows except the README, which only the archive holds. The fill reads it once from the spooled zip, which streams to the client that leads
// the fetch meanwhile. A tar archive is not read. The entry is read here too, from the document the remote stores: the commit's transaction
// reads nothing from the object store (R-ARCH-019).
//
//	archive fill ─▶ InspectFill: the stored document's entry of the archive       ─▶ OnCommit: the version, while the document is the same one
//	                 the zip's composer.json and the README it names              ─▶ the version's README
//	                 a zip Quader's reader refuses                                ─▶ composer.unread

var (
	_ formats.FillInspector       = remoteAdapter{}
	_ formats.FillStreamer        = remoteAdapter{}
	_ formats.StagedFillInspector = remoteAdapter{}
)

// propUnread marks a remote's zip archive that Quader's reader refused, with the code an upload of it is refused with
// (formats.PropertyUnread).
const propUnread = "composer." + formats.PropertyUnread

// filledArchive is the payload of a fetched archive's inspection: its README, or the code of the reader's refusal, and its entry in the
// document the remote stores.
type filledArchive struct {
	readme rows.Readme
	unread string
	entry  formats.DocumentRead[listedEntry]
}

// listedEntry is the entry a document lists for an archive's address; found is false for one it does not list.
type listedEntry struct {
	entry remoteEntry
	found bool
}

// InspectsFill declares the hook for every archive: the entry of each is read there.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, ok := parseDistPath(p.Path)
	return ok && !p.Folder
}

// InspectsStagedFill: no byte of a tar archive is read, so one above one part is staged (storage.md R-STOR-118).
func (remoteAdapter) InspectsStagedFill(p formats.Path) bool {
	addr, ok := parseDistPath(p.Path)
	return ok && addr.typ != distZip
}

// StreamsFill: the hook refuses nothing the upstream sent, so the archive reaches the client while it arrives.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill reads the archive's entry and the spooled zip, the zip within the bounds of an upload (R-COMPOSER-010). One Quader's reader
// refuses is stored as the upstream sent it and carries the property composer.unread, for which a copy out of the remote is refused
// (storage.md Q-STOR-2210); so does one the reader did not get through within its deadline. An archive without a composer.json where
// Composer looks is read and has no README: an upstream writes its entries itself. A failure of the spool fails the fill.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	addr, ok := parseDistPath(p.Path)
	if !ok || p.Folder {
		return nil, nil //nolint:nilnil // InspectsFill declares no other path
	}
	fa := &filledArchive{entry: a.f.storedEntry(ctx, rc, addr)}
	if addr.typ != distZip {
		return &formats.Inspection{Package: addr.name, Payload: fa}, nil
	}
	var err error
	if fa.readme, err = a.f.readFilled(ctx, sp); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		code, refused := untrusted.UnreadCode(err)
		switch {
		case refused:
		case errors.Is(err, context.DeadlineExceeded):
			code = errs.CodeComposerInvalidArchive
		default:
			return nil, err
		}
		fa.unread = code
	}
	return &formats.Inspection{Package: addr.name, Payload: fa}, nil
}

// storedEntry reads the entry of an archive's address in the document the remote stores of its package.
func (f *Format) storedEntry(ctx context.Context, rc formats.RemoteContext, addr distAddr) (read formats.DocumentRead[listedEntry]) {
	if rc.PassesThrough {
		return read
	}
	st, err := portOf(rc.Data)
	if err != nil {
		read.Err = err
		return read
	}
	doc, sum, found, err := st.StoredDocument(ctx, rc.Repo.NumericID(), documentPath(addr.name, addr.dev), MaxDocumentBytes)
	read.SHA256, read.Err = sum, err
	if err == nil && found {
		read.Value.entry, read.Value.found, read.Err = f.entryIn(ctx, doc, addr)
	}
	return read
}

// readFilled reads the README of a fetched zip; the zero Readme for a zip without a composer.json where Composer looks.
func (f *Format) readFilled(ctx context.Context, sp formats.Spooled) (rows.Readme, error) {
	lim := f.limits()
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	ra, err := sp.ReaderAt()
	if err != nil {
		return rows.Readme{}, err
	}
	data, _, err := archive.ComposerJSON(ctx, ra, sp.Size(), lim)
	if errors.Is(err, archive.ErrNoComposerJSON) {
		return rows.Readme{}, nil
	}
	if err != nil {
		return rows.Readme{}, err
	}
	return readReadme(ctx, ra, sp.Size(), lim, data)
}

// filled is what the fill read of an archive and of its entry.
func filled(c formats.CommitEvent) *filledArchive {
	if c.Inspection != nil {
		if fa, ok := c.Inspection.Payload.(*filledArchive); ok {
			return fa
		}
	}
	return &filledArchive{}
}

// properties are the properties of a remote's archive.
func (fa *filledArchive) properties(name, version, normalized string) map[string]string {
	props := map[string]string{"composer.name": name, "composer.version": version, "composer.versionNormalized": normalized}
	if fa.unread != "" {
		props[propUnread] = fa.unread
	}
	return props
}

// rereadFill records what a second read of a stored archive found (CommitEvent.Reread, storage.md Q-STOR-8750): the archive's properties and
// the README of its version, whose entry the row keeps. The upstream may list the version no longer, so its document is not read. An earlier
// archive of a dev version whose branch moved changes no row.
func rereadFill(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, addr distAddr) error {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, addr.name, addr.name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, r := range live {
		if versionSegment(r.Version) != addr.version {
			continue
		}
		fa, normalized := filled(c), normalizedOf(r.Version)
		if err := c.Packages.SetProperties(ctx, c.Item, fa.properties(addr.name, r.Version, normalized)); err != nil {
			return err
		}
		return st.SetRemoteReadme(ctx, tx, c.Repo.ID, addr.name, normalized, [32]byte(c.Digests.SHA256), fa.readme)
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The stored file "+c.Path.Path+" is no version the remote holds.")
}
