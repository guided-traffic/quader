package nuget

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/search"
)

// TestR_NUGET_010_AReservedIDIsVerified: a local package whose ID lies under a reservation of its repository for its owners
// (R-AUTHZ-018 rule 1) carries verified: true in the search result, the protocol's meaning of the flag; every other local
// package carries no verified member, as before. Unit tier, two hits, under 20 ms.
func TestR_NUGET_010_AReservedIDIsVerified(t *testing.T) {
	st := nugettest.New()
	st.Verified = map[int64]map[string]bool{7: {"acme.core": true}}
	hits := []rows.SearchHit{
		{LowerID: "acme.core", DisplayName: "Acme.Core", Latest: rows.RegistrationVersion{FullVersion: "1.0.0", LowerVersion: "1.0.0"}},
		{LowerID: "other.lib", DisplayName: "Other.Lib", Latest: rows.RegistrationVersion{FullVersion: "1.0.0", LowerVersion: "1.0.0"}},
	}
	if err := markVerified(t.Context(), st, 7, hits); err != nil {
		t.Fatal(err)
	}
	body, err := search.Render("https://q.example/api/nuget/p/r/v3/", nil, false, 2, hits)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || len(doc.Data) != 2 {
		t.Fatalf("document %s: %v", body, err)
	}
	if v := string(doc.Data[0]["verified"]); v != "true" {
		t.Fatalf("R-NUGET-010 the reserved ID: verified %q", v)
	}
	if _, ok := doc.Data[1]["verified"]; ok {
		t.Fatalf("R-NUGET-010 an ID under no reservation carries verified: %s", doc.Data[1]["verified"])
	}
}
