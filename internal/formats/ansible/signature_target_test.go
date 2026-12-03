package ansible

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// signatureWorld is a virtual repository over a local and a remote member whose Host decides each target with allow.
func signatureWorld(t *testing.T, allow func(formats.Target) error) (*world, testMember) {
	t.Helper()
	loc := local("loc", 1, 0)
	w := newWorld(t, loc, remote("rem", 2, 1))
	w.h = formattest.NewHost(w.f, formattest.HostOptions{Class: formats.Virtual, RepoKey: "virt", Data: w.store, Resolver: w.res, Remote: w.rem, Allow: allow})
	*w.h.Repo() = repository.Assemble(*w.h.Repo(), []repository.Repository{loc.repo(), remote("rem", 2, 1).repo()}, nil, 60)
	return w, loc
}

func signatureRequest(t *testing.T, w *world) *formats.Request {
	t.Helper()
	rq, err := w.h.NewRequest(context.Background(), http.MethodPost, "v3/artifacts/collections/", nil)
	if err != nil {
		t.Fatal(err)
	}
	return rq
}

// A signature posted through a virtual repository goes to its deployment target, decided there as a publish of the version through
// the virtual repository is: deploy on the version's archive in the target; a refusal there is the caller's 403, and a virtual
// repository without a target answers the publish's 405 no_deploy_target (R-SIG-031, R-ANS-024).
func TestR_SIG_031_ASignatureThroughAVirtualRepositoryIsDecidedAndStoredInItsDeploymentTargetAsAPublishIs(t *testing.T) {
	w, loc := signatureWorld(t, nil)
	_, err := SignatureTarget(context.Background(), signatureRequest(t, w), "acme.tools", "1.0.0")
	if errs.KindOf(err) != errs.MethodNotAllowed || codeOf(err) != errs.CodeNoDeployTarget {
		t.Fatalf("without a deployment target: %v", err)
	}
	if got := w.h.Authorizations(); len(got) != 0 {
		t.Errorf("decided without a target: %+v", got)
	}

	w.setTarget(loc)
	trq, err := SignatureTarget(context.Background(), signatureRequest(t, w), "Acme.Tools", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if trq.Repo.Name.Key != "loc" || trq.Addressed().Key != "loc" {
		t.Errorf("stored in %s, addressed %s", trq.Repo.Name, trq.Addressed())
	}
	calls := w.h.Authorizations()
	if len(calls) != 1 {
		t.Fatalf("decisions %+v", calls)
	}
	c := calls[0]
	want := formats.Target{Package: "acme.tools", Version: "1.0.0", Path: ArtifactPath("acme", "tools", "1.0.0"), Actions: []formats.Action{formats.ActionDeploy}}
	if c.Repo != "it/loc" || c.Target.Package != want.Package || c.Target.Version != want.Version || c.Target.Path != want.Path ||
		len(c.Target.Actions) != 1 || c.Target.Actions[0] != formats.ActionDeploy {
		t.Errorf("decided %+v on %s, want %+v on it/loc", c.Target, c.Repo, want)
	}

	denied, loc2 := signatureWorld(t, func(formats.Target) error {
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The action deploy is not permitted.")
	})
	denied.setTarget(loc2)
	if _, err := SignatureTarget(context.Background(), signatureRequest(t, denied), "acme.tools", "1.0.0"); errs.KindOf(err) != errs.Forbidden {
		t.Errorf("deploy refused on the target: %v", err)
	}

	rem := remote("rem", 2, 1)
	w.setTarget(rem)
	if _, err := SignatureTarget(context.Background(), signatureRequest(t, w), "acme.tools", "1.0.0"); codeOf(err) != errs.CodeNoDeployTarget {
		t.Errorf("a remote target: %v", err)
	}
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}
