//go:build integration

package nuget

import (
	"encoding/json"
	"testing"
)

// TestR_NUGET_010_AnIDClaimedUnderAReservationIsVerified: a local ID that a publish under a reservation claimed for the
// reservation's owners (package_owner.reason reserved, R-AUTHZ-018 rule 1) and that a reservation of the repository still covers
// carries verified: true in the search; an ID whose reservation was lifted, and an ID under the reservation that another owner
// holds, carry no verified member. The ownership rows and the claim are written by SQL on the search's seed. Integration tier
// (nuget), three rows, about 1 s on top of the seed.
func TestR_NUGET_010_AnIDClaimedUnderAReservationIsVerified(t *testing.T) {
	e := newSearchEnv(t)
	team := e.st.User("acme-team")
	repo := e.st.Text(`SELECT id::text FROM repositories WHERE key = 'nuget-search'`)
	domain := "repo:" + repo
	own := func(id, reason string) {
		e.st.Exec(`INSERT INTO package_ownership (domain, format, package_name, state) VALUES ($1, 'nuget', $2, 'claimed')`, domain, id)
		e.st.Exec(`INSERT INTO package_owner (id, domain, format, package_name, owner_kind, principal_id, display, reason)
		           VALUES (gen_random_uuid(), $1, 'nuget', $2, 'principal', $3::uuid, 'acme-team', $4)`, domain, id, team.ID, reason)
	}
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope, reserved) VALUES ($1::bigint, 'acme.*', 'manual', 'members', true)`, repo)
	own("acme.core", "reserved")
	own("acme.tool", "first-publish")
	own("widgets", "reserved") // claimed under a reservation that is gone since

	a := e.st.Do(e.r, "GET", "/api/nuget/it/nuget-search/v3/search?q=", e.tokAll, nil)
	if a.Status != 200 {
		t.Fatalf("search: %d %s", a.Status, a.Body)
	}
	var doc struct {
		Data []struct {
			ID       string `json:"id"`
			Verified *bool  `json:"verified"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &doc); err != nil {
		t.Fatal(err)
	}
	verified := map[string]bool{}
	for _, d := range doc.Data {
		if d.Verified != nil {
			verified[d.ID] = *d.Verified
		}
	}
	if len(verified) != 1 || !verified["Acme.Core"] {
		t.Fatalf("R-NUGET-010 verified %v, want Acme.Core alone", verified)
	}
}
