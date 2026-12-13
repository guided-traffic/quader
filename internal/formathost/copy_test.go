package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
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
