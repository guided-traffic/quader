package formattest

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

// CheckCopy is check 31 (storage.md R-STOR-019, R-STOR-119, Q-STOR-741, ADR-480): a format with package names and the class local
// takes a copy into its repositories through its copier, or says why it does not. Its fixture's version (Fixture.Copy, or the newest
// version the View fixture seeds) is copied, as the platform copies it, into a second repository that shares the data port: the
// version's closure (VersionCopier, or the items of the version) linked there on the same bytes with the format's own properties, then
// OnItemsCopied in the target's transaction, its writer bound to the copy's caller. The target then holds the package with the source's display name, the version with the
// source's display version and attributes, the lead item at the lead's target path, every copied item of the version linked to it,
// and a raised revision, and the copier claimed the package for the copy's caller as a first version (R-AUTHZ-018). A format with a
// PackagesLocker locks, for the paths of this copy and of a second package (Fixture.OtherPackage), the packages the copier locks and that
// one, each once and in name order, and nothing for the paths of one package. A format whose remotes keep their indexes beside the packages
// (formats.NameIndexer) names, for the unit's first target path and a remote that stores nothing, the indexes the shadowing check of the
// copy has to have read (Q-STOR-8240). A format that
// declares Descriptor.NoCopy is skipped with that reason, one without package names or without
// the class local because generic takes its copies as plain files; one with package names, the class local and neither is check 1's to
// fail (formats.Validate).
const CheckCopy Check = 31

// CopyFixture is the fixture of check 31 for a format without a View fixture: a package and a version Seed stores in the Host.
type CopyFixture struct {
	Package, Version string
	Seed             func(h *Host) error
}

// copyCheck is check 31.
func (r *run) copyCheck() {
	caps := formats.CapabilitiesOf(r.f)
	switch {
	case r.d.NoCopy != "":
		r.res.Skipped = r.d.NoCopy
		return
	case !r.d.PackageNames || !slices.Contains(r.d.Classes, formats.Local):
		r.res.Skipped = "a format without package names or without the class local takes no copy of its own; generic takes copies as plain files"
		return
	}
	// A format with package names and the class local has a copier here: check 1 runs formats.Validate, which refuses one with neither a
	// copier nor NoCopy, as Register does (ADR-480).
	pkg, version, seed := r.copyFixture()
	if seed == nil {
		r.failf("%s: the format has a copier and its fixture names no version to copy (Fixture.Copy, or View with Seed)", CheckCopy)
		return
	}
	o := r.hostOptions()
	src := NewHost(r.f, o)
	if err := seed(src); err != nil {
		r.failf("%s: the seed fails: %v", CheckCopy, err)
		return
	}
	sp, sv, ok := src.VersionRows(pkg, version)
	if !ok {
		r.failf("%s: the seed stored no live version %s of %s", CheckCopy, version, pkg)
		return
	}
	closure, err := r.closure(caps, src, pkg, version)
	if err != nil {
		r.failf("%s: VersionClosure fails: %v", CheckCopy, err)
		return
	}
	to := o
	to.RepoKey, to.RepoID, to.FirstID = "copy-target", 2, 1<<20
	dst := NewHost(r.f, to)
	pairs, locked, err := copyInto(src, dst, closure, r.d.PropertyPrefix, sp, sv, caps.ItemsCopier)
	if err != nil {
		r.failf("%s: OnItemsCopied refuses the copy of %s %s into an empty repository: %v", CheckCopy, pkg, version, err)
		return
	}
	r.judgeCopy(dst, pkg, version, sp, sv, pairs)
	r.judgeCopyClaim(dst, pkg, version)
	if ix := caps.Remote.NameIndexes; ix != nil && len(closure) > 0 {
		r.judgeCopyIndexes(ix, dst, pkg, closure[0].Target)
	}
	if caps.PackagesLocker != nil {
		r.judgePackagesLocker(caps.PackagesLocker, dst, closure, locked)
	}
}

// lockNoter notes the packages a format locks by name.
type lockNoter struct {
	formats.PackageWriter
	names []string
}

func (w *lockNoter) EnsureLocked(ctx context.Context, repo formats.RepoRef, name, display string) (formats.PackageRef, bool, error) {
	w.names = append(w.names, name)
	return w.PackageWriter.EnsureLocked(ctx, repo, name, display)
}

// judgePackagesLocker holds a format's PackagesLocker to its copier: locked are the packages the copier locked for the closure.
func (r *run) judgePackagesLocker(l formats.PackagesLocker, dst *Host, closure []formats.ClosureItem, locked []string) {
	if r.fx.OtherPackage == nil {
		r.failf("%s: the format has a PackagesLocker and its fixture names no second package (Fixture.OtherPackage)", CheckCopy)
		return
	}
	other := NewHost(r.f, r.hostOptions())
	if err := r.fx.OtherPackage.Seed(other); err != nil {
		r.failf("%s: the seed of the second package fails: %v", CheckCopy, err)
		return
	}
	var one, two []string
	for _, c := range closure {
		one = append(one, c.Target)
	}
	other.mu.Lock()
	for _, rec := range other.sortedItems() {
		two = append(two, rec.ref.Path)
	}
	other.mu.Unlock()
	locks := func(paths []string) []string {
		var got []string
		err := dst.WriteCopy(context.Background(), dst.bareRequest(context.Background(), "POST", ""), func(tx formats.Tx, w formats.PackageWriter) error {
			n := &lockNoter{PackageWriter: w}
			err := l.LockPackages(context.Background(), tx, n, dst.ref, paths)
			got = n.names
			return err
		})
		if err != nil {
			r.failf("%s: LockPackages fails: %v", CheckCopy, err)
		}
		return got
	}
	if got := locks(one); len(got) != 0 {
		r.failf("%s: LockPackages locks %q for the paths of one package, want nothing", CheckCopy, got)
	}
	want := append(slices.Clone(locked), r.fx.OtherPackage.Name)
	slices.Sort(want)
	want = slices.Compact(want)
	for _, paths := range [][]string{slices.Concat(one, two), slices.Concat(two, one)} {
		if got := locks(paths); !slices.Equal(got, want) {
			r.failf("%s: LockPackages locks %q for the paths of two packages, want what the copier locks and the second one, in name order: %q", CheckCopy, got, want)
		}
	}
}

// judgeCopyClaim holds the copier to the claim of a name's first version (R-AUTHZ-018, Q-STOR-861): the host asks the ownership of a copy
// whose copier claimed nothing for the target's package, and not as a first version, so a copier that forgets it, or claims another
// spelling of the name, would have the first copy of a free name refused.
func (r *run) judgeCopyClaim(dst *Host, pkg, version string) {
	first := slices.ContainsFunc(dst.Claims(), func(c ClaimCall) bool {
		return c.Target.Package == pkg && c.Write.Publish && c.Write.FirstVersion
	})
	if !first {
		r.failf("%s: OnItemsCopied stored the first version %s of %s and asked no PackageWriter.Claim for that package as a publish's first version (R-AUTHZ-018)",
			CheckCopy, version, pkg)
	}
}

// judgeCopyIndexes holds the path a copy hands its shadowing check, the first target path of the unit, to the format's NameIndexer: a path
// of which it names no index leaves the name undecided, and no upstream is asked.
func (r *run) judgeCopyIndexes(ix formats.NameIndexer, dst *Host, pkg, path string) {
	empty := dst.ref
	empty.ID, empty.Class = dst.ref.ID+1, formats.Remote
	sets, err := ix.NameIndexes(context.Background(), dst, formats.NameQuery{Remote: empty, Name: pkg, Path: path})
	if err != nil || len(sets) == 0 {
		r.failf("%s: NameIndexes names no index for %s, the first path of a copied unit, and a remote that stores nothing (%v)", CheckCopy, path, err)
	}
}

// copyFixture is the version check 31 copies: Fixture.Copy's, else the newest version the View fixture seeds.
func (r *run) copyFixture() (string, string, func(h *Host) error) {
	if c := r.fx.Copy; c != nil {
		return c.Package, c.Version, c.Seed
	}
	if v := r.fx.View; v != nil && v.Seed != nil && len(v.Versions) > 0 {
		return v.Package, v.Versions[len(v.Versions)-1], v.Seed
	}
	return "", "", nil
}

// hostOptions are the options of a fresh Host of the fixture.
func (r *run) hostOptions() HostOptions {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	o.Class = formats.Local
	return o
}

// closure is the version's closure: the format's (VersionCopier), else the items of the version at their own paths.
func (r *run) closure(caps formats.Capabilities, src *Host, pkg, version string) ([]formats.ClosureItem, error) {
	if vc := caps.VersionCopier; vc != nil {
		return vc.VersionClosure(context.Background(), src, src.ref, formats.CopyVersion{Package: pkg, Version: version, TargetPackage: pkg, TargetVersion: version})
	}
	_, sv, _ := src.VersionRows(pkg, version)
	src.mu.Lock()
	defer src.mu.Unlock()
	var out []formats.ClosureItem
	for _, rec := range src.sortedItems() {
		if rec.version == sv.ID && !rec.removed {
			out = append(out, formats.ClosureItem{Source: rec.ref.Path, Target: rec.ref.Path})
		}
	}
	return out, nil
}

// copyPair is one copied item: the source's record and the target's.
type copyPair struct{ src, dst *itemRec }

// copyInto links the closure into dst as the platform does (the same bytes, the format's own properties) and runs the copier in dst's
// transaction, with a writer bound to the copy's caller, as the platform binds it (Q-STOR-762): PackageWriter.Claim and AutoClaim
// answer as they do for a publish. locked are the packages the copier locked by name.
func copyInto(src, dst *Host, closure []formats.ClosureItem, prefix string, sp formats.PackageRow, sv formats.VersionRow, c formats.ItemsCopier) (pairs []copyPair, locked []string, err error) {
	caller := dst.bareRequest(context.Background(), "POST", "")
	err = dst.WriteCopy(context.Background(), caller, func(tx formats.Tx, w formats.PackageWriter) error {
		noted := &lockNoter{PackageWriter: w}
		ev := formats.CopyEvent{
			Source: src.ref, Target: dst.ref, Package: sp.Ref.Name, Version: sv.Version, TargetPackage: sp.Ref.Name,
			TargetVersion: sv.Version, SourceVersion: sv, SourcePackage: sp, Packages: noted, Data: dst.opts.Data,
		}
		for _, ci := range closure {
			src.mu.Lock()
			s, ok := src.items[ci.Source]
			var props map[string]string
			if ok {
				props = maps.Clone(src.props[s.ref.ID])
			}
			src.mu.Unlock()
			if !ok {
				continue
			}
			dst.mu.Lock()
			d := dst.putLocked(ci.Target, s.media, s.data, nil)
			if kept := namespaced(props, prefix); len(kept) > 0 {
				dst.props[d.ref.ID] = kept
			}
			dst.mu.Unlock()
			pairs = append(pairs, copyPair{s, d})
			ev.Items = append(ev.Items, formats.CopiedItem{Source: s.ref, Target: d.ref, Version: s.version, SHA256: s.digests.SHA256, Size: int64(len(s.data)), Read: ci.Read})
		}
		err := c.OnItemsCopied(inTx(context.Background()), tx, ev)
		locked = noted.names
		return err
	})
	return pairs, locked, err
}

// jsonEqual compares two JSON documents by their values; an empty one is the empty object.
func jsonEqual(a, b []byte) bool {
	var x, y any
	if len(bytes.TrimSpace(a)) == 0 {
		a = []byte("{}")
	}
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("{}")
	}
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return bytes.Equal(a, b)
	}
	return reflect.DeepEqual(x, y)
}

// namespaced are the properties below the format's namespace.
func namespaced(props map[string]string, prefix string) map[string]string {
	out := map[string]string{}
	for k, v := range props {
		if prefix != "" && len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			out[k] = v
		}
	}
	return out
}

// judgeCopy holds the target's rows to the source's.
func (r *run) judgeCopy(dst *Host, pkg, version string, sp formats.PackageRow, sv formats.VersionRow, pairs []copyPair) {
	dp, dv, ok := dst.VersionRows(pkg, version)
	if !ok {
		r.failf("%s: after OnItemsCopied the target holds no live version %s of %s", CheckCopy, version, pkg)
		return
	}
	if dp.DisplayName != sp.DisplayName {
		r.failf("%s: the target's package is displayed as %q, the source's as %q", CheckCopy, dp.DisplayName, sp.DisplayName)
	}
	if dv.DisplayVersion != sv.DisplayVersion || !jsonEqual(dv.Attributes, sv.Attributes) {
		r.failf("%s: the target's version reads %q %s, the source's %q %s", CheckCopy, dv.DisplayVersion, dv.Attributes, sv.DisplayVersion, sv.Attributes)
	}
	if dst.RevSeq(pkg) < 1 {
		r.failf("%s: the copy raised no revision of the target's package", CheckCopy)
	}
	dst.mu.Lock()
	defer dst.mu.Unlock()
	for _, p := range pairs {
		if p.src.ref.ID == sv.LeadItem && dv.LeadItem != p.dst.ref.ID {
			r.failf("%s: the target's version leads with item %d, not the copy of the source's lead %s", CheckCopy, dv.LeadItem, p.src.ref.Path)
		}
		if p.src.version == sv.ID && p.dst.version != dv.ID {
			r.failf("%s: the copy of %s is not linked to the target's version", CheckCopy, p.src.ref.Path)
		}
		if !bytes.Equal(p.src.digests.SHA256, p.dst.digests.SHA256) {
			r.failf("%s: the copy of %s holds other bytes", CheckCopy, p.src.ref.Path)
		}
	}
}

// VersionRows reads the live version of a package with its package row, for check 31 and a format's own test of its copier.
func (h *Host) VersionRows(pkg, version string) (formats.PackageRow, formats.VersionRow, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p, ok := h.pkgs[pkg]
	if !ok {
		return formats.PackageRow{}, formats.VersionRow{}, false
	}
	row := formats.PackageRow{Ref: formats.PackageRef{ID: p.id, Repo: h.ref, Name: p.name, RevSeq: p.rev}, DisplayName: p.display, Attributes: p.attrs}
	for _, v := range h.vers {
		if v.pkg == p.id && v.version == version && !v.trashed && !v.deleted {
			return row, v.row(), true
		}
	}
	return row, formats.VersionRow{}, false
}
