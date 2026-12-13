package formathost

import (
	"context"

	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

var (
	_ items.CopyHooks = (*Hooks)(nil)
	_ files.Copiers   = (*FilesSeam)(nil)
)

// VersionClosure implements [items.CopyHooks]: the closure the repository's format names (formats.VersionCopier, R-STOR-119); ok is
// false for a format without one, whose version is the items of its row.
func (h *Hooks) VersionClosure(ctx context.Context, repo items.RepoRef, v items.CopyVersionKey) ([]items.ClosurePath, bool, error) {
	f, ok := h.d.lookup(repo.Format)
	if !ok {
		return nil, false, nil
	}
	vc := formats.CapabilitiesOf(f).VersionCopier
	if vc == nil {
		return nil, false, nil
	}
	got, err := vc.VersionClosure(ctx, h.d.Bindings, refOf(repo), formats.CopyVersion{
		Package: v.Package, Version: v.Version, TargetPackage: v.TargetPackage, TargetVersion: v.TargetVersion,
	})
	if err != nil {
		return nil, true, err
	}
	out := make([]items.ClosurePath, len(got))
	for i, c := range got {
		out[i] = items.ClosurePath{Source: c.Source, Target: c.Target}
	}
	return out, true, nil
}

// OnItemsCopied implements [items.CopyHooks]: the target format's copier (formats.ItemsCopier, Q-STOR-741) with a package writer bound
// to the target. A target without one keeps no rows of its own (generic) or was refused before the copy began.
func (h *Hooks) OnItemsCopied(ctx context.Context, tx meta.Tx, e items.CopiedEvent) error {
	f, ok := h.d.lookup(e.Target.Format)
	if !ok {
		return nil
	}
	c := formats.CapabilitiesOf(f).ItemsCopier
	if c == nil {
		return nil
	}
	w, err := h.d.writerForEvent(tx, refOf(e.Target), e.Target.Format)
	if err != nil {
		return err
	}
	ev := formats.CopyEvent{Source: refOf(e.Source), Target: refOf(e.Target), Actor: e.Actor, Packages: w, Data: h.d.Bindings.Get(f.Descriptor().ID)}
	if v := e.Version; v != nil {
		ev.Package, ev.Version, ev.TargetPackage, ev.TargetVersion = v.Package, v.Version, v.TargetPackage, v.TargetVersion
	}
	if r := e.SourceVersion; r != nil {
		pkg := formats.PackageRef{ID: formats.PackageID(r.PackageID), Repo: ev.Source, Name: r.Package}
		ev.SourcePackage = formats.PackageRow{Ref: pkg, DisplayName: r.PackageDis, Attributes: r.PackageAttributes}
		ev.SourceVersion = formats.VersionRow{
			ID: formats.VersionID(r.ID), Version: r.Version, DisplayVersion: r.Display, LeadItem: r.LeadItem,
			Attributes: r.Attributes, CreatedAt: r.CreatedAt, CreatedBy: r.CreatedBy,
		}
	}
	ev.Items = make([]formats.CopiedItem, len(e.Items))
	for i, it := range e.Items {
		ev.Items[i] = formats.CopiedItem{
			Source: itemRef(it.Source), Target: itemRef(it.Target), Version: formats.VersionID(it.Version),
			SHA256: it.SHA256, Size: it.Size, Unchanged: it.Unchanged,
		}
	}
	return c.OnItemsCopied(ctx, tx, ev)
}

// CopyFacts implements [files.Copiers]: what the repository's format says about a copy into it and out of it.
func (s *FilesSeam) CopyFacts(repo repository.Repository) files.CopyFacts {
	f, ok := s.d.lookup(repo.Format)
	if !ok {
		return files.CopyFacts{}
	}
	d := f.Descriptor()
	caps := formats.CapabilitiesOf(f)
	return files.CopyFacts{
		Known: true, Files: d.ServedAtFiles(), PackageNames: d.PackageNames, Copier: caps.ItemsCopier != nil, NoCopy: d.NoCopy,
		Claims: d.PinsAndClaims,
	}
}
