//go:build integration

package testenv

import "net/http"

// Reserve replaces the claims of a repository of the default project with one reservation of the pattern for the owners (R-REPO-023), and
// gives the answer's body, which holds the warnings. The token's holder manages the repository.
func (s *Stack) Reserve(r *Replica, token, repo, pattern string, owners ...string) string {
	s.tb.Helper()
	claims := map[string]any{"claims": []any{map[string]any{"pattern": pattern, "reservation": map[string]any{"owners": owners}}}}
	a := s.Do(r, http.MethodPut, "/api/v1/projects/"+DefaultProject+"/repositories/"+repo+"/claims", token, claims, "If-Match", "*")
	if a.Status != http.StatusOK {
		s.tb.Fatalf("the reservation of %s in %s: %d %s", pattern, repo, a.Status, a.Body)
	}
	return string(a.Body)
}
