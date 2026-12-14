package ansible

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_ANS_057_TheTwinFindsAsTheStatement: the twin of the data port finds a collection by the rule of AnsibleViewFind (Q-ANS-120)
// over the repositories a host bound: every word of the text begins a word of the namespace and name, the tags or the description,
// ranked by the heaviest of those fields (A, B, C); a keyword is one tag exactly. Unit tier, in process, milliseconds: one archive of
// a few hundred bytes.
func TestR_ANS_057_TheTwinFindsAsTheStatement(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	spec := collectionSpec("1.0.0")
	spec.Info = map[string]any{"description": "Manage docker networks.", "tags": []string{"networking", "linux"}}
	if r, err := publish(h, collectiontest.Build(spec), true, ""); err != nil || r.Code != 202 {
		t.Fatalf("publish: %v %v", r, err)
	}
	ctx := context.Background()
	find := func(repo string, q formats.ViewFind) []formats.RankedVersion {
		t.Helper()
		q.Repos = []string{repo}
		got, err := New().FindRanked(ctx, h, q, 10)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	main := h.Ref().Name.String()
	if got := find(main, formats.ViewFind{Text: "acme"}); len(got) != 0 {
		t.Fatalf("a repository no host bound is searched: %v", got)
	}
	h.FormatData(ID).(*ansibletest.Store).BindView(h.Ref(), h.Packages())
	vs, _, err := h.Packages().Versions(ctx, h.Ref(), "acme.tools")
	if err != nil || len(vs) != 1 {
		t.Fatalf("%v %v", vs, err)
	}
	hit := func(rank int) []formats.RankedVersion { return []formats.RankedVersion{{ID: vs[0].ID, Rank: rank}} }
	for _, c := range []struct {
		name string
		q    formats.ViewFind
		want []formats.RankedVersion
	}{
		{"a word of the namespace ranks A", formats.ViewFind{Text: "ACME"}, hit(999)},
		{"a tag ranks B", formats.ViewFind{Text: "linux"}, hit(400)},
		{"the prefix of a word of the description ranks C", formats.ViewFind{Text: "manag"}, hit(200)},
		{"words of several fields rank by the heaviest", formats.ViewFind{Text: "dock acme"}, hit(999)},
		{"every word is needed", formats.ViewFind{Text: "docker zebrafinch"}, nil},
		{"a word inside a word is no prefix", formats.ViewFind{Text: "ocker"}, nil},
		{"the README is no field", formats.ViewFind{Text: "# tools 1.0.0"}, nil},
		{"a keyword is a tag exactly", formats.ViewFind{Keyword: "linux"}, hit(0)},
		{"a keyword that begins a tag is none", formats.ViewFind{Keyword: "lin"}, nil},
	} {
		if got := find(main, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if got := find(qname.Repo{Project: "it", Key: "other"}.String(), formats.ViewFind{Text: "acme"}); len(got) != 0 {
		t.Errorf("a repository not asked: %v", got)
	}
}

// TestR_API_029_Check15HoldsAnsiblesDescriptionSearch: kit check 15 searches each content case's seeded repository by the wiki
// samples (the README texts of collectionSpec) through the view's Find over the twin, which a host binds; a twin that matches the
// README fails it, the twin that matches as the statement passes (R-API-029, R-AUTHZ-034). Unit tier, in process, check 15 alone:
// well under a second, the conformance fixture's archives of a few hundred bytes.
func TestR_API_029_Check15HoldsAnsiblesDescriptionSearch(t *testing.T) {
	failures := func(fx formattest.Fixture) string {
		return strings.Join(formattest.EvaluateChecks(New(), fx, formattest.CheckWiki).Result(formattest.CheckWiki).Failures, "\n")
	}
	t.Run("R-API-029 a description search that matches the README fails", func(t *testing.T) {
		fx := conformance(t)
		fx.Host = func() formattest.HostOptions {
			o := hostOptions()
			o.Data.(*ansibletest.Store).FindsReadme = true
			return o
		}
		if got, want := failures(fx), `the description search Find("# tools 1.0.0") found the versions`; !strings.Contains(got, want) {
			t.Fatalf("check 15 does not fail the search:\n%s", got)
		}
	})
	t.Run("R-API-029 the description search of the statement's rule passes", func(t *testing.T) {
		if got := failures(conformance(t)); got != "" {
			t.Fatalf("%s", got)
		}
	})
}
