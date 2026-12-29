package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_011_AnotherAddressDropsTheDocumentsOfAFormatWithANameServer (R-REPO-048, Q-REPO-85600): another address drops the stored
// metadata documents where the shadowing check reads names from them, and nowhere else; a change of the settings they were checked with
// drops them for every format. Unit tier, microseconds.
func TestR_REPO_011_AnotherAddressDropsTheDocumentsOfAFormatWithANameServer(t *testing.T) {
	named := map[formats.ID]bool{"apk": true, "conda": true, "cran": true, "deb": true, "helm": true, "rpm": true}
	for _, f := range formats.List() {
		id := f.Descriptor().ID
		r := repository.Repository{}
		r.Format = string(id)
		if got := dropsDocuments(r, repository.UpstreamChange{Address: true}); got != named[id] {
			t.Errorf("another address of a remote of the format %s drops its documents: %v, want %v", id, got, named[id])
		}
		if !dropsDocuments(r, repository.UpstreamChange{Evidence: true}) || dropsDocuments(r, repository.UpstreamChange{}) {
			t.Errorf("%s: changed keys drop the documents, and a change of neither does not", id)
		}
	}
}
