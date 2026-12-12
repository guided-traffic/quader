package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_REPO_043_KitCheck3HoldsTheArtifactsNamedByTheirDocument: a remote adapter that names a tarball an artifact whose address only a
// document gives (formats.DocumentNamedArtifacts, Q-REPO-552, Q-REPO-570), its package's or the repository's one document, passes check
// 3; one that names the package's document so too fails it, since the engine would fill that document to find its own address, and so
// does one whose naming document is content. What the engine does with a named path is test/integration/proxy's
// TestR_REPO_043_AnArtifactNamedByItsDocumentIsFetchedAfterThatDocument.
func TestR_REPO_043_KitCheck3HoldsTheArtifactsNamedByTheirDocument(t *testing.T) {
	check3 := func(f formats.Format) formattest.Result {
		return formattest.EvaluateChecks(f, sharedFixture(), formattest.CheckClassify).Result(formattest.CheckClassify)
	}
	tarball := formats.Path{Path: "left-pad/-/left-pad-1.0.0.tgz"}
	for opt, want := range map[testformat.Option]string{testformat.NamesFilesByDocument: "left-pad", testformat.NamesFilesByIndex: "-/all"} {
		t.Run("R-REPO-043 a tarball named by "+want+" passes check 3", func(t *testing.T) {
			f := testformat.With(opt)
			named := formats.CapabilitiesOf(f).Remote.DocumentNamed
			if named == nil {
				t.Fatal("the option names no tarball: the check would pass vacuously")
			}
			if doc, ok := named.NamingDocument(tarball); !ok || doc.Path != want {
				t.Fatalf("NamingDocument = %q, %v, want %q", doc.Path, ok, want)
			}
			if res := check3(f); !res.Passed() {
				t.Fatalf("check 3: %s", strings.Join(res.Failures, "\n"))
			}
		})
	}
	t.Run("R-REPO-043 a package document named by itself fails check 3", func(t *testing.T) {
		res := check3(testformat.With(testformat.NamesEveryPathByDocument))
		if got := strings.Join(res.Failures, "\n"); res.Passed() || !strings.Contains(got, `NamingDocument("left-pad") names a path Classify says is metadata, not an artifact`) {
			t.Fatalf("check 3: %s", got)
		}
	})
	t.Run("R-REPO-043 a naming document that is content fails check 3", func(t *testing.T) {
		res := check3(testformat.New(string(testformat.NamesFilesByDocument), string(testformat.ContentMetadata)))
		want := `names "left-pad", which Classify says is content, not a document`
		if got := strings.Join(res.Failures, "\n"); res.Passed() || !strings.Contains(got, want) {
			t.Fatalf("check 3: %s", got)
		}
	})
}
