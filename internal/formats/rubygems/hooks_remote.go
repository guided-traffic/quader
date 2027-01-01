package rubygems

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// What a remote records of a .gem it stores (R-GEMS-015 to R-GEMS-017, R-GEMS-025): the gem read as a push's is (InspectFill), then in the
// fill's transaction the version with the .gem linked, its properties, the file's row with its specification and its line as the
// upstream's info wrote it, and what the version declares (its dependencies and its Ruby, from the specifications of its live files), so
// that the screens, the cleanup rules, the held lines of info and the version's dependencies see a remote's files as a local's. A .gem whose gem the
// upstream's info did not list is recorded with the line its specification gives and the property gem.unchecked (R-GEMS-017). A .gem Quader
// does not read is a version like any other, by what its path says: its row says that it was not read, so a block, the report and the
// cleanup rules reach it, and no document Quader writes lists it (Q-GEMS-2010). No event is recorded and nothing is claimed: no one in
// Quader published anything. A .rz is kept as a file of no version.
//
//	.gem fill ─▶ InspectFill: gemfile.Read, the file held to its path ─▶ OnCommit: the package, the version, the properties, the row,
//	                                                                               the version's facts
//	                          its line in the stored info file         ─▶ OnCommit: the row's line, while the file is the same one
//	                                                                               (R-ARCH-019)

// propUnchecked marks a remote's .gem that nothing held to a checksum before it was stored (R-GEMS-017).
const propUnchecked = "gem.unchecked"

// propUnread marks a remote's .gem that Quader did not read, with the code the reader refused it with (Q-GEMS-42).
const propUnread = "gem." + formats.PropertyUnread

// filledGem travels from InspectFill to OnCommit as the inspection's payload.
type filledGem struct {
	spec     gemfile.Spec
	specJSON []byte
	// unread is the reader's code for a .gem it refused, "" for one it read; spec and specJSON are then empty.
	unread string
	// full is what the path names: the gem, the version and the last part of the file name, by which the upstream's index lists the file and
	// the row, the version and the properties keep it. A .gem that was read is held to it, one that was not is known by it alone.
	full names.Full
	// info is what the info file the remote stores says of the file.
	info formats.DocumentRead[listedGem]
}

// listedGem is what a stored info file says of a .gem: its line, "" where the file lists none of these bytes, and whether the file, one
// that reads, names no file of the version at all (R-REPO-079).
type listedGem struct {
	line     string
	unlisted bool
}

// InspectsFill implements [formats.FillInspector]: every .gem a remote fetches.
func (remoteAdapter) InspectsFill(p formats.Path) bool { return classifyRemote(p) == pathGem }

// StreamsFill implements [formats.FillStreamer]: a .gem may be large and streams to the client that leads its fetch while it arrives; a
// refusal of the hook aborts that answer.
func (remoteAdapter) StreamsFill(p formats.Path) bool { return classifyRemote(p) == pathGem }

// InspectFill implements [formats.FillInspector] (R-GEMS-004, Q-GEMS-42): the .gem read within the format's bounds after the engine held
// it to its line's checksum. A .gem that is not the file its path names (names.ParseGemPath, servedAs, hyphenated) is 502 upstream_package_mismatch and
// is not stored. One Quader does not read, outside the reader's bounds or grammar, is stored as it came, as the version its path names and
// with the reader's code as its property gem.unread (Q-GEMS-2010): the client reads it as rubygems.org serves it; at a content address it is
// held to the address first.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	if classifyRemote(p) != pathGem {
		return nil, nil
	}
	body, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	full, _ := names.ParseGemPath(p.Path)
	sum := sp.Digests().SHA256
	g, err := gemfile.Read(ctx, body, a.f.limits())
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Unprocessable {
			if names.Address(full.Platform) && !addresses(full.Platform, sum) {
				return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
					"The upstream's "+gemFile(p.Path)+" is not the file its content address names; it is not stored.")
			}
			code, _ := untrusted.UnreadCode(err)
			return &formats.Inspection{Payload: &filledGem{unread: code, full: full, info: listedUpstream(ctx, rc, full, sum)}}, nil
		}
		return nil, err
	}
	same := full.Version.String() == g.Spec.Version.String() && servedAs(full.Platform, g.Spec, sum)
	if full.Name != g.Spec.Name || !same && !hyphenated(full, g.Spec) {
		if err := names.ReadsBack(g.Spec.Full()); err != nil {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The upstream's "+gemFile(p.Path)+
				" is not stored: its name reads as another gem's.", errs.WithCause(errors.New(err.Error()))) // another gem, no reader's refusal
		}
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The upstream's "+gemFile(p.Path)+" is the gem "+g.Spec.Full().String()+"; it is not stored.")
	}
	specJSON, err := json.Marshal(g.Spec)
	if err != nil {
		return nil, err
	}
	filled := &filledGem{spec: g.Spec, specJSON: specJSON, full: full, info: listedUpstream(ctx, rc, full, sum)}
	return &formats.Inspection{Package: full.Name, Version: full.Version.String(), Properties: properties(filled.listedAs()), Payload: filled}, nil
}

// hyphenated reports whether full is how an upstream lists the pure gem of the specification whose version the gem writes with a hyphen:
// 1.0.0-beta.1, which RubyGems reads as 1.0.0.pre.beta.1. A line of the compact index ends its version at the first hyphen, so the file is
// one of the version 1.0.0 whose last part is beta.1, to every reader of the line and of the path (Q-GEMS-52540). A last part that is a
// content address is no rest of a version.
func hyphenated(full names.Full, s gemfile.Spec) bool {
	if s.Platform != gemver.Ruby || full.Platform == gemver.Ruby || names.Address(full.Platform) {
		return false
	}
	v, err := gemver.Parse(full.Version.String() + "-" + full.Platform)
	return err == nil && v.String() == s.Version.String()
}

// listedAs is the specification with the version the path and the line name, which is the specification's own but for a hyphenated file. The
// row keeps the specification as it was read.
func (g *filledGem) listedAs() gemfile.Spec {
	s := g.spec
	s.Version = g.full.Version
	return s
}

// servedAs reports whether part may end the file name of a .gem of the specification and the SHA-256 sum (R-GEMS-004, Q-GEMS-63): the
// specification's platform, that platform exactly as the specification itself wrote it, by which rubygems.org names the file, or, for a
// gem that is not pure, the content address of its bytes.
func servedAs(part string, s gemfile.Spec, sum []byte) bool {
	return part == s.Platform || part == s.OriginalPlatform || s.Platform != gemver.Ruby && addresses(part, sum)
}

// addresses reports whether part is the content address of the bytes of the SHA-256 sum.
func addresses(part string, sum []byte) bool {
	return names.Address(part) && strings.HasPrefix(hex.EncodeToString(sum), part)
}

// ownLine is the line of a filled .gem the stored info file does not list: its specification's under the last part of its path (specLine),
// as a push writes it. Of a .gem Quader did not read it is the path's facts and the checksum; the row keeps it and nothing serves it.
func ownLine(g *filledGem, checksum string, at time.Time) string {
	if g.unread != "" {
		return index.InfoLine{
			Version: g.full.Version.String(), Platform: indexPlatform(g.full.Platform), Checksum: checksum, CreatedAt: at.UTC().Format(time.RFC3339),
		}.String()
	}
	return specLine(g.listedAs(), g.full.Platform, checksum, at)
}

// properties are the item properties of a filled .gem: those of the specification under the version of its path, or, for a .gem Quader did not read, gem.unread and the
// name and the version of its path; gem.unchecked where nothing held the .gem.
func (g *filledGem) properties(c formats.CommitEvent) map[string]string {
	props := map[string]string{propUnread: g.unread, propName: g.full.Name, propVersion: g.full.Version.String()}
	if g.unread == "" {
		props = properties(g.listedAs())
	}
	if !heldToLine(c) {
		props[propUnchecked] = "true"
	}
	return props
}

// row is the row of a filled .gem without its line, published at at.
func (g *filledGem) row(c formats.CommitEvent, at time.Time) rows.File {
	r := rows.File{
		RepoID: c.Repo.ID, Fold: keyOf(c.Repo.Class, g.full.Name), Name: g.full.Name, Version: g.full.Version.String(), Platform: g.full.Platform,
		Size: c.Size, Prerelease: g.full.Version.Prerelease(), Spec: g.specJSON, State: rows.StateLive, PublishedAt: at,
	}
	if g.unread != "" {
		r.Spec, r.Unread = []byte(rows.NoSpec), true
	}
	copy(r.SHA256[:], c.Digests.SHA256)
	return r
}

// commitFill records a .gem a remote stored, one Quader did not read as the version its path names (Q-GEMS-2010). A .rz records nothing.
// The gem is the name as the path writes it: another spelling of it is another gem of the remote (R-GEMS-003).
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if classifyRemote(c.Path) != pathGem || c.Inspection == nil {
		return nil
	}
	g, ok := c.Inspection.Payload.(*filledGem)
	if !ok {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	name, version := g.full.Name, g.full.Version.String()
	// The info file's row before the gem's, as the file's own fill takes them: that fill waits for this one and then finds the version.
	listed, err := g.info.Of(st.HoldDocumentDigest(ctx, tx, c.Repo.ID, names.InfoPath(name)))
	if err != nil {
		return err
	}
	// The package row lock, then the gem's row, in the order of a push.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	key := keyOf(c.Repo.Class, name)
	if _, err := st.LockGem(ctx, tx, c.Repo.ID, key, name); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, g.properties(c)); err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	vid, err := joinFilled(ctx, c, pkg, live, version, listed.unlisted)
	if err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	if c.Reread {
		if at, err = storedSince(ctx, st, tx, c.Repo, g.full, at); err != nil {
			return err
		}
	}
	row := g.row(c, at)
	row.Line = filledLine(g, listed.line, row)
	if err := st.PutFile(ctx, tx, row); err != nil {
		return err
	}
	// What the version declares is what its live files declare together, read from the specifications the fills kept: no request to the
	// upstream beyond the .gem's own (R-GEMS-025).
	return st.PutVersionFacts(ctx, tx, int64(vid), c.Repo.ID, key, version)
}

// storedSince is when the live file the remote holds was recorded, which a second read of it does not change (CommitEvent.Reread); at for one
// without a row.
func storedSince(ctx context.Context, st Store, tx formats.Tx, repo formats.RepoRef, full names.Full, at time.Time) (time.Time, error) {
	held, err := st.Files(ctx, tx, repo.ID, keyOf(repo.Class, full.Name))
	if err != nil {
		return at, err
	}
	for _, f := range held {
		if f.State == rows.StateLive && f.Version == full.Version.String() && f.Platform == full.Platform {
			return f.PublishedAt, nil
		}
	}
	return at, nil
}

// filledLine is the line the row of a filled .gem keeps: line, the upstream's own, where its stored info file lists these bytes and the
// database takes it as it stands, else ownLine's. It is never cleaned, because a client compares a line with its .gem (Q-ARCH-1596).
func filledLine(g *filledGem, line string, row rows.File) string {
	if line == "" || !storedtext.Text(line) {
		line = ownLine(g, hex.EncodeToString(row.SHA256[:]), row.PublishedAt)
	}
	return line
}

// joinFilled links the .gem to the live version of its string, or creates the version with the .gem as its lead, unlisted where the info
// file names it no more; a version there is has its mark from the file's own fill. It returns the version.
func joinFilled(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, version string, unlisted bool) (formats.VersionID, error) {
	for _, v := range live {
		if v.Version == version {
			return v.ID, c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0)
		}
	}
	return c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: version, DisplayVersion: version, LeadItem: &c.Item, CreatedBy: c.Actor, Unlisted: unlisted,
	})
}

// heldToLine says that the engine held this fill to the checksum its info line announced (BeforeArtifact, ChecksumAlwaysVerified): the
// SHA-256 it verified is the stored one's. It reads the check the fill passed (CommitEvent.Verified), never the stored info file, which
// another request may have refreshed since the gate read it (Q-GEMS-55): a gem nothing held, because the gate announced nothing, is
// unchecked whatever that file says by now.
func heldToLine(c formats.CommitEvent) bool {
	return len(c.Verified.SHA256) == sha256.Size && bytes.Equal(c.Verified.SHA256, c.Digests.SHA256)
}

// listedUpstream is what the info file the remote stores of a gem says of the .gem that full names. Its line counts only where it names the
// checksum sum, the stored bytes' (Q-GEMS-55): the recorded line is the one a client checks the stored .gem against. Without a stored file,
// or with one that does not read, it says nothing.
func listedUpstream(ctx context.Context, rc formats.RemoteContext, full names.Full, sum []byte) (read formats.DocumentRead[listedGem]) {
	if rc.PassesThrough {
		return read
	}
	st, err := portOf(rc.Data)
	if err != nil {
		read.Err = err
		return read
	}
	doc, digest, found, err := st.StoredDocument(ctx, rc.Repo.NumericID(), names.InfoPath(full.Name), MaxDocumentBytes)
	read.SHA256, read.Err = digest, err
	if err != nil || !found {
		return read
	}
	raw, l, found, named, err := findFile(doc, listed{name: full.Name, version: full.Version.String(), platform: full.Platform})
	if err != nil {
		return read // no file it lists can be told: the .gem is recorded with the line of its specification
	}
	if found && bytes.Equal(checksumOf(l), sum) {
		read.Value.line = raw
	}
	read.Value.unlisted = !named
	return read
}
