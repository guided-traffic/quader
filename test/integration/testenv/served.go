package testenv

import (
	"net/http"
	"strconv"
)

// CreateRepository creates a repository of the default project through r, as the caller of the token, from its document: every default is
// then in the stored document, as it is in an installation's, so that a later change is the only one.
func (s *Stack) CreateRepository(r *Replica, token string, doc map[string]any) {
	s.tb.Helper()
	if a := s.Do(r, http.MethodPost, "/api/v1/projects/"+DefaultProject+"/repositories", token, doc); a.Status != http.StatusCreated {
		s.tb.Fatalf("create %v: %d %s", doc["key"], a.Status, a.Body)
	}
}

// ServedChange is a merge patch of a repository of the default project. Serves says that it can alter what the repository serves.
type ServedChange struct {
	Repo   string
	Patch  map[string]any
	Serves bool
}

// BuildsOfChanges applies each change through r as the caller of the token and checks what it leaves (R-REPO-011): config_version one
// higher, serving_version one higher where the change serves, and a waiting job of the kind for the virtual repository then and only then.
// r claims no jobs (the role api), so a job that was enqueued is still there to count.
func (s *Stack) BuildsOfChanges(r *Replica, token string, kind, virtual string, changes ...ServedChange) {
	s.tb.Helper()
	counters := func(repo string) (config, serving int64) {
		return s.Number(`SELECT config_version FROM repositories WHERE key = $1`, repo), s.Number(`SELECT serving_version FROM repositories WHERE key = $1`, repo)
	}
	for i, c := range changes {
		s.Exec(`DELETE FROM job WHERE kind = $1`, kind)
		want := int64(0)
		if c.Serves {
			want = 1
		}
		config, serving := counters(c.Repo)
		a := s.Do(r, http.MethodPatch, "/api/v1/projects/"+DefaultProject+"/repositories/"+c.Repo, token, c.Patch,
			"Content-Type", "application/merge-patch+json", "If-Match", `"`+strconv.FormatInt(config, 10)+`"`)
		if a.Status != http.StatusOK {
			s.tb.Fatalf("change %d of %s, %v: %d %s", i, c.Repo, c.Patch, a.Status, a.Body)
		}
		if nc, ns := counters(c.Repo); nc != config+1 || ns != serving+want {
			s.tb.Errorf("change %d of %s, %v: config_version %d -> %d and serving_version %d -> %d, want one and %d higher", i, c.Repo, c.Patch, config, nc, serving, ns, want)
		}
		if n := s.Number(`SELECT count(*) FROM job j JOIN repositories v ON v.id::text = j.target_key WHERE j.kind = $1 AND j.state = 'queued' AND v.key = $2`,
			kind, virtual); n != want {
			s.tb.Errorf("change %d of %s, %v: %d builds of %s wait, want %d", i, c.Repo, c.Patch, n, virtual, want)
		}
	}
}
