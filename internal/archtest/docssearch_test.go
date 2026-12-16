package archtest

import "testing"

func TestR_AGENT_017_DocsSearchImports(t *testing.T) {
	t.Run("the binary, the search, the manual and the measurement pass", func(t *testing.T) {
		wantClean(t, CheckDocsSearchImports(mod, []Package{
			pkg("cmd/quader-docs-search", "internal/docssearch", "internal/docssearch/granite", "internal/manual", "docs/manual",
				"internal/tlsfiles", "internal/buildinfo", "github.com/jackc/pgx/v5"),
			pkg("internal/docssearch", "internal/manual"),
			pkg("internal/docssearch/granite", "internal/docssearch", "github.com/knights-analytics/hugot/pipelines"),
			pkg("internal/manual", "internal/packages/readme"),
			pkg("hack/docs-search-eval", "internal/docssearch"),
			pkg("test/integration/docssearch", "internal/docssearch"),
		}))
	})
	t.Run("a product package in the closure names the chain", func(t *testing.T) {
		vs := CheckDocsSearchImports(mod, []Package{
			pkg("cmd/quader-docs-search", "internal/docssearch"),
			pkg("internal/docssearch", "internal/config"),
		})
		wantEdge(t, vs, "R-AGENT-017", "internal/docssearch", "internal/config")
		if len(vs) != 1 {
			t.Fatalf("want the one edge, got %v", Strings(vs))
		}
	})
	t.Run("the product importing the search names the edge", func(t *testing.T) {
		vs := CheckDocsSearchImports(mod, []Package{pkg("cmd/quader", "internal/docssearch/granite")})
		wantEdge(t, vs, "R-AGENT-017", "cmd/quader", "internal/docssearch/granite")
	})
}

func TestR_AGENT_017_DocsSearchIsStatic(t *testing.T) {
	root := mod + "/" + docsSearchCmd
	granite := mod + "/internal/docssearch/granite"
	t.Run("hugot's backends and pipelines pass", func(t *testing.T) {
		wantClean(t, CheckDocsSearchStatic(mod, Graph{
			root:    {granite},
			granite: {"github.com/knights-analytics/hugot/backends", "github.com/knights-analytics/hugot/pipelines"},
		}))
	})
	t.Run("the package hugot names the chain", func(t *testing.T) {
		vs := CheckDocsSearchStatic(mod, Graph{
			root:                                 {granite},
			granite:                              {"github.com/knights-analytics/hugot"},
			"github.com/knights-analytics/hugot": {"github.com/gomlx/compute-cuda"},
		})
		wantEdge(t, vs, "R-AGENT-017", "internal/docssearch/granite", "github.com/knights-analytics/hugot")
		if len(vs) != 1 {
			t.Fatalf("want the one edge, got %v", Strings(vs))
		}
	})
	t.Run("a missing binary is a violation", func(t *testing.T) {
		if vs := CheckDocsSearchStatic(mod, Graph{}); len(vs) != 1 {
			t.Fatalf("got %v", Strings(vs))
		}
	})
}
