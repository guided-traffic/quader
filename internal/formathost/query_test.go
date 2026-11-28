package formathost

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci"
)

// The wrapper that turns a formats.Query into the engine's request needs a repository with
// parsed remote settings, which only the repository snapshot builds; its test runs against the
// real snapshot in test/integration/proxy (TestR_ARCH_013_QueryThroughTheHost).

func TestR_ARCH_013_AFormatThatEmbedsTheDefaultsRefusesToBuildAQuery(t *testing.T) {
	if _, err := (formats.RemoteBase{}).UpstreamQuery(t.Context(), formats.RemoteContext{}, formats.Query{}); errs.KindOf(err) != errs.Internal {
		t.Fatalf("err = %v", err)
	}
}

func TestR_ARCH_013_AHostWithoutTheEngineRefusesAQuery(t *testing.T) {
	if _, err := (unsupportedRemote{}).Query(t.Context(), nil, formats.Query{}); errs.KindOf(err) != errs.Internal {
		t.Fatalf("err = %v", err)
	}
	if err := (unsupportedRemote{}).Gate(t.Context(), nil, formats.Path{}); errs.KindOf(err) != errs.Internal {
		t.Fatalf("a Host without the engine let an artifact pass its gate: %v", err)
	}
}

// R-OCI-022: the tags window and the referrers are pass-through queries whose paths name no package to the format's Classify; the
// package the query carries is the one their populate check decides, so a fill permission scoped by package admits them.
func TestR_OCI_022_APassThroughQueryIsDecidedOnThePackageItCarries(t *testing.T) {
	f := oci.New()
	for _, p := range []string{"acme/app/tags/list", "acme/app/referrers/sha256:" + strings.Repeat("ab", 32)} {
		q := formats.Query{Path: formats.Path{Path: p}, Package: "acme/app"}
		if pkg := f.Classify(q.Path).Package; pkg != "" {
			t.Fatalf("%s: Classify names %q; the query's package is not needed", p, pkg)
		}
		if got := queryInfo(f, q).Package; got != "acme/app" {
			t.Errorf("%s: package %q, want acme/app", p, got)
		}
	}
	if got := queryInfo(f, formats.Query{Path: formats.Path{Path: "acme/app/_taglist"}, Package: "other"}).Package; got != "acme/app" {
		t.Errorf("a path the format classifies keeps its own package, got %q", got)
	}
}
