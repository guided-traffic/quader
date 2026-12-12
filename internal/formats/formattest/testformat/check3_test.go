package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_REPO_043_KitCheck3HoldsTheArtifactsNamedByTheirDocument: a remote adapter that names a tarball an artifact whose address only
// its package's document gives (formats.DocumentNamedArtifacts, Q-REPO-552) passes check 3; one that names the package's document so
// too fails it, since the engine would fill that document to find its own address. What the engine does with a named path is
// test/integration/proxy's TestR_REPO_043_AnArtifactNamedByItsDocumentIsFetchedAfterThatDocument.
func TestR_REPO_043_KitCheck3HoldsTheArtifactsNamedByTheirDocument(t *testing.T) {
	check3 := func(f formats.Format) formattest.Result {
		return formattest.EvaluateChecks(f, sharedFixture(), formattest.CheckClassify).Result(formattest.CheckClassify)
	}
	tarball := formats.Path{Path: "left-pad/-/left-pad-1.0.0.tgz"}
	t.Run("R-REPO-043 a tarball named by its package's document passes check 3", func(t *testing.T) {
		f := testformat.With(testformat.NamesFilesByDocument)
		named := formats.CapabilitiesOf(f).Remote.DocumentNamed
		if named == nil || !named.NamedByDocument(tarball) {
			t.Fatal("the option names no tarball: the check would pass vacuously")
		}
		if res := check3(f); !res.Passed() {
			t.Fatalf("check 3: %s", strings.Join(res.Failures, "\n"))
		}
	})
	t.Run("R-REPO-043 a package document named by itself fails check 3", func(t *testing.T) {
		res := check3(testformat.With(testformat.NamesEveryPathByDocument))
		if got := strings.Join(res.Failures, "\n"); res.Passed() || !strings.Contains(got, `NamedByDocument("left-pad") names a path Classify says is metadata, not an artifact`) {
			t.Fatalf("check 3: %s", got)
		}
	})
}
