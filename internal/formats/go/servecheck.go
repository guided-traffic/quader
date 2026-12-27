package gomod

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// ServeCheck runs before the core serves a stored item on any route: Go's own addresses, /files/, a signed link and a download link, the
// source of a copy and of a deploy by checksum (formats/go.md R-GO-012, Q-GO-10790). A .zip or .mod of a remote whose policy is require is
// served only with a verified record of the remote's database, which speaks for every stored file of the version (Q-GO-10792); a private
// module, every other policy, path and class pass. It asks no database: the gate of Go's own addresses does (BeforeArtifact).
//
// The settings and the rows are read in one statement of its own per file, and no state is kept (R-ARCH-032): require holds on every
// replica from the moment it is saved.
func (f *Format) ServeCheck(ctx context.Context, h formats.Host, repo formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	if repo.Class != formats.Remote {
		return nil
	}
	c, ok := parse(it.Path)
	if !ok || !c.canonical() || (c.kind != kindZip && c.kind != kindMod) {
		return nil
	}
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return err
	}
	sv, err := st.SumServed(ctx, repo.ID, c.module, c.version)
	if err != nil {
		return err
	}
	if sv.Policy != checksumRequire {
		return nil
	}
	pl := planFrom(sv.Policy, settingsFrom(sv.Database, sv.Private), c.module)
	if pl.private || pl.hasDB && pl.holds(sv.Record) && sv.Record.State == rows.SumVerified && c.recordedIn(sv) {
		return nil
	}
	return notVerified(c, pl)
}

// notVerified is the serve check's refusal: 403 go_not_verified, which says what is missing and what ends it (Q-GO-10791). It holds the
// version back, as populate_not_permitted does on Go's own addresses: a virtual repository goes on past the remote (Q-GO-17100).
func notVerified(c coord, pl sumPlan) error {
	file := "The " + c.what() + " of " + c.module + " " + c.version + " is stored, but "
	if !pl.hasDB {
		return errs.E(errs.Forbidden, errs.CodeGoNotVerified, file+"nothing can verify it, as the remote's integrity.checksumPolicy require "+
			"asks: its go.checksumDatabase names no checksum database. It is served once the setting names one and a download through the "+
			"repository's Go address has had it checked.", errs.WithHeldBack())
	}
	return errs.E(errs.Forbidden, errs.CodeGoNotVerified, file+"the checksum database "+pl.db.Name+" has not verified it, as the remote's "+
		"integrity.checksumPolicy require asks. It is served once a download through the repository's Go address, by a request that may fetch "+
		"from the upstream, has had it checked.", errs.WithHeldBack())
}
