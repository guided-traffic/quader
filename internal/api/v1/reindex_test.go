package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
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

// ownReindexer is the reindexer of a format that says which of its repositories keep an index of their own (OwnIndexer), with its
// data port's answer.
type ownReindexer struct {
	*fakeReindexer
	keeps func(*repository.Repository) bool
}

func (o ownReindexer) KeepsIndex(r *repository.Repository) bool { return o.keeps(r) }

// asPort is f answering KeepsIndex as the format's real data port does: with the port's own answer where it implements OwnIndexer, else
// as a Reindexer without it (a local repository's alone).
func asPort(port any, f *fakeReindexer) Reindexer {
	if oi, ok := port.(OwnIndexer); ok {
		return ownReindexer{f, oi.KeepsIndex}
	}
	return f
}

// reindexRepos holds a repository of each class of npm, Debian, RubyGems, RPM and apk, a RubyGems remote with delivery rules, and a
// repository of each class of the generic format, which has no reindex.
type reindexRepos struct{ repository.Reader }

// gemsRules is a RubyGems remote with delivery rules: only what a rule allows, and no rule.
var gemsRules = func() repository.Repository {
	r, err := repository.WithRules(repository.Repository{ID: "13", Class: repository.Remote, Format: "rubygems"}, rc.OnlyAllowed, nil, rules.Canon{})
	if err != nil || r.Delivery() == nil {
		panic(fmt.Sprintf("a remote with rules: %v", err))
	}
	return r
}()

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
	"gems-local":    {ID: "10", Class: repository.Local, Format: "rubygems"},
	"gems-remote":   {ID: "11", Class: repository.Remote, Format: "rubygems"},
	"gems-all":      {ID: "12", Class: repository.Virtual, Format: "rubygems"},
	"gems-rules":    gemsRules,
	"rpm-local":     {ID: "14", Class: repository.Local, Format: "rpm"},
	"rpm-remote":    {ID: "15", Class: repository.Remote, Format: "rpm"},
	"rpm-all":       {ID: "16", Class: repository.Virtual, Format: "rpm"},
	"apk-local":     {ID: "17", Class: repository.Local, Format: "apk"},
	"apk-remote":    {ID: "18", Class: repository.Remote, Format: "apk"},
	"apk-all":       {ID: "19", Class: repository.Virtual, Format: "apk"},
}

func (reindexRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	r, ok := reindexRepoRows[name.Key]
	if !ok {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	}
	r.Name = name
	return r, nil
}

// TestR_REPO_016_OnlyARepositoryWithAnIndexOfItsOwnIsReindexed: a local repository of a format with a reindex, a virtual Debian or RPM
// repository, and the RubyGems repositories with a built index (a virtual one and a remote with delivery rules) are reindexed (202) and
// read (200), as the real data ports' KeepsIndex say (Q-REPO-681); any other remote repository, and a virtual one of a format without a
// built index, apk's among them, answer 400 not_applicable; a local repository of a format without a reindex, RubyGems' among them,
// answers 405 not_applicable. A refusal queues nothing and commits nothing. Every answer is validated against the document. Unit,
// milliseconds.
func TestR_REPO_016_OnlyARepositoryWithAnIndexOfItsOwnIsReindexed(t *testing.T) {
	val := newValidator(t)
	npm, deb, gems := &fakeReindexer{kind: "npm-reindex"}, &fakeReindexer{kind: "deb-index"}, &fakeReindexer{kind: "rubygems-index"}
	rpm, apk := &fakeReindexer{kind: "rpm-index"}, &fakeReindexer{kind: "apk-index"}
	store := &mirrorStore{}
	s := newSetup(t, func(o *Options) {
		o.Access = allowAll{}
		o.API.Config = apiConfigForTest()
		o.API.Config.MaxRequestBodyBytes = 1 << 20
		o.API.Store = store
		o.Repositories = RepositoryServices{Reader: reindexRepos{}}
		o.Reindexers = map[string]Reindexer{
			"npm": npm, "deb": asPort(&debdata.Store{}, deb), "rubygems": asPort(&rubygemsdata.Store{}, gems),
			"rpm": asPort(&rpmdata.Store{}, rpm), "apk": asPort(&apkdata.Store{}, apk),
		}
	}, authed)
	s.handler = val.Handler(t, s.handler)
	asked := func() int { return len(npm.asked) + len(deb.asked) + len(gems.asked) + len(rpm.asked) + len(apk.asked) }

	for _, c := range []struct {
		key  string
		post int    // the answer to POST; GET answers 200 where POST answers 202, and the same refusal otherwise
		code string // the problem's code of a refusal
	}{
		{"npm-local", 202, ""},
		{"apt-local", 202, ""},
		{"apt-all", 202, ""},
		{"gems-all", 202, ""},
		{"gems-rules", 202, ""},
		{"gems-remote", 400, errs.CodeNotApplicable},
		{"gems-local", 405, errs.CodeNotApplicable},
		{"rpm-local", 202, ""},
		{"rpm-all", 202, ""},
		{"rpm-remote", 400, errs.CodeNotApplicable},
		{"apk-local", 202, ""},
		{"apk-all", 400, errs.CodeNotApplicable},
		{"apk-remote", 400, errs.CodeNotApplicable},
		{"npm-remote", 400, errs.CodeNotApplicable},
		{"apt-remote", 400, errs.CodeNotApplicable},
		{"files-remote", 400, errs.CodeNotApplicable},
		{"npm-all", 400, errs.CodeNotApplicable},
		{"files-virtual", 400, errs.CodeNotApplicable},
		{"files-local", 405, errs.CodeNotApplicable},
	} {
		path := "/api/v1/projects/it/repositories/" + c.key + "/reindex"
		t.Run("R-REPO-016 "+c.key, func(t *testing.T) {
			commits, before := store.commits, asked()
			if c.code == "" {
				if w := s.do("POST", path, "", nil); w.Code != c.post {
					t.Fatalf("POST = %d %s, want %d", w.Code, w.Body, c.post)
				}
				if w := s.do("GET", path, "", nil); w.Code != 200 {
					t.Fatalf("GET = %d %s, want 200", w.Code, w.Body)
				}
				if asked() != before+1 {
					t.Errorf("the reindexer was asked %d times, want once", asked()-before)
				}
				return
			}
			problem(t, s.do("POST", path, "", nil), c.post, c.code)
			problem(t, s.do("GET", path, "", nil), c.post, c.code)
			if store.commits != commits || asked() != before {
				t.Errorf("the refusal queued or committed: %d commits, %d reindexes", store.commits-commits, asked()-before)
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
				fields[0].(map[string]any)["pointer"] != c.pointer || fields[0].(map[string]any)["reason"] != "unknown_member") {
				t.Errorf("errors %v, want one unknown_member at %s", fields, c.pointer)
			}
			if len(npm.asked) != asked {
				t.Errorf("the refusal queued a reindex")
			}
		})
	}
}

// TestR_REPO_016_TheCatalogSaysWhichFormatsHaveAReindex: GET /api/v1/formats names `reindex` true for exactly the formats the composition
// root offers a reindexer of (Options.Reindexers), so a screen asks GET …/reindex only of those (api-and-ui.md Q-UI-2407); the answer is
// validated against the document. Unit, milliseconds, no data.
func TestR_REPO_016_TheCatalogSaysWhichFormatsHaveAReindex(t *testing.T) {
	val := newValidator(t)
	s := newSetup(t, func(o *Options) {
		o.Reindexers = map[string]Reindexer{"npm": &fakeReindexer{kind: "npm-reindex"}, "conda": &fakeReindexer{kind: "conda-index"}}
	}, authed)
	s.handler = val.Handler(t, s.handler)
	w := s.get("/api/v1/formats")
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct{ Formats []map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Formats) == 0 {
		t.Fatalf("%v %s", err, w.Body)
	}
	var with []string
	for _, f := range body.Formats {
		if f["reindex"] == true {
			with = append(with, f["name"].(string))
		} else if f["reindex"] != false {
			t.Errorf("%v: reindex %v, want a boolean", f["name"], f["reindex"])
		}
	}
	if fmt.Sprint(with) != "[conda npm]" {
		t.Errorf("formats with a reindex = %v, want [conda npm]", with)
	}
}
