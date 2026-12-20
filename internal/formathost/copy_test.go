package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeAutoClaim records the auto claims it is asked for.
type fakeAutoClaim struct {
	repo repository.Repository
	name string
	by   repository.Caller
}

func (a *fakeAutoClaim) AutoClaimTx(_ context.Context, _ meta.Tx, repo repository.Repository, name string, by repository.Caller, _ repository.ShadowBasis) (repository.AutoClaimResult, error) {
	a.repo, a.name, a.by = repo, name, by
	return repository.AutoClaimResult{}, nil
}

// TestR_STOR_019_ACopyDecidesPackageOwnershipForItsCaller: the writer of a copy's target decides the ownership of R-AUTHZ-018 on the
// caller's index and subject and the target's coordinate, and makes the auto claim as the caller, where the writer of a hook bound to
// no request fails closed (Q-STOR-762). Microseconds, no data.
func TestR_STOR_019_ACopyDecidesPackageOwnershipForItsCaller(t *testing.T) {
	idx := &authz.Index{}
	target := repository.Repository{ID: "7", Name: qr("npm-release"), Class: repository.Local, Format: "npm"}
	b := &files.CopyBinding{
		Index: idx, Subject: authz.Subject{Name: "ci-bot", Endpoint: "default"}, Actor: audit.Actor{Kind: "user", Name: "ci-bot"},
		Target: target, Bases: map[string]repository.ShadowBasis{},
	}
	own, auto := &fakeOwnership{}, &fakeAutoClaim{}
	w := &copyWriter{writer: &writer{d: writerDeps{own: own, auto: auto}}, b: b}
	tg := formats.Target{Package: "@acme/ui", Version: "1.4.0", Path: "@acme/ui", Actions: []formats.Action{formats.ActionDeploy}}
	err := w.Claim(t.Context(), tg, formats.OwnershipWrite{Publish: true, FirstVersion: true})
	if errs.KindOf(err) != errs.Forbidden || len(own.got) != 1 {
		t.Fatalf("the rule's refusal must reach the copier: %v (%d checks)", err, len(own.got))
	}
	c := own.got[0]
	if c.Index != idx || c.Subject.Name != "ci-bot" || !c.Write.Publish || !c.Write.FirstVersion {
		t.Errorf("check = %+v", c)
	}
	if co := c.Coordinate; co.Repository != target.Name || co.Addressed != target.Name || co.Format != "npm" || co.Kind != authz.KindWrite ||
		co.Package != "@acme/ui" || co.Version != "1.4.0" {
		t.Errorf("coordinate = %+v", co)
	}
	if _, err := w.AutoClaim(t.Context(), "@acme/ui"); err != nil {
		t.Fatal(err)
	}
	if auto.repo.Name != target.Name || auto.name != "@acme/ui" || auto.by.Actor.Name != "ci-bot" || auto.by.Endpoint != "default" {
		t.Errorf("auto claim = %+v", auto)
	}
	// Without a rule bound the copy's writer fails closed as the request's does.
	bare := &copyWriter{writer: &writer{}, b: b}
	if err := bare.Claim(t.Context(), tg, formats.OwnershipWrite{}); errs.KindOf(err) != errs.Internal {
		t.Errorf("no rule bound: %v", err)
	}
	if _, err := bare.AutoClaim(t.Context(), "@acme/ui"); errs.KindOf(err) != errs.Internal {
		t.Errorf("no auto claim bound: %v", err)
	}
}

// closureFormat names a closure of one item at the copy's target coordinates; renames is what its descriptor states.
type closureFormat struct {
	namedFormat
	renames bool
	asked   int
	last    formats.CopyVersion
}

func (c *closureFormat) Descriptor() formats.Descriptor {
	d := c.namedFormat.Descriptor()
	d.CopyRenames = c.renames
	return d
}

func (c *closureFormat) VersionClosure(_ context.Context, _ formats.DataPorts, _ formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	c.asked, c.last = c.asked+1, v
	return []formats.ClosureItem{{Source: v.Package + "/" + v.Version, Target: v.TargetPackage + "/" + v.TargetVersion}}, nil
}

// TestR_STOR_119_ARenameReachesOnlyTheClosureOfAFormatThatStatesIt: a version's copy under another name or version is refused with 422
// rename_not_supported before the closure is asked where the format does not state Descriptor.CopyRenames, and reaches the closure
// where it does; a copy under its own name reaches it either way (Q-STOR-771). Microseconds, no data.
func TestR_STOR_119_ARenameReachesOnlyTheClosureOfAFormatThatStatesIt(t *testing.T) {
	repo := items.RepoRef{ID: 1, Name: qr("named-local"), Class: "local", Format: "named"}
	renamed := items.CopyVersionKey{Package: "lib", Version: "1.0", TargetPackage: "lib", TargetVersion: "2.0"}
	same := items.CopyVersionKey{Package: "lib", Version: "1.0", TargetPackage: "lib", TargetVersion: "1.0"}
	for _, renames := range []bool{false, true} {
		f := &closureFormat{renames: renames}
		h := NewHooks(Deps{Formats: func(string) (formats.Format, bool) { return f, true }})
		got, named, err := h.VersionClosure(t.Context(), repo, renamed)
		if renames {
			if err != nil || !named || len(got) != 1 || got[0].Target != "lib/2.0" {
				t.Errorf("renames: %v %v %+v", err, named, got)
			}
		} else if e, ok := errs.As(err); !ok || e.Code != errs.CodeRenameNotSupported || f.asked != 0 {
			t.Errorf("no renames: %v, the closure asked %d times", err, f.asked)
		}
		if _, _, err := h.VersionClosure(t.Context(), repo, same); err != nil {
			t.Errorf("renames %v, its own name: %v", renames, err)
		}
	}
}

// TestR_STOR_019_TheClosureKnowsWhatTheCopyNamesAndItsTarget: the path a person named and the target repository reach the format's
// closure, which decides by them what of a version goes (Q-ARCH-1403). No data.
func TestR_STOR_019_TheClosureKnowsWhatTheCopyNamesAndItsTarget(t *testing.T) {
	f := &closureFormat{}
	h := NewHooks(Deps{Formats: func(string) (formats.Format, bool) { return f, true }})
	target := items.RepoRef{ID: 2, Name: qr("target-local"), Class: "local", Format: "named"}
	if _, _, err := h.VersionClosure(t.Context(), items.RepoRef{ID: 1, Class: "local", Format: "named"}, items.CopyVersionKey{
		Package: "lib", Version: "1.0", TargetPackage: "lib", TargetVersion: "1.0", Path: "lib/1.0/a", Target: target,
	}); err != nil {
		t.Fatal(err)
	}
	if f.last.Path != "lib/1.0/a" || f.last.Target != refOf(target) {
		t.Errorf("the format was asked for %+v", f.last)
	}
}
