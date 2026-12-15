package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeReindexer queues a reindex for every repository it is asked about and records the ids.
type fakeReindexer struct {
	kind  string
	asked []int64
}

func (f *fakeReindexer) Reindex(_ context.Context, _ meta.Tx, repoID int64, _ string) (jobs.Job, bool, error) {
	f.asked = append(f.asked, repoID)
	return jobs.Job{ID: "0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a98", Kind: f.kind, State: "queued"}, false, nil
}

func (f *fakeReindexer) ReindexKind() string { return f.kind }

// fakeVirtualReindexer is the reindexer of a format whose virtual repositories keep an index of their own, as Debian's.
type fakeVirtualReindexer struct{ *fakeReindexer }

func (fakeVirtualReindexer) IndexesVirtual() bool { return true }

// reindexRepos holds a repository of each class of npm and Debian, and a local and a remote one of the generic format, which has no
// reindex.
type reindexRepos struct{ repository.Reader }

var reindexRepoRows = map[string]repository.Repository{
	"npm-local":     {ID: "1", Class: repository.Local, Format: "npm"},
	"npm-remote":    {ID: "2", Class: repository.Remote, Format: "npm"},
	"npm-all":       {ID: "3", Class: repository.Virtual, Format: "npm"},
	"apt-local":     {ID: "4", Class: repository.Local, Format: "deb"},
	"apt-remote":    {ID: "5", Class: repository.Remote, Format: "deb"},
	"apt-all":       {ID: "6", Class: repository.Virtual, Format: "deb"},
	"files-local":   {ID: "7", Class: repository.Local, Format: "generic"},
	"files-remote":  {ID: "8", Class: repository.Remote, Format: "generic"},
	"files-virtual": {ID: "9", Class: repository.Virtual, Format: "generic"},
}

func (reindexRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	r, ok := reindexRepoRows[name.Key]
	if !ok {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	}
	r.Name = name
	return r, nil
}

// TestR_REPO_016_OnlyARepositoryWithAnIndexOfItsOwnIsReindexed: a local repository of a format with a reindex, and a virtual Debian
// repository, are reindexed (202) and read (200); a remote repository, and a virtual one of another format, answer 400 not_applicable
// whatever the format; a local repository of a format without a reindex answers 405 not_applicable. A refusal queues nothing and
// commits nothing. Every answer is validated against the document.
func TestR_REPO_016_OnlyARepositoryWithAnIndexOfItsOwnIsReindexed(t *testing.T) {
	val := newValidator(t)
	npm, deb := &fakeReindexer{kind: "npm-reindex"}, &fakeReindexer{kind: "deb-index"}
	store := &mirrorStore{}
	s := newSetup(t, func(o *Options) {
		o.Access = allowAll{}
		o.API.Config = apiConfigForTest()
		o.API.Config.MaxRequestBodyBytes = 1 << 20
		o.API.Store = store
		o.Repositories = RepositoryServices{Reader: reindexRepos{}}
		o.Reindexers = map[string]Reindexer{"npm": npm, "deb": fakeVirtualReindexer{deb}}
	}, authed)
	s.handler = val.Handler(t, s.handler)

	for _, c := range []struct {
		key  string
		post int    // the answer to POST; GET answers 200 where POST answers 202, and the same refusal otherwise
		code string // the problem's code of a refusal
	}{
		{"npm-local", 202, ""},
		{"apt-local", 202, ""},
		{"apt-all", 202, ""},
		{"npm-remote", 400, errs.CodeNotApplicable},
		{"apt-remote", 400, errs.CodeNotApplicable},
		{"files-remote", 400, errs.CodeNotApplicable},
		{"npm-all", 400, errs.CodeNotApplicable},
		{"files-virtual", 400, errs.CodeNotApplicable},
		{"files-local", 405, errs.CodeNotApplicable},
	} {
		path := "/api/v1/projects/it/repositories/" + c.key + "/reindex"
		t.Run("R-REPO-016 "+c.key, func(t *testing.T) {
			commits, asked := store.commits, len(npm.asked)+len(deb.asked)
			if c.code == "" {
				if w := s.do("POST", path, "", nil); w.Code != c.post {
					t.Fatalf("POST = %d %s, want %d", w.Code, w.Body, c.post)
				}
				if w := s.do("GET", path, "", nil); w.Code != 200 {
					t.Fatalf("GET = %d %s, want 200", w.Code, w.Body)
				}
				if len(npm.asked)+len(deb.asked) != asked+1 {
					t.Errorf("the reindexer was asked %d times, want once", len(npm.asked)+len(deb.asked)-asked)
				}
				return
			}
			problem(t, s.do("POST", path, "", nil), c.post, c.code)
			problem(t, s.do("GET", path, "", nil), c.post, c.code)
			if store.commits != commits || len(npm.asked)+len(deb.asked) != asked {
				t.Errorf("the refusal queued or committed: %d commits, %d reindexes", store.commits-commits, len(npm.asked)+len(deb.asked)-asked)
			}
		})
	}
	t.Run("R-API-002 every answer of both operations was validated against the document", func(t *testing.T) {
		if missing := val.Uncovered("reindexRepository", "getRepositoryReindex"); len(missing) > 0 {
			t.Fatalf("not reached: %v", missing)
		}
	})
}

// TestR_REPO_016_AReindexRefusesABodyThatAsksForAnything: a reindex takes no parameters, so a body with a member answers 400
// malformed_request at the member's pointer and queues nothing, where it used to be ignored by a full reindex (Q-API-580); no body,
// white space and {} ask for nothing and queue the reindex, and a body that is no object is malformed, whatever the media type. Unit
// tier, milliseconds, bodies of a few bytes.
func TestR_REPO_016_AReindexRefusesABodyThatAsksForAnything(t *testing.T) {
	npm := &fakeReindexer{kind: "npm-reindex"}
	store := &mirrorStore{}
	s := newSetup(t, func(o *Options) {
		o.Access = allowAll{}
		o.API.Config = apiConfigForTest()
		o.API.Config.MaxRequestBodyBytes = 1 << 20
		o.API.Store = store
		o.Repositories = RepositoryServices{Reader: reindexRepos{}}
		o.Reindexers = map[string]Reindexer{"npm": npm}
	}, authed)
	const path = "/api/v1/projects/it/repositories/npm-local/reindex"
	for _, c := range []struct {
		name, body, contentType string
		status                  int
		code, pointer           string
	}{
		{"a dry run", `{"dryRun": true}`, "application/json", 400, errs.CodeInvalid, "/dryRun"},
		{"a path", `{"path": "@acme/"}`, "application/json", 400, errs.CodeInvalid, "/path"},
		{"an array", `[]`, "application/json", 400, errs.CodeInvalid, ""},
		{"null", `null`, "application/json", 400, errs.CodeInvalid, ""},
		{"a member as text", `{"dryRun": true}`, "text/plain", 400, errs.CodeInvalid, "/dryRun"},
		{"no body", "", "", 202, "", ""},
		{"white space", " \n", "application/json", 202, "", ""},
		{"an empty object", `{}`, "application/json", 202, "", ""},
	} {
		t.Run("R-REPO-016 "+c.name, func(t *testing.T) {
			asked := len(npm.asked)
			r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(c.body))
			if c.contentType != "" {
				r.Header.Set("Content-Type", c.contentType)
			}
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, r)
			if c.code == "" {
				if w.Code != c.status || len(npm.asked) != asked+1 {
					t.Fatalf("%d %s, asked %d times, want %d and once", w.Code, w.Body, len(npm.asked)-asked, c.status)
				}
				return
			}
			m := problem(t, w, c.status, c.code)
			if fields, _ := m["errors"].([]any); c.pointer != "" && (len(fields) != 1 ||
				fields[0].(map[string]any)["pointer"] != c.pointer || fields[0].(map[string]any)["code"] != "unknown") {
				t.Errorf("errors %v, want one unknown at %s", fields, c.pointer)
			}
			if len(npm.asked) != asked {
				t.Errorf("the refusal queued a reindex")
			}
		})
	}
}
