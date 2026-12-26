package rpm

import (
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a remote passes on sends its clients nowhere else (R-RPM-016, Q-RPM-212): a repomd.xml, or a file below repodata/, that names
// another server for a file is refused, since what a client fetched there would pass the remote's rules, its digests and its log by.
//
//	repomd.xml               ─▶ checkPair: no location with a base or an address, every one a file repodata/ holds
//	repodata/<digest>-<type> ─▶ InspectFill: the scan, while the file streams to the client that leads the fetch
//	repodata/<other>         ─▶ PrepareFill: the scan, before the document is stored
//	primary, primary_zck     ─▶ in the same scan: the text of each is the one repomd.xml states for the list (Q-RPM-216)
//	primary_db, …_db         ─▶ passed on as named: held to their name and checksum like any file, their content not read
//
// The XML lists are examined in both their forms, the zchunk form dnf5 and zypper prefer too (Q-RPM-214); a file in a compression Quader
// does not read is refused (Q-RPM-215). The SQLite form of the lists is no XML, so the scan passes it (Q-RPM-217, H-5022).

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// InspectsFill implements [formats.FillInspector]: every metadata file whose name carries its digest; PrepareFill has the others.
func (a remoteAdapter) InspectsFill(p formats.Path) bool { return a.AddressedByDigest(p) }

// StreamsFill implements [formats.FillStreamer]: a filelists is tens of megabytes, so it reaches the client while it arrives; a refusal
// cuts that answer short, and every later request is told why (Q-REPO-726).
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectFill implements [formats.FillInspector]: the scan of a fetched metadata file (checkAddresses).
func (remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	rp, ok := parsePath(p.Path)
	if !ok || !isMetadataFile(rp) {
		return nil, nil //nolint:nilnil // InspectsFill declares no other path
	}
	md, err := snapshotRepoMD(ctx, rc, rp.root)
	if err != nil {
		return nil, err
	}
	body, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	return nil, checkAddresses(ctx, p.Path, md.Named(rp.location()), body)
}

// checkAddresses refuses a metadata file that sends its clients to another server, 502 with what it names, and a form of primary that is
// not the list; named is what the root's snapshot says of the file.
func checkAddresses(ctx context.Context, p string, named repodata.Named, body io.Reader) error {
	return passedOn(p, repodata.CheckAddresses(untrusted.WithContext(ctx, body), p, named, repodata.DefaultLimits().Bytes))
}

// passedOn is what a client gets where Quader read an upstream's file with err: nil for none, a 502 that names the rule the file breaks,
// or the bound of Quader's it passes. A refusal that says nothing of the file, the memory guard's, stays as it is.
func passedOn(p string, err error) error {
	var own *errs.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repodata.ErrInvalid):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+p+" "+refusedFor(err)+" It is not stored.", errs.WithCause(err))
	case untrusted.IsTooLarge(err):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "Quader refused the upstream's "+p+": "+detailOf(err)+
			". It is not stored.", errs.WithCause(err))
	case errors.As(err, &own):
		return err
	}
	return errs.E(errs.Internal, errs.CodeInternal, "The fetched file cannot be read.", errs.WithCause(err))
}

// refusedFor ends the sentence "The upstream's <file> …" for a metadata file that is not passed on.
func refusedFor(err error) string {
	var foreign *repodata.ForeignAddress
	if errors.As(err, &foreign) {
		return "sends its clients to " + strconv.Quote(truncate(foreign.Address, 200)) +
			" for its files, where Quader checks nothing; a remote passes on only metadata whose files lie below its own URL."
	}
	var broken *repodata.Error
	if errors.As(err, &broken) {
		return "is not one Quader reads: " + broken.Rule + "."
	}
	return "is not one Quader reads: " + detailOf(err) + "."
}
