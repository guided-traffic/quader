package engine

import (
	"net/http"
	"testing"
)

// TestR_BAS_018_ARepositoryOfAnotherProjectIsAnotherRepository: a caller who reads web/npm-all in full has no answer
// for data/npm-all, which the main installation's check answers as a missing repository; the Bastion neither reuses
// the shape nor serves the cached bytes of the first (Q-REPO-212).
func TestR_BAS_018_ARepositoryOfAnotherProjectIsAnotherRepository(t *testing.T) {
	if shapeKey("cred", "web/npm-all") == shapeKey("cred", "data/npm-all") {
		t.Error("the shape answer of one project's repository is the answer of another project's repository of the same key")
	}
	s := newSiteHarness(t, options{})
	const tgz = "/api/npm/web/npm-all/lodash/-/lodash-1.0.0.tgz"
	s.site.artifacts[tgz] = []byte("bytes")
	for i := 0; i < 2; i++ {
		if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != http.StatusOK {
			t.Fatalf("the repository of the site: %d %s", w.Code, w.Body)
		}
	}
	asked := s.main.count()
	w := s.get("/api/npm/data/npm-all/lodash/-/lodash-1.0.0.tgz", "Authorization", bearer(s.full))
	if w.Code != http.StatusNotFound || s.main.count() == asked {
		t.Fatalf("the same key in another project: %d %s", w.Code, w.Body)
	}
}
