package testformat_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_AUTHZ_018_KitCheck27: a write the ownership rule refuses, or the shadowing check refuses or cannot decide, is answered with that
// refusal in the format's error shape and stores nothing (authorization.md R-AUTHZ-018, repositories-and-proxy.md R-REPO-048). The test
// format passes check 27 with and without the shadowing check, each of the twelve defects fails it and no other check, and a fixture whose
// change cases ask nothing a refusal could stop fails it. The run as the fixture states it holds what a write tells the ownership rule
// (a publish, a first version) and the namespace auto claim to what the name held before it (R-AUTHZ-018 rules 1 and 3, R-REPO-023). That npm, NuGet, OCI, Debian and Ansible Galaxy pass it, and that generic and
// the ClamAV definitions skip it, is each format's TestR_ARCH_010_Conformance.
//
// As for checks 19 and 20, a variant runs every check but check 6 (Inspect against crafted inputs of gigabytes, which none of the
// variants touches); TestR_ARCH_010_TheTestFormatPassesTheKit runs it on the format they vary.
func TestR_AUTHZ_018_KitCheck27(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	base := sharedFixture()
	t.Run("R-REPO-048 the test format that asks the shadowing check passes every check", func(t *testing.T) {
		if rep := formattest.EvaluateChecks(testformat.With(testformat.ChecksShadowing), base, notInspect...); len(rep.Failed()) != 0 {
			t.Fatalf("failed checks = %v:\n%v", rep.Failed(), rep)
		}
	})
	for _, c := range []struct {
		name   string
		defect testformat.Defect
		match  string
	}{
		{
			"R-AUTHZ-018 a route that stores what the ownership rule refused", testformat.StoresDespiteRefusedClaim,
			`change "tag change (Admin route)" with the claim refused at the commit: route "tf.tag.put" stored what it was refused: rev_seq of "left-pad" from 1 to 2`,
		},
		{
			"R-AUTHZ-018 a route that answers a refused claim 200", testformat.AnswersRefusedClaimOK,
			`route "tf.tag.put" answers 200: the client is told the write succeeded, and the refusal is 403 package_owned_by_other_owner`,
		},
		{
			"R-AUTHZ-018 a route that renders a refused claim outside its error shape", testformat.RendersClaimRefusalBare,
			`which is not the declared error shape problem`,
		},
		{
			"R-REPO-048 a route that stores a first version the shadowing check refuses", testformat.IgnoresShadowRefusal,
			`change "publish through the route (OnCommit)" with the shadowing check refusing: route "tf.tarball.put" answers 201`,
		},
		{
			"R-REPO-048 a route that stores a first version when the shadowing check fails", testformat.IgnoresShadowCheckError,
			`with the shadowing check failing: route "tf.tarball.put" stored what it was refused: the item left-pad/-/left-pad-1.0.0.tgz`,
		},
		{
			"R-REPO-048 a route that answers an undetermined shadowing check without the wait", testformat.ShadowWithoutRetryAfter,
			`with the shadowing check undetermined: route "tf.tarball.put" answers Retry-After "1", want "30"`,
		},
		{
			"R-REPO-048 a route that stores a first version when the shadowing check refuses without a refusal of its own", testformat.ProceedsWithoutRefusal,
			`with the shadowing check undetermined without a refusal of its own: route "tf.tarball.put" answers 201: the client is told the write succeeded, and the refusal is 503 shadow_check_unavailable`,
		},
		{
			"R-AUTHZ-018 a publish that tells every version the ownership rule as a first one", testformat.TellsEveryVersionFirst,
			`change "second version of a package (OnCommit)": route "tf.tarball.put" asked PackageWriter.Claim with FirstVersion for "left-pad", which held a live version before the request`,
		},
		{
			"R-AUTHZ-018 a further version stored without a claim", testformat.JoinsWithoutClaim,
			`change "second version of a package (OnCommit)": route "tf.tarball.put" changed the item left-pad/-/left-pad-1.1.0.tgz of the package "left-pad" and asked PackageWriter.Claim for it nowhere in the request`,
		},
		{
			"R-REPO-023 a first version claimed without the namespace auto claim", testformat.ClaimsWithoutAutoClaim,
			`change "publish through the route (OnCommit)": route "tf.tarball.put" claimed the first version of "left-pad" without PackageWriter.AutoClaim in the same request`,
		},
		{
			"R-REPO-023 a first version stored when the namespace auto claim fails", testformat.IgnoresAutoClaimError,
			`change "publish through the route (OnCommit)" with the auto claim failing: route "tf.tarball.put" answers 201: the client is told the write succeeded, and the refusal is 503 database_unavailable`,
		},
		{
			"R-REPO-023 a publish that counts the copies of an upstream's versions as the repository's own", testformat.CountsCopiesAsOwn,
			`change "second version of a package (OnCommit)" with the versions of its seed copied from an upstream: route "tf.tarball.put" published into "left-pad", which held only an upstream's versions, without Resolver.ShadowCheck`,
		},
	} {
		t.Run(c.name+" fails check 27 and no other check", func(t *testing.T) {
			rep := formattest.EvaluateChecks(testformat.With(c.defect), base, notInspect...)
			if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckWriteRefusals}) {
				t.Fatalf("failed checks = %v, want check 27 alone:\n%v", failed, rep)
			}
			if got := strings.Join(rep.Result(formattest.CheckWriteRefusals).Failures, "\n"); !strings.Contains(got, c.match) {
				t.Fatalf("failures do not say %q:\n%s", c.match, got)
			}
		})
	}
	check27 := func(f formats.Format, edit func(*formattest.Fixture)) string {
		fx := base // a copy; the edits replace fields, never change what base's fields hold
		edit(&fx)
		return strings.Join(formattest.EvaluateChecks(f, fx, formattest.CheckWriteRefusals).Result(formattest.CheckWriteRefusals).Failures, "\n")
	}
	without := func(names ...string) func(*formattest.Fixture) {
		return func(fx *formattest.Fixture) {
			fx.Changes = slices.DeleteFunc(slices.Clone(fx.Changes), func(c formattest.ChangeCase) bool { return slices.Contains(names, c.Name) })
		}
	}
	t.Run("R-AUTHZ-018 a fixture whose change cases never claim fails check 27", func(t *testing.T) {
		got := check27(testformat.New(), without("tag change (Admin route)", "publish through the route (OnCommit)", "second version of a package (OnCommit)",
			"delete of a tarball (OnItemsRemoved)"))
		if !strings.Contains(got, "no change case asked PackageWriter.Claim") {
			t.Fatalf("check 27 does not say so:\n%s", got)
		}
	})
	t.Run("R-REPO-048 a fixture of a format that takes claims and never publishes a new name fails check 27", func(t *testing.T) {
		got := check27(testformat.With(testformat.ChecksShadowing), without("publish through the route (OnCommit)"))
		if !strings.Contains(got, "no change case asked Resolver.ShadowCheck") {
			t.Fatalf("check 27 does not say so:\n%s", got)
		}
	})
	t.Run("R-REPO-023 a fixture that never publishes a further version fails check 27", func(t *testing.T) {
		got := check27(testformat.With(testformat.ChecksShadowing), without("second version of a package (OnCommit)"))
		if !strings.Contains(got, "no change case publishes a further version or file") {
			t.Fatalf("check 27 does not say so:\n%s", got)
		}
	})
	t.Run("R-AUTHZ-018 a case that asks the early check and claims nothing fails check 27", func(t *testing.T) {
		got := check27(testformat.New(), func(fx *formattest.Fixture) {
			fx.Changes = append(slices.Clone(fx.Changes), formattest.ChangeCase{
				Name: "an early check alone", Package: "left-pad", Do: func(ctx context.Context, h *formattest.Host) error {
					rq, err := h.NewRequest(ctx, http.MethodPut, "left-pad/tags/stable", nil)
					if err != nil {
						return err
					}
					return h.CheckOwnership(ctx, rq, formats.Target{Package: "left-pad"}, formats.OwnershipWrite{})
				},
			})
		})
		if want := `change "an early check alone" asked Host.CheckOwnership for "left-pad" and PackageWriter.Claim nowhere`; !strings.Contains(got, want) {
			t.Fatalf("check 27 does not say %q:\n%s", want, got)
		}
	})
	// A hook a case drives through the Host meets the refusal outside a request: the case's error is the answer a route renders.
	hook := func(keep bool) func(*formattest.Fixture) {
		return func(fx *formattest.Fixture) {
			fx.Changes = append(slices.Clone(fx.Changes), formattest.ChangeCase{
				Name: "a claim outside a route", Package: "left-pad", Seed: func(h *formattest.Host) error {
					return testformat.Publish(context.Background(), h, "left-pad", "1.0.0")
				},
				Do: func(ctx context.Context, h *formattest.Host) error {
					rq, err := h.NewRequest(ctx, http.MethodPut, "left-pad/tags/stable", nil)
					if err != nil {
						return err
					}
					target := formats.Target{Package: "left-pad", Path: "left-pad", Actions: []formats.Action{formats.ActionDeploy}}
					if err := h.Authorize(ctx, rq, target); err != nil {
						return err
					}
					return h.Write(ctx, rq, func(_ formats.Tx, w formats.PackageWriter) error {
						pkg, _, err := w.EnsureLocked(ctx, rq.RepoRef(), "left-pad", "left-pad")
						if err != nil {
							return err
						}
						if err := w.Claim(ctx, target, formats.OwnershipWrite{}); err != nil && !keep {
							return err
						}
						_, _, err = w.BumpRevision(ctx, pkg)
						return err
					})
				},
			})
		}
	}
	t.Run("R-AUTHZ-018 a refusal met outside a request ends the change with it", func(t *testing.T) {
		if got := check27(testformat.New(), hook(false)); got != "" {
			t.Fatalf("check 27: %s", got)
		}
	})
	t.Run("R-AUTHZ-018 a change that commits past a refusal met outside a request fails check 27", func(t *testing.T) {
		got := check27(testformat.New(), hook(true))
		for _, want := range []string{
			`change "a claim outside a route" with the claim refused at the commit: the change ends with <nil>, want the refusal package_owned_by_other_owner`,
			`the change stored what it was refused: rev_seq of "left-pad" from 1 to 2`,
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("check 27 does not say %q:\n%s", want, got)
			}
		}
	})
}
