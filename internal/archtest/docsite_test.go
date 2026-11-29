package archtest

import "testing"

func TestR_ARCH_039_DocsSiteImports(t *testing.T) {
	t.Run("the server of the site, its renderer, the TLS reloader and the version pass", func(t *testing.T) {
		wantClean(t, CheckDocsSiteImports(mod, []Package{
			pkg("cmd/quader-docs", "internal/docsite", "internal/manual/dist", "docs/manual", "internal/tlsfiles", "internal/buildinfo", "net/http"),
			pkg("internal/docsite", "internal/manual", "internal/packages/readme", "internal/webui"),
			pkg("internal/manual", "internal/packages/readme", "github.com/yuin/goldmark"),
		}))
	})
	t.Run("a product package in the closure names the chain", func(t *testing.T) {
		vs := CheckDocsSiteImports(mod, []Package{
			pkg("cmd/quader-docs", "internal/docsite", "internal/config"),
			pkg("internal/docsite", "internal/manual"),
			pkg("internal/manual", "internal/httpserver", "internal/webui/dist"),
		})
		wantEdge(t, vs, "R-ARCH-039", "cmd/quader-docs", "internal/config")
		wantEdge(t, vs, "R-ARCH-039", "internal/manual", "internal/httpserver")
		wantEdge(t, vs, "R-ARCH-039", "internal/manual", "internal/webui/dist")
		if len(vs) != 3 {
			t.Fatalf("want the three edges, got %v", Strings(vs))
		}
	})
	t.Run("the product importing the site names the edge", func(t *testing.T) {
		vs := CheckDocsSiteImports(mod, []Package{pkg("cmd/quader", "internal/docsite"), pkg("internal/app", "internal/docsite")})
		wantEdge(t, vs, "R-ARCH-039", "cmd/quader", "internal/docsite")
		wantEdge(t, vs, "R-ARCH-039", "internal/app", "internal/docsite")
	})
}
