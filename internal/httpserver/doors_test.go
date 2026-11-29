package httpserver

import (
	"strings"
	"testing"
)

// TestR_OPS_024_EveryWriteRouteLiesBehindADoorAndOnlyTheOwnersServeBelowTheFamilies: the start-up rule of the read-only mode refuses a
// route that can take a write outside every door unless it is named as exempt, and refuses a route below a package family that its
// owners did not register; reads outside the doors, the catch-all and the owners' own routes pass (R-BAS-013). Data: patterns only.
func TestR_OPS_024_EveryWriteRouteLiesBehindADoorAndOnlyTheOwnersServeBelowTheFamilies(t *testing.T) {
	owned := []string{"/api/npm/{projectKey}/{repoKey}/{rest...}", "/api/npm/", "PUT /files/{projectKey}/{repoKey}/{path...}", "/files/"}
	d := Doors{
		Prefixes: []string{"/api/v1/", "/files/", "/v2/", "/api/npm/"},
		Families: []string{"/files/", "/api/npm/"},
		Owned:    owned,
		Exempt:   []string{"POST /auth/local/login", "/ui/"},
	}
	pass := append([]string{
		CatchAllPattern, RootPattern, "GET /test/hold", "HEAD /x", "OPTIONS /y", "POST /api/v1/repositories", "/v2/{name...}",
		"POST /auth/local/login", "/ui/",
	}, owned...)
	if v := CheckDoors(pass, d); len(v) != 0 {
		t.Fatalf("violations: %v", v)
	}
	for _, c := range []struct{ pattern, want string }{
		{"POST /test/widgets", "no door"},
		{"DELETE /auth/sessions", "no door"},
		{"/plugin/", "no door"},
		{"PROPFIND /dav/{path...}", "no door"},
		{"GET /api/npm/{projectKey}/{repoKey}/-/extra", "only the format dispatcher"},
		{"POST /files/{projectKey}/{repoKey}/{path...}", "only the format dispatcher"},
		{"GET /api/n%70m/x", "only the format dispatcher"},
	} {
		v := CheckDoors([]string{c.pattern}, d)
		if len(v) != 1 || !strings.Contains(v[0], c.want) {
			t.Errorf("%s: %v", c.pattern, v)
		}
	}
}
