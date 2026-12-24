package rubygems

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// What a remote records of a .gem it stores (R-GEMS-015 to R-GEMS-017, R-GEMS-025): the gem read as a push's is (InspectFill), then in the
// fill's transaction the version with the .gem linked, its properties, the file's row with its specification and its line as the
// upstream's info wrote it, and what the version declares (its dependencies and its Ruby, from the specifications of its live files), so
// that the screens, the cleanup rules, the held lines of info and the version's dependencies see a remote's files as a local's. A .gem whose gem the
// upstream's info did not list is recorded with the line its specification gives and the property gem.unchecked (R-GEMS-017). No event is
// recorded and nothing is claimed: no one in Quader published anything. A .rz is kept as a file of no version.
//
//	.gem fill ─▶ InspectFill: gemfile.Read, the file held to its path ─▶ OnCommit: the package, the version, the properties, the row,
//	                                                                               the version's facts

// propUnchecked marks a remote's .gem that nothing held to a checksum before it was stored (R-GEMS-017).
const propUnchecked = "gem.unchecked"

// propUnread marks a remote's .gem that Quader did not read, with the code the reader refused it with (Q-GEMS-42).
const propUnread = "gem.unread"

// filledGem travels from InspectFill to OnCommit as the inspection's payload.
type filledGem struct {
	spec     gemfile.Spec
	specJSON []byte
	// unread is the reader's code for a .gem it refused, "" for one it read; spec and specJSON are then empty.
	unread string
	// part is the last part of the path's file name (names.Full), by which the upstream's index lists the file and the row keeps it.
	part string
}

// InspectsFill implements [formats.FillInspector]: every .gem a remote fetches.
func (remoteAdapter) InspectsFill(p formats.Path) bool { return classifyRemote(p) == pathGem }

// StreamsFill implements [formats.FillStreamer]: a .gem may be large and streams to the client that leads its fetch while it arrives; a
// refusal of the hook aborts that answer.
func (remoteAdapter) StreamsFill(p formats.Path) bool { return classifyRemote(p) == pathGem }

// InspectFill implements [formats.FillInspector] (R-GEMS-004, Q-GEMS-42): the .gem read within the format's bounds after the engine held
// it to its line's checksum. A .gem that is not the file its path names (names.ParseGemPath, servedAs) is 502 upstream_package_mismatch and
// is not stored. One Quader does not read, an old gem whose specification gem build no longer writes, is stored as it came, without a
// version and a row and with the reader's code as its property gem.unread: the client reads it as rubygems.org serves it; at a content
// address it is held to the address first.
func (a remoteAdapter) InspectFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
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
			return &formats.Inspection{Payload: &filledGem{unread: e.Code}}, nil
		}
		return nil, err
	}
	if full.Name != g.Spec.Name || full.Version.String() != g.Spec.Version.String() || !servedAs(full.Platform, g.Spec, sum) {
		if err := names.ReadsBack(g.Spec.Full()); err != nil {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "The upstream's "+gemFile(p.Path)+
				" is not stored: its name reads as another gem's.", errs.WithCause(err))
		}
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The upstream's "+gemFile(p.Path)+" is the gem "+g.Spec.Full().String()+"; it is not stored.")
	}
	specJSON, err := json.Marshal(g.Spec)
	if err != nil {
		return nil, err
	}
	return &formats.Inspection{
		Package: g.Spec.Name, Version: g.Spec.Version.String(), Properties: properties(g.Spec),
		Payload: &filledGem{spec: g.Spec, specJSON: specJSON, part: full.Platform},
	}, nil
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

// ownLine is the line of a filled .gem the stored info file does not list: its specification's, under the last part of its path, with the
// specification's platform as the key platform where that part is a content address (R-GEMS-005).
func ownLine(g *filledGem, checksum string, at time.Time) string {
	l := index.FromSpec(g.spec, checksum, at)
	l.Platform = indexPlatform(g.part)
	if names.Address(g.part) {
		l.BuiltFor = g.spec.Platform
	}
	return l.String()
}

// commitFill records a .gem a remote stored. A .rz records nothing. A .gem Quader does not read gets gem.unread, with
// gem.unchecked where nothing held it either, and no version and no row. A gem whose name the remote holds in another spelling records
// nothing: an upstream serves one spelling per name, so it is a file of a name the upstream renamed.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if classifyRemote(c.Path) != pathGem || c.Inspection == nil {
		return nil
	}
	g, ok := c.Inspection.Payload.(*filledGem)
	if !ok {
		return nil
	}
	if g.unread != "" {
		props := map[string]string{propUnread: g.unread}
		if !heldToLine(c) {
			props[propUnchecked] = "true"
		}
		return c.Packages.SetProperties(ctx, c.Item, props)
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	name, version := g.spec.Name, g.spec.Version.String()
	// The package row lock first, then the fold's row, in the order of a push.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	if held, err := st.LockGem(ctx, tx, c.Repo.ID, names.Fold(name), name); err != nil || held != name {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	vid, err := joinFilled(ctx, c, pkg, live, version)
	if err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	row := rows.File{
		RepoID: c.Repo.ID, Fold: names.Fold(name), Name: name, Version: version, Platform: g.part,
		Size: c.Size, Prerelease: g.spec.Version.Prerelease(), Spec: g.specJSON, State: rows.StateLive, PublishedAt: at,
	}
	copy(row.SHA256[:], c.Digests.SHA256)
	props := properties(g.spec)
	if !heldToLine(c) {
		props[propUnchecked] = "true"
	}
	line, found, err := upstreamLine(ctx, st, tx, c.Repo.ID, listed{name: name, version: version, platform: g.part}, row.SHA256)
	if err != nil {
		return err
	}
	if !found {
		line = ownLine(g, hex.EncodeToString(row.SHA256[:]), at)
	}
	row.Line = line
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	if err := st.PutFile(ctx, tx, row); err != nil {
		return err
	}
	// What the version declares is what its live files declare together, read from the specifications the fills kept: no request to the
	// upstream beyond the .gem's own (R-GEMS-025).
	return st.PutVersionFacts(ctx, tx, int64(vid), c.Repo.ID, names.Fold(name), version)
}

// joinFilled links the .gem to the live version of its string, or creates the version with the .gem as its lead. It returns the version.
func joinFilled(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef, live []formats.VersionRow, version string) (formats.VersionID, error) {
	for _, v := range live {
		if v.Version == version {
			return v.ID, c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0)
		}
	}
	return c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, DisplayVersion: version, LeadItem: &c.Item, CreatedBy: c.Actor})
}

// heldToLine says that the engine held this fill to the checksum its info line announced (BeforeArtifact, ChecksumAlwaysVerified): the
// SHA-256 it verified is the stored one's. It reads the check the fill passed (CommitEvent.Verified), never the stored info file, which
// another request may have refreshed since the gate read it (Q-GEMS-55): a gem nothing held, because the gate announced nothing, is
// unchecked whatever that file says by now.
func heldToLine(c formats.CommitEvent) bool {
	return len(c.Verified.SHA256) == sha256.Size && bytes.Equal(c.Verified.SHA256, c.Digests.SHA256)
}

// upstreamLine is the file's line in the info file the remote stores of its gem, as the upstream wrote it; ok is false when it stores
// none, the file does not list the file, or its line names another checksum than sum, the stored bytes' (Q-GEMS-55): the recorded line is
// the one a client checks the stored .gem against.
func upstreamLine(ctx context.Context, st Store, tx formats.Tx, repoID int64, file listed, sum [sha256.Size]byte) (line string, ok bool, err error) {
	doc, found, err := st.StoredDocument(ctx, tx, repoID, names.InfoPath(file.name), MaxDocumentBytes)
	if err != nil || !found {
		return "", false, err
	}
	raw, l, found, err := findLine(doc, file)
	if err != nil || !found {
		return "", false, nil //nolint:nilerr // a stored file that does not read lists no file; the .gem is recorded with the line of its specification
	}
	return raw, bytes.Equal(checksumOf(l), sum[:]), nil
}
