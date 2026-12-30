package cargo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/crate"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a remote reads of a .crate it fetched (R-CARGO-015, R-CARGO-023): the line of the index tells the dependencies and the features, but
// not the description, the license, the links and the README, which only the .crate's Cargo.toml and its files hold. The fill reads them
// once from the spooled file, which streams to the client that leads the fetch meanwhile.
//
//	.crate fill ─▶ InspectFill: crate.Read as a publish reads it, then the README, and the stored index file's line
//	                                                                                  ─▶ OnCommit: the version's facts and README
//	                 one a publish would refuse                                       ─▶ the line's facts alone, cargo.unread

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// propUnread marks a remote's .crate that Quader did not read, with the code a publish of it is refused with (formats.PropertyUnread).
const propUnread = "cargo." + formats.PropertyUnread

// filledCrate is the payload of a fetched .crate's inspection: what its Cargo.toml says of the crate, what of it runs at a build, and its README, or the code of the
// publish's refusal for one that is not read.
type filledCrate struct {
	about  crate.About
	code   crate.Code
	readme crate.Readme
	unread string
	// line is the version's line in the index file the remote stores, nil for a version the file does not list.
	line formats.DocumentRead[*upstreamLine]
}

// InspectsFill declares the hook for a .crate, the format's one artifact.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, _, ok := names.ParseCratePath(p.Path)
	return ok && !p.Folder
}

// StreamsFill: the hook refuses nothing the upstream sent, so the .crate reaches the client while it arrives.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill reads the spooled .crate within the bounds of a publish (R-CARGO-007). The path names the crate and the version, and the
// line's cksum bound the bytes already. A .crate a publish would refuse is stored as the upstream sent it: it shows what its line tells and
// carries the property cargo.unread, for which a copy out of the remote is refused (storage.md Q-STOR-2210); so does one the reader did not
// get through within its deadline. A failure of the spool fails the fill.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	name, v, ok := names.ParseCratePath(p.Path)
	if !ok || p.Folder {
		return nil, nil //nolint:nilnil // InspectsFill declares no other path
	}
	fc, err := readFilled(ctx, sp, a.f.limits(), crate.Want{Name: name, Version: v, PathOnly: true})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		code, refused := untrusted.UnreadCode(err)
		switch {
		case refused:
		case errors.Is(err, context.DeadlineExceeded):
			code = errs.CodeCargoInvalidCrate
		default:
			return nil, err
		}
		fc = &filledCrate{unread: code}
	}
	fc.line = storedLine(ctx, rc, name, v)
	return &formats.Inspection{Package: names.Canonical(name), Version: v, Payload: fc}, nil
}

// storedLine reads the line of a version from the index file the remote stores: the commit's transaction reads nothing from the object store
// (R-ARCH-019). A file passed through has no commit to read it for, here as in every format's reader.
func storedLine(ctx context.Context, rc formats.RemoteContext, name, v string) (read formats.DocumentRead[*upstreamLine]) {
	if rc.PassesThrough {
		return read
	}
	st, err := portOf(rc.Data)
	if err != nil {
		read.Err = err
		return read
	}
	doc, sum, found, err := st.StoredIndex(ctx, rc.Repo.NumericID(), names.IndexPath(name), MaxDocumentBytes)
	read.SHA256, read.Err = sum, err
	if err != nil || !found {
		return read
	}
	l, found, err := findLine(doc, name, v)
	if read.Err = err; found {
		l.raw = bytes.Clone(l.raw) // the line, not the file it lies in, waits for the commit
		read.Value = &l
	}
	return read
}

// readFilled reads the .crate for its Cargo.toml and, where that may have a README, a second time for it: only the manifest names the file,
// which may stand before it.
func readFilled(ctx context.Context, sp formats.Spooled, l untrusted.Limits, want crate.Want) (*filledCrate, error) {
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	c, err := crate.Read(ctx, r, l, want)
	if err != nil {
		return nil, err
	}
	again, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = again.Close() }()
	readme, _, err := crate.ReadReadme(ctx, again, l, want, c.Manifest.About.Readme, maxReadme)
	return &filledCrate{about: c.Manifest.About, code: c.Manifest.Code, readme: readme}, err
}

// filled is what the fill read of a .crate; one without a .crate read says nothing of it.
func filled(c formats.CommitEvent) *filledCrate {
	if c.Inspection != nil {
		if fc, ok := c.Inspection.Payload.(*filledCrate); ok {
			return fc
		}
	}
	return &filledCrate{unread: errs.CodeCargoInvalidCrate}
}

// facts are the version's facts: the line's name, version, rust-version and links, which Cargo resolves by, and what the .crate says.
func (fc *filledCrate) facts(line rows.Facts) (facts []byte, readme rows.Readme, err error) {
	a := fc.about
	line.Unread = fc.unread != ""
	line.Description, line.License, line.LicenseFile, line.Keywords = a.Description, a.License, a.LicenseFile, a.Keywords
	line.Categories, line.Authors, line.Homepage = a.Categories, a.Authors, a.Homepage
	line.Documentation, line.Repository = a.Documentation, a.Repository
	line.BuildScripts, line.ProcMacro = fc.code.BuildScripts, fc.code.ProcMacro
	if fc.readme.Text != "" {
		readme = rows.Readme{Text: []byte(fc.readme.Text), Cut: fc.readme.Cut}
		line.ReadmeFile = readmeFileOf(&fc.readme.File, readme)
	}
	facts, err = json.Marshal(line)
	return facts, readme, err
}
