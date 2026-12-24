package rpm

import (
	"context"
	"errors"
	"io"
	"slices"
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
//
// A file in a compression Quader does not read is passed on unexamined unless the root's repomd.xml names it as a list of packages;
// the zchunk forms of those lists are such files (H-4987).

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
	entries, err := snapshotEntries(ctx, rc, rp)
	if err != nil {
		return nil, err
	}
	body, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	return nil, checkAddresses(ctx, p.Path, entries, body)
}

// checkAddresses refuses a metadata file that sends its clients to another server, 502 with what it names; entries are what the root's
// snapshot says of the file.
func checkAddresses(ctx context.Context, p string, entries []repodata.UpstreamData, body io.Reader) error {
	listed := slices.ContainsFunc(entries, func(d repodata.UpstreamData) bool {
		return d.Type == repodata.Primary.Type() || d.Type == repodata.Filelists.Type() || d.Type == repodata.Other.Type()
	})
	err := repodata.CheckAddresses(untrusted.WithContext(ctx, body), p, listed, repodata.DefaultLimits().Bytes)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repodata.ErrInvalid):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+p+" "+refusedFor(err)+" It is not stored.", errs.WithCause(err))
	case untrusted.IsTooLarge(err):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "Quader refused the upstream's "+p+": "+detailOf(err)+
			". It is not stored.", errs.WithCause(err))
	}
	return errs.E(errs.Internal, errs.CodeInternal, "The fetched metadata file cannot be read.", errs.WithCause(err))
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
