//go:build integration

package pubremote

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/osvstub"
	"github.com/guided-traffic/quader/test/pubstub"
)

// TestR_PUB_020_ARemotesListingNamesQuadersAdvisoriesTime: the scanning's test record of ranges alone (test/osvstub) seeded into PostgreSQL
// with the ecosystem Pub complete, and a replica that answers from Quader's data. The served listing of the remote names Quader's own
// advisoriesUpdated, not the upstream's, and the advisories' answer joins the versions of the upstream's listing that the record's range
// affects (formats/pub.md R-PUB-015, R-PUB-020). Two archives of about a kilobyte in the stub, of which none is fetched; bodies below two
// kilobytes.
func TestR_PUB_020_ARemotesListingNamesQuadersAdvisoriesTime(t *testing.T) {
	e := newEnv(t)
	e.stub.SetPackage("hosted", pubstub.Package{Name: osvstub.PubVuln, Versions: []pubstub.Version{
		version(osvstub.PubVuln, "1.0.0"), version(osvstub.PubVuln, "1.0.1"),
	}})
	const mirror = "pub-advisories"
	e.repo(mirror, "hosted")
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity, severity_source, record_sha256)
		VALUES ('Pub', $1, $1, '2026-12-01 10:00:00+00', '2026-09-01 12:30:00+00', NULL, 'vulnerability', '{}', $2, 'high', 'advisory', '\x00')`,
		osvstub.IDPub, osvstub.PubVuln+" before 1.0.1")
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
		VALUES ('Pub', $1, 0, $2, '[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1.0.1"}]}]'::jsonb, '{}', false)`,
		osvstub.IDPub, osvstub.PubVuln)
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'Pub', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
	e.r = e.st.Start(t, testenv.ReplicaOptions{
		Name: "all-1", Role: "all", DialOverride: e.run.DialOverride(),
		Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=online"},
	})

	asked := time.Now()
	l := read(t, e.get(mirror, "api/packages/"+osvstub.PubVuln), osvstub.PubVuln)
	if l.AdvisoriesUpdated == nil || !pubstub.QuadersAdvisoriesTime(*l.AdvisoriesUpdated, asked) {
		t.Errorf("the remote's listing names advisoriesUpdated %v, want the hour of the answer and not the upstream's %s",
			l.AdvisoriesUpdated, pubstub.AdvisoriesUpdated)
	}
	a := e.get(mirror, "api/packages/"+osvstub.PubVuln+"/advisories")
	var got struct {
		Advisories []struct {
			ID       string `json:"id"`
			Affected []struct {
				Versions []string `json:"versions"`
			} `json:"affected"`
		} `json:"advisories"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil || len(got.Advisories) != 1 || got.Advisories[0].ID != osvstub.IDPub ||
		len(got.Advisories[0].Affected) != 1 || !slices.Equal(got.Advisories[0].Affected[0].Versions, []string{"1.0.0"}) {
		t.Errorf("the remote's advisories: %d %.600s, want %s affecting 1.0.0 alone", a.Status, a.Body, osvstub.IDPub)
	}
	if n := e.requests(pubstub.KindListing, "/api/packages/"+osvstub.PubVuln); n != 1 {
		t.Errorf("the listing was asked %d times, want once: the advisories read the stored listing", n)
	}
}
