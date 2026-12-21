package gomod

import (
	"context"
	"io"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/gomodfile"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/modzip"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// A remote's .zip and .mod are read before they are stored (R-GO-010): the zip by the rules of a module zip within the hash pass's bounds
// (R-GO-005, Q-GO-24), the .mod as a go.mod of the module. What the fill read reaches OnCommit (commitFill), which gives the version its
// rows. The zip streams to the client that leads the fetch while it arrives and the hook reads the spooled whole before the engine's
// withheld tail (the last 64 KiB) goes out, so a zip the hook refuses never completes (Q-GO-46); a .mod is held until the hook took it.
//
//	upstream ─▶ spool ─┬─▶ leader's client: every byte but the last 64 KiB as it arrives
//	                   └─▶ end of the body: InspectFill (modzip.Read, h1:, checkRecorded) ─▶ accepted: the tail, the commit
//	                                                                                     ─▶ refused: the client's answer cut, 502 to the rest

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// fillFile is the payload of a remote's fill: what the zip or the .mod says of the version.
type fillFile struct {
	// m is the zip read, nil for a .mod.
	m *modzip.Module
	// facts is the JSON of the version's attributes (R-GO-005).
	facts []byte
	// props are the item's properties.
	props map[string]string
}

// InspectsFill declares the hook for a canonical version's .zip and .mod; a document is read by PrepareFill.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	c, ok := parse(p.Path)
	return ok && c.canonical() && (c.kind == kindZip || c.kind == kindMod)
}

// StreamsFill: a module zip may be hundreds of megabytes, so it reaches the client that leads the fetch while it arrives (Q-GO-46). Its
// rules and its h1: hash are read from the spooled whole, not in stream order: a zip's central directory at its end is what names its
// files, and a local header before it may say otherwise.
func (remoteAdapter) StreamsFill(p formats.Path) bool {
	c, ok := parse(p.Path)
	return ok && c.kind == kindZip
}

// InspectFill reads the spooled file (R-GO-010). A zip the rules of R-GO-005 refuse is 502 upstream_error and nothing is stored; so is a
// zip that holds what the go command leaves out of a module zip (folder entries, a vendor folder, a nested module), which a publish would
// write anew (Q-GO-23): a remote stores the upstream's bytes or nothing, never a zip of another h1: hash than the one go.sum names. A
// .mod that is no go.mod of the module is refused the same. The h1: hash of either must be the one the remote recorded of the version
// (checkRecorded, R-GO-012).
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	c, ok := parse(p.Path)
	if !ok || !c.canonical() {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "go: a remote inspects a version's .zip and .mod only")
	}
	lim := a.f.limits()
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	if c.kind == kindMod {
		return inspectMod(ctx, rc, c, sp)
	}
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	m, err := modzip.Read(ctx, ra, sp.Size(), c.module, c.version, lim)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, upstreamRefused(c, "no module zip", refusal(err))
	}
	if m.Rewritten() {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's zip of "+c.module+" "+c.version+
			" holds what the go command leaves out of a module zip, so its h1: hash is not the version's; nothing is stored.")
	}
	if err := checkRecorded(ctx, rc, c, m.ZipHash); err != nil {
		return nil, err
	}
	facts, err := factsOf(m)
	if err != nil {
		return nil, err
	}
	props := properties(m)
	return &formats.Inspection{Package: c.module, Version: c.version, Properties: props, Payload: &fillFile{m: m, facts: facts, props: props}}, nil
}

// inspectMod reads a fetched .mod: a go.mod of at most gomodfile.MaxBytes whose module line names the module, with the h1: hash the
// remote recorded of the version (R-GO-012).
func inspectMod(ctx context.Context, rc formats.RemoteContext, c coord, sp formats.Spooled) (*formats.Inspection, error) {
	if sp.Size() > gomodfile.MaxBytes {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's .mod of "+c.module+" "+c.version+" is larger than 16 MiB.",
			errs.WithBound("bytes of a module's go.mod", gomodfile.MaxBytes, sp.Size()))
	}
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, gomodfile.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	g, err := gomodfile.Parse(data)
	if err != nil {
		return nil, upstreamRefused(c, "no go.mod", refusal(err))
	}
	if g.Module != c.module {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's .mod of "+c.module+" "+c.version+" names the module "+g.Module+".")
	}
	sum, err := gomodfile.Hash(data)
	if err != nil {
		return nil, err
	}
	if err := checkRecorded(ctx, rc, c, sum); err != nil {
		return nil, err
	}
	facts, err := modFacts(c.module, c.version, g, "", sum)
	if err != nil {
		return nil, err
	}
	props := map[string]string{"go.module": c.module, "go.version": c.version}
	return &formats.Inspection{Package: c.module, Version: c.version, Properties: props, Payload: &fillFile{facts: facts, props: props}}, nil
}

// upstreamRefused is the 502 of an upstream's file a rule refuses, naming the rule's detail.
func upstreamRefused(c coord, what string, err error) error {
	detail := err.Error()
	if e, ok := errs.As(err); ok && e.Detail != "" {
		detail = e.Detail
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's file of "+c.module+" "+c.version+" is "+what+": "+detail,
		errs.WithCause(err))
}

// commitFill records a .zip or .mod a remote stored (R-GO-010), so that the screens and the cleanup rules see a remote's versions as a
// local's: the version with its first stored file, the zip its lead (FetchLeadFile), the facts of the file the fill read as its
// attributes (the zip's, once it is stored, over the .mod's) and the rows of who it depends on that they declare (R-GO-020, as a
// publish's), the item's properties, the version's record against the checksum database
// where it has none (notChecked, R-GO-012), and with the zip the version's row of both h1: hashes. A remote claims nothing: a fill is no
// publish.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	co, ok := parse(c.Path.Path)
	if !ok || !co.canonical() || (co.kind != kindZip && co.kind != kindMod) {
		return nil
	}
	var ff *fillFile
	if c.Inspection != nil {
		ff, _ = c.Inspection.Payload.(*fillFile)
	}
	if ff == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "go: the fill of "+c.Path.Path+" was not inspected")
	}
	zip := co.kind == kindZip
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, co.module, co.module)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(live, func(r formats.VersionRow) bool { return r.Version == co.version })
	switch {
	case i < 0:
		id, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: co.version, DisplayVersion: co.version, LeadItem: &c.Item, Attributes: ff.facts, CreatedBy: c.Actor,
		})
		if err != nil {
			return err
		}
		// The modules the version requires are who it depends on, as a publish writes them (R-GO-020, api-and-ui.md R-API-086).
		if err := st.PutVersionFacts(ctx, tx, int64(id), ff.facts); err != nil {
			return err
		}
	default:
		if err := c.Packages.LinkItem(ctx, c.Item, live[i].ID, zip); err != nil {
			return err
		}
		if zip {
			if err := c.Packages.SetVersionAttributes(ctx, live[i].ID, ff.facts); err != nil {
				return err
			}
			if err := st.PutVersionFacts(ctx, tx, int64(live[i].ID), ff.facts); err != nil {
				return err
			}
		}
	}
	if err := c.Packages.SetProperties(ctx, c.Item, ff.props); err != nil {
		return err
	}
	if err := recordUnchecked(ctx, tx, st, c.Repo.ID, co.module, co.version); err != nil {
		return err
	}
	if !zip {
		return nil
	}
	m := ff.m
	return st.PutVersion(ctx, tx, rows.Version{
		RepoID: c.Repo.ID, Module: co.module, Folded: modpath.Fold(co.module), Version: co.version, ZipHash: m.ZipHash, ModHash: m.ModHash,
		Facts: ff.facts, Readme: rows.Readme{Name: m.README.Name, Text: m.README.Text, Cut: m.README.Cut}, State: rows.StateLive,
	})
}
