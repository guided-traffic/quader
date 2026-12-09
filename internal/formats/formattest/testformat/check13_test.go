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

// TestR_ARCH_010_Check13HoldsARefusingFixtureToItsDecisions: a format whose fixture lists every route in NoContent and
// NoRevision and whose cases only refuse cannot pass check 13 with a leaking handler. A refusing answer that asked the
// decision point anything is judged like a served one (R-AUTHZ-005, Q-AUTHZ-250), so a handler that authorizes the
// repository, or a package without a path, before it answers 404 fails; a skeleton whose routes decide nothing has
// nothing to judge. The case is the one the second penetration test of F-82 built.
func TestR_ARCH_010_Check13HoldsARefusingFixtureToItsDecisions(t *testing.T) {
	refusing := func(f testformat.Format) formattest.Fixture {
		fx := testformat.Fixture()
		fx.Content = []formattest.ContentCase{
			{Name: "an unknown package document", Path: "left-pad", Status: 404},
			{Name: "an unknown tarball", Path: "left-pad/-/left-pad-1.0.0.tgz", Status: 404},
			{Name: "all, refused", Path: "-/all"},
			{Name: "search, refused", Path: "-/search"},
		}
		fx.Changes = nil
		fx.Remote, fx.Merge = nil, nil
		fx.NoContent, fx.NoRevision = map[string]string{}, map[string]string{}
		for _, rt := range f.Routes() {
			if rt.Kind.WrapsContent() {
				fx.NoContent[rt.Name] = "not built yet"
			} else {
				fx.NoRevision[rt.Name] = "not built yet"
			}
		}
		for _, h := range []string{"OnCommit", "OnItemsRemoved", "OnItemsRestored"} {
			fx.NoRevision[h] = "not built yet"
		}
		delete(fx.NoContent, "tf.search.get")
		delete(fx.NoContent, "tf.all.get")
		return fx
	}
	for _, c := range []struct {
		defect testformat.Defect
		match  string
	}{
		{testformat.AuthorizesRepositoryLevel, "authorized no target that names the package at a path"},
		{testformat.AuthorizesWithoutPath, "and no path"},
	} {
		t.Run("R-ARCH-010 "+string(c.defect), func(t *testing.T) {
			f := testformat.With(c.defect)
			res := formattest.Evaluate(f, refusing(f)).Result(formattest.CheckAuthzPaths)
			if got := strings.Join(res.Failures, "\n"); !strings.Contains(got, c.match) {
				t.Fatalf("check 13 failures do not say %q:\n%s", c.match, got)
			}
		})
	}
	t.Run("R-ARCH-010 the same fixture over the sound format passes check 13", func(t *testing.T) {
		f := testformat.New()
		if res := formattest.Evaluate(f, refusing(f)).Result(formattest.CheckAuthzPaths); !res.Passed() {
			t.Fatalf("%+v", res)
		}
	})
}

// TestR_AUTHZ_007_Check13HoldsFixtureActionsToTheRoutes: what Fixture.Actions states of a route's action is held to the route
// table and to what the cases ask, so an entry can neither widen a route's actions without a reason nor outlive the handler
// that needed it. A route that asks a second action passes with the entry that states it and fails without.
func TestR_AUTHZ_007_Check13HoldsFixtureActionsToTheRoutes(t *testing.T) {
	check13 := func(f testformat.Format, actions map[string]formattest.RouteAction) formattest.Result {
		fx := sharedFixture() // a copy; Actions is replaced, never written through
		fx.Actions = actions
		return formattest.EvaluateChecks(f, fx, formattest.CheckAuthzPaths).Result(formattest.CheckAuthzPaths)
	}
	const why = "the kit's test"
	read, deploy, overwrite := formats.ActionRead, formats.ActionDeploy, formats.ActionOverwrite
	for _, c := range []struct {
		name    string
		f       testformat.Format
		actions map[string]formattest.RouteAction
		match   string
	}{
		{
			"an entry for a route the format does not have", testformat.New(),
			map[string]formattest.RouteAction{"tf.nope": {Own: deploy, Why: why}},
			`names the route "tf.nope", which the format does not have`,
		},
		{
			"an entry without a reason", testformat.New(),
			map[string]formattest.RouteAction{"tf.doc.get": {Own: deploy}},
			`states the actions of route "tf.doc.get" without a reason`,
		},
		{
			"an entry that states the action the route's kind implies", testformat.New(),
			map[string]formattest.RouteAction{"tf.doc.get": {Own: read, Why: why}},
			`Fixture.Actions["tf.doc.get"] states read, the action its kind implies`,
		},
		{
			"an entry whose action the route is not decided with", testformat.New(),
			map[string]formattest.RouteAction{"tf.search.get": {Own: deploy, Why: why}},
			`route "tf.search.get" (volatile) is decided with read and Fixture.Actions states deploy for it`,
		},
		{
			"an extra action no case asks", testformat.New(),
			map[string]formattest.RouteAction{"tf.tag.put": {Extra: []formats.Action{overwrite}, Why: why}},
			`states the extra action overwrite, which no case of the route asked`,
		},
		{
			"a second action the fixture does not state", testformat.With(testformat.TagReadsToo), nil,
			`route "tf.tag.put" asked Authorize for read on the path "left-pad", which is neither its action deploy nor an extra action`,
		},
		{
			"a refusal status that is the decision point's own", testformat.New(),
			map[string]formattest.RouteAction{"tf.tarball.delete": {Refused: http.StatusForbidden, Why: why}},
			`Fixture.Actions["tf.tarball.delete"] states the refusal 403, the decision point's own for delete`,
		},
		{
			"a refusal status that is no refusal", testformat.New(),
			map[string]formattest.RouteAction{"tf.tarball.delete": {Refused: http.StatusNoContent, Why: why}},
			`Fixture.Actions["tf.tarball.delete"] states 204 as the answer to a refused decision, which is no refusal`,
		},
		{
			"a refusal status no case met", testformat.New(),
			map[string]formattest.RouteAction{"tf.search.get": {Refused: http.StatusGone, Why: why}},
			`Fixture.Actions["tf.search.get"] states the refusal 410, and no case of the route met a refusal of its decision`,
		},
		{
			"a refusal status the route does not answer", testformat.New(),
			map[string]formattest.RouteAction{"tf.tarball.delete": {Refused: http.StatusNotFound, Why: why}},
			`route "tf.tarball.delete" answers 403 with its decision of delete refused, and Fixture.Actions states it answers 404`,
		},
	} {
		t.Run("R-AUTHZ-007 "+c.name+" fails check 13", func(t *testing.T) {
			res := check13(c.f, c.actions)
			if got := strings.Join(res.Failures, "\n"); res.Passed() || !strings.Contains(got, c.match) {
				t.Fatalf("check 13 failures do not say %q:\n%s", c.match, got)
			}
		})
	}
	t.Run("R-AUTHZ-007 a second action the fixture states with its reason passes check 13", func(t *testing.T) {
		actions := map[string]formattest.RouteAction{"tf.tag.put": {Extra: []formats.Action{read}, Why: why}}
		if res := check13(testformat.With(testformat.TagReadsToo), actions); !res.Passed() {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("R-AUTHZ-016 a refusal the route answers with another status on purpose passes check 13 with the entry that states it", func(t *testing.T) {
		actions := map[string]formattest.RouteAction{"tf.tarball.delete": {Refused: http.StatusNotFound, Why: why}}
		if res := check13(testformat.With(testformat.HidesRefusedDelete), actions); !res.Passed() {
			t.Fatalf("%+v", res)
		}
	})
}

// TestR_AUTHZ_005_Check13AsksAContentCaseAgainOnAFreshHost: a content case's request is asked again with its decision refused on a
// fresh Host its seed prepared, as a change case's is, and the Host's items, package rows and versions are held to what they were. A
// delete route that removes the file and answers the refusal after fails with what it wrote; on the Host the first request changed, the
// file was gone already and the answer was the refusal's. The route is reached by the content case alone: the fixture's change case of
// the same delete, which the fresh Host and its rev_seq hold already, is left out.
func TestR_AUTHZ_005_Check13AsksAContentCaseAgainOnAFreshHost(t *testing.T) {
	fx := sharedFixture() // a copy; Content and Changes are replaced, never written through
	fx.Content = append(slices.Clone(fx.Content), formattest.ContentCase{
		Name: "a tarball's delete", Method: http.MethodDelete, Path: "left-pad/-/left-pad-1.0.0.tgz", Status: http.StatusNoContent,
		Seed: func(h *formattest.Host) error {
			return testformat.Publish(context.Background(), h, "left-pad", "1.0.0")
		},
	})
	fx.Changes = slices.DeleteFunc(slices.Clone(fx.Changes), func(c formattest.ChangeCase) bool { return strings.HasPrefix(c.Name, "delete of a tarball") })
	check13 := func(f testformat.Format) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckAuthzPaths).Result(formattest.CheckAuthzPaths)
	}
	t.Run("R-AUTHZ-005 the sound format passes", func(t *testing.T) {
		if res := check13(testformat.New()); !res.Passed() {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("R-AUTHZ-005 a delete that removes the file despite the refusal fails with what it wrote", func(t *testing.T) {
		res := check13(testformat.With(testformat.RemovesDespiteRefusal))
		const match = `route "tf.tarball.delete", with its decision of delete refused, still wrote the item left-pad/-/left-pad-1.0.0.tgz changed`
		if got := strings.Join(res.Failures, "\n"); !strings.Contains(got, match) {
			t.Fatalf("check 13 failures do not say %q:\n%s", match, got)
		}
	})
}
