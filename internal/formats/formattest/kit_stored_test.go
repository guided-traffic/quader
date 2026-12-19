package formattest_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// storedFormat is the test format with a StoredPath of the test's own (formats.StoredPather).
type storedFormat struct {
	testformat.Format
	stored func(escaped string) (string, bool)
}

func (f storedFormat) StoredPath(escaped string) (string, bool) { return f.stored(escaped) }

// TestR_REPO_019_KitHoldsTheStoredPathToTheRequestsPackage: check 3 classifies a format's route examples through its own StoredPath, and
// through a virtual repository the handler of an example plans the package its stored path is in, as the explanation of the path reads it
// (repositories-and-proxy.md R-REPO-019, Q-REPO-689, Q-REPO-690); a format without StoredPath is held with the example as its stored path.
// In process, the test format's examples, milliseconds.
func TestR_REPO_019_KitHoldsTheStoredPathToTheRequestsPackage(t *testing.T) {
	fx := sharedFixture()
	identity := storedFormat{Format: testformat.New(), stored: func(ex string) (string, bool) { return ex, true }}
	if got := checkMessages(identity, fx, formattest.CheckClassify); got != "" {
		t.Fatalf("the identity StoredPath is refused: %q", got)
	}

	// The document of left-pad read as the document of another package: the virtual handler merges left-pad's.
	other := storedFormat{Format: testformat.New(), stored: func(ex string) (string, bool) {
		if ex == "left-pad" {
			return "right-pad", true
		}
		return ex, true
	}}
	got := checkMessages(other, fx, formattest.CheckClassify)
	if !strings.Contains(got, `plans the path "left-pad" of the package "left-pad"`) || !strings.Contains(got, `"right-pad"`) {
		t.Fatalf("a StoredPath of another package than the handler plans passes: %q", got)
	}

	// Without a StoredPath the example is its own stored path, and the check runs all the same: the test format's virtual handler of
	// the document plans the document itself.
	if got := checkMessages(testformat.New(), fx, formattest.CheckClassify); got != "" {
		t.Fatalf("a format without StoredPath whose handler plans the example's own package is refused: %q", got)
	}
}

// plansElsewhere is the test format without StoredPath whose virtual handler of the document left-pad plans the document right-pad: the
// fault of npm's dist-tags before Q-NPM-129, a client's path the explanation reads as another package than the request is decided on.
type plansElsewhere struct{ testformat.Format }

func (f plansElsewhere) Routes() []formats.Route {
	rs := f.Format.Routes()
	for i := range rs {
		if rs[i].Name != "tf.doc.get" {
			continue
		}
		own := rs[i].Handler
		rs[i].Handler = func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
			if rq.Repo == nil || rq.Repo.Class != formats.Virtual || rq.Path.Path != "left-pad" {
				return own(ctx, rq, w)
			}
			other := formats.Path{Path: "right-pad"}
			_, err := rq.Host.Resolver().Metadata(ctx, rq, other, f.Classify(other), "")
			return err
		}
	}
	return rs
}

func (f plansElsewhere) Match(method, escaped string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.Routes(), method, escaped)
}

// TestR_REPO_019_KitHoldsAFormatWithoutStoredPathToTheRequestsPackage: check 3 sends the examples of a format with the class virtual and
// no StoredPath through the virtual handler as well, each example being its own stored path, so a format need not be named to be held
// (repositories-and-proxy.md Q-REPO-690). In process, the test format's examples, milliseconds.
func TestR_REPO_019_KitHoldsAFormatWithoutStoredPathToTheRequestsPackage(t *testing.T) {
	got := checkMessages(plansElsewhere{testformat.New()}, sharedFixture(), formattest.CheckClassify)
	if !strings.Contains(got, `plans the path "right-pad" of the package "right-pad"`) || !strings.Contains(got, `reads it as "left-pad"`) {
		t.Fatalf("a format without StoredPath whose handler plans another package than its example's passes: %q", got)
	}
}

// TestR_REPO_019_KitHoldsADownloadToAStoredPathUnlessHandedOn: check 3 refuses a Download route whose example StoredPath reads as
// nothing stored, unless Fixture.HandedOn lists the route with its reason, as npm lists its external dependencies, which a generic
// remote stores (formats/npm.md Q-NPM-130); an entry for a route StoredPath reads as stored, for no Download route or without a reason
// is refused. In process, the test format's examples, milliseconds.
func TestR_REPO_019_KitHoldsADownloadToAStoredPathUnlessHandedOn(t *testing.T) {
	noTarball := storedFormat{Format: testformat.New(), stored: func(ex string) (string, bool) {
		return ex, !strings.Contains(ex, "/-/")
	}}
	if got := checkMessages(noTarball, sharedFixture(), formattest.CheckClassify); !strings.Contains(got, `route "tf.tarball.get" is a download and its example`) {
		t.Fatalf("a download whose example addresses nothing stored passes: %q", got)
	}
	fx := sharedFixture()
	fx.HandedOn = map[string]string{"tf.tarball.get": "another repository stores the tarballs"}
	if got := checkMessages(noTarball, fx, formattest.CheckClassify); got != "" {
		t.Fatalf("a download listed in HandedOn is refused: %q", got)
	}
	identity := storedFormat{Format: testformat.New(), stored: func(ex string) (string, bool) { return ex, true }}
	if got := checkMessages(identity, fx, formattest.CheckClassify); !strings.Contains(got, `"tf.tarball.get" is listed in HandedOn and StoredPath reads its example`) {
		t.Fatalf("a HandedOn entry for a stored download passes: %q", got)
	}
	fx.HandedOn = map[string]string{"tf.doc.get": "a document", "tf.tarball.get": ""}
	got := checkMessages(noTarball, fx, formattest.CheckClassify)
	if !strings.Contains(got, `HandedOn lists "tf.doc.get", which is no Download route`) || !strings.Contains(got, `HandedOn lists "tf.tarball.get" without a reason`) {
		t.Fatalf("a HandedOn entry for a document or without a reason passes: %q", got)
	}
}
