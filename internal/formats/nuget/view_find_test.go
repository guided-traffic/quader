package nuget

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_API_029_Check15HoldsNuGetsDescriptionSearch: kit check 15 searches the repository each content case seeded by the wiki sample
// (the README of the package seedEmbedded stores) through the view's Find over the twin, whose rows carry the host's version ids and
// whose repository the check binds (BindView); a twin that matches the README fails it, the twin that matches the description and
// the tags, as NuGetViewFind does, passes (R-API-029, R-AUTHZ-034, Q-API-570). The search is real: over a bound host the twin finds
// the seeded version by its description, by the id the host's writer gave it. Unit tier, in process, check 15 alone: well under a
// second, the fixture's packages of a few hundred bytes.
func TestR_API_029_Check15HoldsNuGetsDescriptionSearch(t *testing.T) {
	failures := func(fx formattest.Fixture) string {
		return strings.Join(formattest.EvaluateChecks(New(), fx, formattest.CheckWiki).Result(formattest.CheckWiki).Failures, "\n")
	}
	t.Run("R-API-029 the twin finds a seeded version by its description, by the host's version id", func(t *testing.T) {
		fx := conformance(New())
		h := formattest.NewHost(New(), fx.Host())
		if err := seedEmbedded(h); err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		find := func(text string) []formats.VersionID {
			t.Helper()
			ids, err := New().View().Find(ctx, h, formats.ViewFind{Repos: []string{h.Ref().Name.String()}, Text: text}, 10)
			if err != nil {
				t.Fatal(err)
			}
			return ids
		}
		if got := find("widget primitives"); len(got) != 0 {
			t.Fatalf("a repository no host bound is searched: %v", got)
		}
		h.FormatData(ID).(*docStore).BindView(h.Ref(), h.Packages())
		vs, _, err := h.Packages().Versions(ctx, h.Ref(), "acme.widgets")
		if err != nil || len(vs) != 1 {
			t.Fatalf("%v %v", vs, err)
		}
		if got := find("widget primitives"); !slices.Equal(got, []formats.VersionID{vs[0].ID}) {
			t.Errorf("Find by the description = %v, want the host's version %v", got, vs[0].ID)
		}
		if got := find(widgetsReadme); len(got) != 0 {
			t.Errorf("Find by the README = %v, want none", got)
		}
	})
	t.Run("R-API-029 a description search that matches the README fails", func(t *testing.T) {
		fx := conformance(New())
		host := fx.Host
		fx.Host = func() formattest.HostOptions {
			o := host()
			o.Data.(*docStore).FindsReadme = true
			return o
		}
		if got, want := failures(fx), `the description search Find("`+widgetsReadme+`") found the versions`; !strings.Contains(got, want) {
			t.Fatalf("check 15 does not fail the search:\n%s", got)
		}
	})
	t.Run("R-API-029 the description search of the statement's rule passes", func(t *testing.T) {
		if got := failures(conformance(New())); got != "" {
			t.Fatalf("%s", got)
		}
	})
}
