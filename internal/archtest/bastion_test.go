package archtest

import (
	"strings"
	"testing"
)

func TestBastionImportAllowlist(t *testing.T) {
	t.Run("R-BAS-001 the Bastion importing PostgreSQL, the blob store, the decision point, the formats, sessions, login or jobs names the edge", func(t *testing.T) {
		bad := []string{
			"internal/meta", "internal/meta/postgres", "internal/meta/postgres/q", "internal/blob", "internal/authz",
			"internal/formats", "internal/formats/npm", "internal/auth/session", "internal/auth/oidc", "internal/auth/token",
			"internal/jobs", "internal/proxy", "internal/virtual", "internal/repository", "internal/items", "internal/api/v1",
			"internal/api/login", "internal/audit", "internal/app", "internal/bastionmain", "internal/webui",
		}
		vs := CheckBastionBinary(mod, []Package{pkg("internal/bastion/engine", append([]string(nil), bad...)...)})
		for _, b := range bad {
			wantEdge(t, vs, "R-BAS-001", "internal/bastion/engine", b)
		}
		if len(vs) != len(bad) {
			t.Fatalf("want exactly the %d edges, got %v", len(bad), Strings(vs))
		}
	})
	t.Run("R-BAS-001 the platform packages, the Bastion's own tree and the standard library pass", func(t *testing.T) {
		wantClean(t, CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/server", "internal/errs", "internal/config", "internal/buildinfo", "internal/observability",
				"internal/observability/health", "internal/tlsfiles", "internal/outbound", "internal/httpserver", "internal/httpserver/content",
				"internal/bastion/engine", "internal/bastion/iface", "net/http", "github.com/prometheus/client_golang/prometheus"),
			pkg("internal/bastion/engine/sub", "internal/bastion/cache"),
		}))
	})
	t.Run("R-BAS-001 the Valkey client and the S3 client are allowed in the packages that need them only", func(t *testing.T) {
		wantClean(t, CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/shared", "internal/cluster"),
			pkg("internal/bastion/shared/valkey", "internal/cluster"),
			pkg("internal/bastion/cache", "internal/blob/s3"),
			pkg("internal/bastion/cache/bucket", "internal/blob/s3"),
		}))
		vs := CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/engine", "internal/cluster", "internal/blob/s3"),
			pkg("internal/bastion/guard", "internal/blob/s3"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/engine", "internal/cluster")
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/engine", "internal/blob/s3")
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/guard", "internal/blob/s3")
	})
	t.Run("R-BAS-074 the stored format is allowed for the cache and the link client of a handover only", func(t *testing.T) {
		wantClean(t, CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/cache", "internal/blob/blobcrypt"),
			pkg("internal/bastion/handover", "internal/blob/blobcrypt"),
		}))
		vs := CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/engine", "internal/blob/blobcrypt"),
			pkg("internal/bastion/mainclient", "internal/blob/blobcrypt"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/engine", "internal/blob/blobcrypt")
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/mainclient", "internal/blob/blobcrypt")
	})
	t.Run("R-BAS-100 the README renderer and the legal texts are allowed for the Bastion's legal pages only", func(t *testing.T) {
		wantClean(t, CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/legal", "internal/config", "internal/packages/readme", "internal/legaltext"),
			pkg("internal/packages/readme", "github.com/yuin/goldmark", "github.com/microcosm-cc/bluemonday"),
			pkg("internal/legaltext", "crypto/sha256", "strings"),
		}))
		vs := CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/engine", "internal/packages/readme", "internal/legaltext"),
			pkg("internal/bastion/legal", "internal/packages/view"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/engine", "internal/packages/readme")
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/engine", "internal/legaltext")
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/legal", "internal/packages/view")
		// The renderer stays a leaf: an import of a module package from it would enter the role's closure and be named.
		vs = CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/legal", "internal/packages/readme"),
			pkg("internal/packages/readme", "internal/formats"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/packages/readme", "internal/formats")
	})
	t.Run("R-BAS-001 a platform package that pulls a subsystem in names the chain from the Bastion's package", func(t *testing.T) {
		vs := CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/server", "internal/httpserver"),
			pkg("internal/httpserver", "internal/errs", "internal/authz"),
			pkg("internal/authz", "internal/meta"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/httpserver", "internal/authz")
		if len(vs) != 1 || !strings.Contains(vs[0].Detail, "internal/bastion/server -> internal/httpserver -> internal/authz") {
			t.Fatalf("violations = %v, want one naming the chain", Strings(vs))
		}
	})
	t.Run("R-BAS-001 a listed transitive package passes from its importer only", func(t *testing.T) {
		wantClean(t, CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/shared", "internal/cluster"),
			pkg("internal/cluster", "internal/errs", "internal/meta", "internal/meta/postgres"),
			pkg("internal/meta/postgres", "internal/meta", "internal/meta/postgres/q"),
		}))
		vs := CheckBastionBinary(mod, []Package{
			pkg("internal/bastion/server", "internal/httpserver"),
			pkg("internal/httpserver", "internal/meta/postgres"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/httpserver", "internal/meta/postgres")
	})
	t.Run("R-BAS-001 every transitive exception names its importers and its reason", func(t *testing.T) {
		for name, e := range bastionTransitive() {
			if len(e.importers) == 0 || len(e.reason) < 20 {
				t.Errorf("%s: importers %v, reason %q", name, e.importers, e.reason)
			}
			for _, imp := range e.importers {
				if !inList(imp, bastionAllowed()) && bastionScoped()[imp] == nil {
					t.Errorf("%s: importer %s is not an allowed platform package", name, imp)
				}
			}
		}
	})
	t.Run("R-BAS-116 the web interface reaches neither the main installation's client, nor the handover, nor the engine", func(t *testing.T) {
		vs := CheckBastionGUIImports(mod, []Package{
			pkg("internal/bastion/gui", "internal/bastion/catalogue", "internal/bastion/engine", "internal/webui"),
			pkg("internal/bastion/catalogue", "internal/bastion/cache", "internal/bastion/mainclient"),
			pkg("internal/bastion/gui/sub", "internal/bastion/handover"),
		})
		wantEdge(t, vs, "R-BAS-116", "internal/bastion/gui", "internal/bastion/engine")
		wantEdge(t, vs, "R-BAS-116", "internal/bastion/catalogue", "internal/bastion/mainclient")
		wantEdge(t, vs, "R-BAS-116", "internal/bastion/gui/sub", "internal/bastion/handover")
		if len(vs) != 3 {
			t.Fatalf("want the 3 edges, got %v", Strings(vs))
		}
		wantClean(t, CheckBastionGUIImports(mod, []Package{
			pkg("internal/bastion/gui", "internal/bastion/catalogue", "internal/bastion/guard", "internal/webui", "net/http"),
			pkg("internal/bastion/server", "internal/bastion/engine", "internal/bastion/gui"),
		}))
		wantClean(t, CheckBastionBinary(mod, []Package{pkg("internal/bastion/gui", "internal/webui")}))
		wantEdge(t, CheckBastionBinary(mod, []Package{pkg("internal/bastion/gui", "internal/webui/dist")}),
			"R-BAS-001", "internal/bastion/gui", "internal/webui/dist")
		wantEdge(t, CheckBastionBinary(mod, []Package{pkg("internal/bastion/server", "internal/webui")}),
			"R-BAS-001", "internal/bastion/server", "internal/webui")
	})
	t.Run("R-BAS-001 packages outside the Bastion's tree are not held to the rule", func(t *testing.T) {
		wantClean(t, CheckBastionBinary(mod, []Package{
			pkg("internal/bastionmain", "internal/authz", "internal/bastion/iface"),
			pkg("internal/app", "internal/bastion/server"),
		}))
	})
	t.Run("R-ARCH-002 the Bastion's packages are layered: the leaf packages import no infrastructure", func(t *testing.T) {
		vs := CheckLayers(mod, []Package{
			pkg("internal/bastion/iface", "internal/bastion/cache"),
			pkg("internal/bastion/answers", "internal/bastion/shared"),
		})
		wantEdge(t, vs, "R-ARCH-002", "internal/bastion/iface", "internal/bastion/cache")
		wantEdge(t, vs, "R-ARCH-002", "internal/bastion/answers", "internal/bastion/shared")
		wantClean(t, CheckLayers(mod, []Package{
			pkg("internal/bastion/engine", "internal/bastion/cache", "internal/bastion/mainclient", "internal/bastion/guard", "internal/bastion/iface"),
			pkg("internal/bastion/server", "internal/bastion/engine", "internal/httpserver"),
			pkg("internal/app", "internal/bastion/server"),
		}))
	})
}

// The Bastion's binary, its third-party closure and the product's binary (#99, H-473): fixtures of a few packages, milliseconds.
func TestBastionBinaryGuards(t *testing.T) {
	t.Run("R-BAS-001 the rule is rooted at the Bastion's binary: its own import and a chain through an allowed package are named", func(t *testing.T) {
		vs := CheckBastionBinary(mod, []Package{
			pkg("cmd/quader-bastion", "internal/bastion/server", "internal/config", "internal/authz"),
			pkg("internal/config", "internal/meta"),
		})
		wantEdge(t, vs, "R-BAS-001", "cmd/quader-bastion", "internal/authz")
		wantEdge(t, vs, "R-BAS-001", "internal/config", "internal/meta")
		if len(vs) != 2 || !strings.Contains(Strings(vs)[1], "cmd/quader-bastion -> internal/config -> internal/meta") {
			t.Fatalf("want the edge and the chain from the binary, got %v", Strings(vs))
		}
		wantClean(t, CheckBastionBinary(mod, []Package{
			pkg("cmd/quader-bastion", "internal/bastion/server", "internal/config", "internal/buildinfo", "flag", "os/signal"),
		}))
	})
	t.Run("R-BAS-001 a format package never enters the binary, whatever the format", func(t *testing.T) {
		for _, f := range []string{"internal/formats/npm", "internal/formats/cargo", "internal/formatdata/oci", "internal/formathost", "internal/api/v1"} {
			wantEdge(t, CheckBastionBinary(mod, []Package{pkg("internal/bastion/engine", f)}), "R-BAS-001", "internal/bastion/engine", f)
		}
	})
	t.Run("R-BAS-001 a banned library is named with its chain from the binary, also through third-party code", func(t *testing.T) {
		g := Graph{
			mod + "/cmd/quader-bastion":      {mod + "/internal/bastion/server"},
			mod + "/internal/bastion/server": {mod + "/internal/bastion/shared", "github.com/jackc/pgx/v5", "example.org/helper"},
			mod + "/internal/bastion/shared": {mod + "/internal/cluster"},
			mod + "/internal/cluster":        {"github.com/jackc/pgx/v5", "net/http"},
			"github.com/jackc/pgx/v5":        {"github.com/jackc/puddle/v2"},
			"example.org/helper":             {"github.com/sigstore/sigstore/pkg/signature"},
		}
		vs := CheckBastionModules(mod, g)
		wantEdge(t, vs, "R-BAS-001", "internal/bastion/server", "github.com/jackc/pgx/v5")
		wantEdge(t, vs, "R-BAS-001", "example.org/helper", "github.com/sigstore/sigstore/pkg/signature")
		if len(vs) != 2 {
			t.Fatalf("want the two edges (internal/cluster's is held, puddle is pgx's own), got %v", Strings(vs))
		}
		if !strings.Contains(Strings(vs)[0], "cmd/quader-bastion -> internal/bastion/server -> example.org/helper -> github.com/sigstore") {
			t.Fatalf("the chain is not named: %v", Strings(vs))
		}
		if vs := CheckBastionModules(mod, Graph{}); len(vs) != 1 || vs[0].From != "cmd/quader-bastion" {
			t.Fatalf("a graph without the binary is not named: %v", Strings(vs))
		}
	})
	t.Run("R-BAS-001 every held library is banned and comes in through a listed platform package", func(t *testing.T) {
		for prefix, e := range bastionModuleHeld() {
			if b, ok := bastionBanOf(prefix); !ok || b.prefix != prefix {
				t.Errorf("%s is held but not a ban", prefix)
			}
			for _, imp := range e.importers {
				if _, transitive := bastionTransitive()[imp]; !transitive && bastionScoped()[imp] == nil && !inList(imp, bastionAllowed()) {
					t.Errorf("%s: importer %s is neither a listed transitive package nor an allowed platform package", prefix, imp)
				}
			}
			if len(e.reason) < 20 {
				t.Errorf("%s: reason %q", prefix, e.reason)
			}
		}
	})
	t.Run("R-BAS-001 the product's binary links of the Bastion only the wire contract", func(t *testing.T) {
		vs := CheckProductHoldsNoBastion(mod, []Package{
			pkg("cmd/quader", "internal/app", "internal/bastion/iface"),
			pkg("internal/app", "internal/api/v1"),
			pkg("internal/api/v1", "internal/bastion/cataloguebounds", "internal/bastion/engine"),
			pkg("internal/bastion/server", "internal/bastion/engine", "internal/bastion/gui"),
			pkg("internal/tools/probe", "internal/bastion/server"),
			pkg("cmd/quader-bastion", "internal/bastion/server"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/api/v1", "internal/bastion/engine")
		wantEdge(t, vs, "R-BAS-001", "internal/tools/probe", "internal/bastion/server")
		if len(vs) != 2 || !strings.Contains(Strings(vs)[0], "cmd/quader -> internal/app -> internal/api/v1 -> internal/bastion/engine") {
			t.Fatalf("want the chain from cmd/quader and the stray import, got %v", Strings(vs))
		}
		// The edge the role `quader serve --role bastion` took until the Bastion's image shipped is refused like any other.
		vs = CheckProductHoldsNoBastion(mod, []Package{
			pkg("cmd/quader", "internal/app"),
			pkg("internal/app", "internal/bastion/server"),
			pkg("internal/bastion/server", "internal/bastion/engine"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/app", "internal/bastion/server")
		if !strings.Contains(strings.Join(Strings(vs), "\n"), "cmd/quader -> internal/app -> internal/bastion/server") {
			t.Fatalf("want the chain from cmd/quader through internal/app, got %v", Strings(vs))
		}
		vs = CheckProductHoldsNoBastion(mod, []Package{
			pkg("cmd/quader", "internal/app"),
			pkg("internal/app", "internal/bastionmain"),
			pkg("internal/bastionmain", "internal/bastion/server"),
		})
		wantEdge(t, vs, "R-BAS-001", "internal/bastionmain", "internal/bastion/server")
	})
}
