package npm

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_NPM_010_TheReadForAWriteCarriesTheReadmeOnlyToAReaderOfTheWikiOrAPublisher: write=true is the client's to set, so the read
// for a write leaves readme and readmeFilename out for a caller who may read the package but neither its wiki nor publish to it, as
// the plain read does (R-AUTHZ-034, Q-NPM-87). A caller who may publish gets both, whatever its wiki answer: npm deprecate and npm
// unpublish send the document back, and a document without the README would drop it from the package.
func TestR_NPM_010_TheReadForAWriteCarriesTheReadmeOnlyToAReaderOfTheWikiOrAPublisher(t *testing.T) {
	var denyWiki, denyDeploy atomic.Bool
	rf := newRepo(t, func(o *formattest.HostOptions) {
		o.Allow = func(tg formats.Target) error {
			if (tg.Part == authz.PartWiki && denyWiki.Load()) || (slices.Contains(tg.Actions, formats.ActionDeploy) && denyDeploy.Load()) {
				return errs.E(errs.NotFound, errs.CodeNotFound, "no")
			}
			return nil
		}
	})
	rf.publish("@acme/ui", "1.0.0", map[string]any{"description": "Acme UI kit", "readmeFilename": "README.md"})
	forWrite := func() map[string]any {
		t.Helper()
		rq, err := rf.h.NewRequest(context.Background(), http.MethodGet, "@acme%2fui", nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.URL.RawQuery = "write=true"
		rq.Subject = alice()
		r := rf.h.ServeRequest(rq, false)
		if r.Code != http.StatusOK {
			t.Fatalf("the read for a write answered %d: %s", r.Code, r.Body.String())
		}
		return jsonOf(t, r)
	}
	denyWiki.Store(true)

	// A publisher without the wiki: the full document it writes back.
	if doc := forWrite(); doc["readme"] == nil || doc["readmeFilename"] == nil {
		t.Fatalf("a caller who may publish lost the README of the document it writes back: %v", doc)
	}

	// A reader without the wiki and without publish: the document of the plain read.
	denyDeploy.Store(true)
	doc := forWrite()
	for _, k := range []string{"readme", "readmeFilename"} {
		if _, ok := doc[k]; ok {
			t.Errorf("a caller who may neither read the wiki nor publish got %s through write=true", k)
		}
	}
	versions, _ := doc["versions"].(map[string]any)
	if m, _ := versions["1.0.0"].(map[string]any); m == nil {
		t.Fatalf("the document lost its version: %v", doc)
	} else if _, ok := m["readmeFilename"]; ok {
		t.Error("a caller who may neither read the wiki nor publish got readmeFilename of the version manifest")
	}
	if doc["_rev"] == nil {
		t.Error("the read for a write lost its _rev")
	}
}
