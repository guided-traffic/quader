package testenv

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// CopiedOut copies a version the remote repository from of the default project has fetched into a new local repository of the format,
// through the management API with the token of someone who manages both, and holds what R-REPO-048 and R-REPO-023 say of such a copy:
// the target holds the version, marked as an upstream's, and no claim of the name, though a local repository claims by default. It
// returns the local repository's key. The remotes' areas call it once each, after a fetch their test makes anyway (about 0.1 s).
func (s *Stack) CopiedOut(r *Replica, token, format, from, name, version string) string {
	s.tb.Helper()
	repos := "/api/v1/projects/" + DefaultProject + "/repositories"
	local := format + "-copied"
	a, cut := s.DoSetup(r, http.MethodPost, repos, token, map[string]any{"key": local, "class": "local", "format": format})
	if !SetupDone(s.tb, a, cut, errs.CodeAlreadyExists) {
		s.tb.Fatalf("the local repository %s: %d %s", local, a.Status, a.Body)
	}
	a = s.Do(r, http.MethodPost, repos+"/"+from+"/packages/"+strings.ReplaceAll(name, "/", "%2f")+"/versions/"+url.PathEscape(version)+"/copy", token,
		map[string]any{"target": DefaultProject + "/" + local, "dryRun": false})
	if a.Status != http.StatusOK || strings.Contains(string(a.Body), `"level":"error"`) {
		s.tb.Fatalf("the copy of %s %s out of %s: %d %s", name, version, from, a.Status, a.Body)
	}
	if n := s.Number(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN repositories r ON r.id = p.repo_id
	                   WHERE r.key = $1 AND p.name = $2 AND v.version = $3 AND v.trashed_at IS NULL AND v.upstream`, local, name, version); n != 1 {
		s.tb.Errorf("%d live versions %s %s marked as an upstream's in %s, want the copy", n, name, version, local)
	}
	if n := s.Number(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1`, local); n != 0 {
		s.tb.Errorf("the copy of %s %s left %d claims in %s, want none", name, version, n, local)
	}
	return local
}
