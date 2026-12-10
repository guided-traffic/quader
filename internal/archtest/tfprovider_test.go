package archtest

import "testing"

func TestR_TFP_001_TheServerDoesNotLinkTheProvider(t *testing.T) {
	t.Run("the provider importing a server package names the edge", func(t *testing.T) {
		bad := []string{"internal/api/v1", "internal/api/v1/gen", "internal/project", "internal/authz", "internal/outbound", "internal/config"}
		vs := CheckTerraformProvider(mod, []Package{
			pkg("internal/tfprovider", append([]string(nil), bad...)...),
			pkg("cmd/terraform-provider-quader", "internal/tfprovider", "internal/app"),
		})
		for _, b := range bad {
			wantEdge(t, vs, "R-TFP-001", "internal/tfprovider", b)
		}
		wantEdge(t, vs, "R-TFP-001", "cmd/terraform-provider-quader", "internal/app")
		if len(vs) != len(bad)+1 {
			t.Fatalf("want exactly the %d edges, got %v", len(bad)+1, Strings(vs))
		}
	})
	t.Run("its own tree, the build's version, the framework and the standard library pass", func(t *testing.T) {
		wantClean(t, CheckTerraformProvider(mod, []Package{
			pkg("cmd/terraform-provider-quader", "internal/tfprovider", "internal/buildinfo", "flag",
				"github.com/hashicorp/terraform-plugin-framework/providerserver"),
			pkg("internal/tfprovider", "internal/tfprovider/gen", "net/http", "github.com/hashicorp/terraform-plugin-framework/resource"),
			pkg("internal/tfprovider/gen", "github.com/oapi-codegen/runtime"),
			pkg("internal/buildinfo", "runtime/debug"),
		}))
	})
	t.Run("an allowed package that pulls in a server package names it", func(t *testing.T) {
		vs := CheckTerraformProvider(mod, []Package{
			pkg("internal/tfprovider", "internal/buildinfo"),
			pkg("internal/buildinfo", "internal/config"),
		})
		wantEdge(t, vs, "R-TFP-001", "internal/buildinfo", "internal/config")
	})
	t.Run("the server's binary reaching the provider names the chain", func(t *testing.T) {
		vs := CheckTerraformProvider(mod, []Package{
			pkg("cmd/quader", "internal/app"),
			pkg("internal/app", "internal/api/v1"),
			pkg("internal/api/v1", "internal/tfprovider/gen"),
		})
		wantEdge(t, vs, "R-TFP-001", "internal/api/v1", "internal/tfprovider/gen")
		if len(vs) != 1 || vs[0].Detail != "the server's binary links no package of the Terraform provider: cmd/quader -> internal/app -> internal/api/v1 -> internal/tfprovider/gen" {
			t.Fatalf("violations %v, want the one chain", Strings(vs))
		}
	})
	t.Run("both directions hold on the current tree", func(t *testing.T) {
		_, module, pkgs := realTree(t)
		wantClean(t, CheckTerraformProvider(module, pkgs))
	})
}
