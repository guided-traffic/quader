package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/fills"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/remotecuration/requests"
	"github.com/guided-traffic/quader/internal/remotecuration/retention"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/report"
	vulnstore "github.com/guided-traffic/quader/internal/vuln/store"
)

// askedSource is queueSource with npm-remote public, a private remote nobody but the project's members reads, and pol an Owner of the
// project. late adds a remote created after the index was built.
type askedSource struct {
	queueSource
	late *bool
}

var (
	askedKey  = qname.Repo{Project: "it", Key: "npm-remote"}
	hiddenKey = qname.Repo{Project: "it", Key: "hidden-remote"}
	lateKey   = qname.Repo{Project: "it", Key: "late-remote"}
)

func (a askedSource) Snapshot(ctx context.Context) (*authz.Snapshot, error) {
	s, err := a.queueSource.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	s.ProjectMembers = append(s.ProjectMembers,
		q.AuthzBuildProjectMembersRow{ProjectID: "p1", PrincipalID: queueUsers["pol"], PrincipalKind: "user", PrincipalName: "pol", Role: "owner"})
	hidden, late := s.Repositories[0], s.Repositories[0]
	hidden.ID, hidden.Key, hidden.VisibilityArtifacts, hidden.VisibilityWiki = 8, hiddenKey.Key, "private", "private"
	late.ID, late.Key = 9, lateKey.Key
	s.Repositories[0].VisibilityArtifacts = "public"
	s.Repositories = append(s.Repositories, hidden)
	if a.late != nil && *a.late {
		s.Repositories = append(s.Repositories, late)
	}
	return s, nil
}

// askedCaller is the context of a request of one of queueUsers, or of nobody.
func askedCaller(t *testing.T, id string) context.Context {
	t.Helper()
	if id == "" {
		return t.Context()
	}
	return httpcaller.WithPrincipal(t.Context(), queueCaller(t, id, false))
}

// noStatements is a database that runs no statement.
type noStatements struct{ meta.Runner }

func (noStatements) InTx(context.Context, func(meta.Tx) error) error {
	return errors.New("no database")
}

// npmAlone is the adapters of the one format of askedSource's remotes.
type npmAlone struct{ view.Adapters }

func (npmAlone) Formats() []string               { return []string{"npm"} }
func (npmAlone) For(string) (view.Adapter, bool) { return nil, false }

// askedServer is queueServer over askedSource, with every read that asks for manage wired as far as the question, and what its decision
// point records and counts.
func askedServer(t *testing.T, m *memQueue, source authz.Source) (*Server, *authz.Engine, *captureRecorder, *prometheus.Registry) {
	t.Helper()
	rec, reg := &captureRecorder{}, prometheus.NewRegistry()
	e, err := authz.New(authz.Options{
		Source: source, Changes: noChanges{}, Formats: catalog.Default(), Recorder: rec, Metrics: reg,
		Config: config.Authz{HideExistence: true, Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
		Audit:  config.Audit{RecordAnonymousDenials: true},
	})
	if err == nil {
		err = e.Refresh(t.Context())
	}
	if err != nil {
		t.Fatal(err)
	}
	remote, err := repository.Build(1, 1, askedKey, repository.Remote, "npm", []byte(`{"remote":{"url":"https://registry.example/"}}`), catalog.Default())
	if err != nil {
		t.Fatal(err)
	}
	repos := packagesReader{repos: map[string]repository.Repository{askedKey.Key: remote}}
	withheld := func(context.Context, []int64) (map[int64]remotecuration.Withheld, error) { return nil, nil }
	views, err := view.New(view.Options{DB: noStatements{}, Adapters: npmAlone{}, Withheld: withheld})
	if err != nil {
		t.Fatal(err)
	}
	vulns, err := report.New(report.Options{Store: &vulnstore.API{}, Repositories: repos})
	if err != nil {
		t.Fatal(err)
	}
	o := queueServer(t, m).o
	o.Access, o.Authz.Engine, o.Repositories = NewAccess(e), e, RepositoryServices{Authz: e, Reader: repos}
	o.Packages = PackageServices{View: views, Decider: e, Scoper: e, Reader: repos}
	o.Vuln = VulnServices{Report: vulns, Decider: e, Scoper: e}
	o.Withheld, o.DeliveryRules.Reader = withheld, repos
	o.DeliveryRequests.Requests, o.DeliveryRequests.Retention = &requests.Service{}, &retention.Service{}
	s := New(o)
	s.remoteOf = func(_ context.Context, key qname.Repo) (downloadTarget, error) {
		return downloadTarget{ID: 1, Key: key, Format: "npm"}, nil
	}
	return s, e, rec, reg
}

// TestR_AUTHZ_029_AReadThatChoosesWhatItShowsRefusesNothing: a read that asks for manage only to choose what it shows leaves no
// authz.denied and no refused decision in the counter, for a plain reader and for an anonymous one where anonymous denials are recorded;
// the answer is the manager's for a manager. Asked of the real decision point. Unit, milliseconds, a queue of eleven entries.
func TestR_AUTHZ_029_AReadThatChoosesWhatItShowsRefusesNothing(t *testing.T) {
	m := twoNames()
	m.rows = append(m.rows, queue.Row{ID: "row-asked", RepoID: 1, Name: "left-pad", Version: "3.0.0", Origin: remotecuration.OriginRequest, StartedBy: queueUsers["pia"]})
	m.bulks = append(m.bulks, queue.Bulk{ID: "bulk-asked", RepoID: 1, Level: queue.LevelPackage, Subject: "left-pad", Origin: remotecuration.OriginRequest})
	get := func(ctx context.Context) (*httptest.ResponseRecorder, *http.Request) {
		return httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/x", nil)
	}
	statusIs := func(w *httptest.ResponseRecorder, want int) error {
		if w.Code != want {
			return errors.New(w.Body.String())
		}
		return nil
	}
	reads := map[string]func(s *Server, ctx context.Context, manages bool) error{
		"the packages' scope": func(s *Server, ctx context.Context, _ bool) error {
			_, r := get(ctx)
			_, _, err := s.packageScope(r, s.o.Packages, view.ScopeRequest{Formats: []string{"npm"}})
			return err
		},
		"the search's packages": func(s *Server, ctx context.Context, _ bool) error {
			ctx, acc, err := requestHolder(ctx, s.o.Packages.Decider)
			if err != nil {
				return err
			}
			// The suggestions' statements need a database, which comes after the question.
			_, _ = s.suggestPackages(ctx, acc, suggestRequest{text: "left", typed: "left", terms: []string{"left"}, limit: 5})
			return nil
		},
		"the vulnerabilities": func(s *Server, ctx context.Context, manages bool) error {
			_, r := get(ctx)
			_, _, c, err := s.vulnRequest(r, s.o.Vuln.Report)
			if err == nil && c.Decides(1) != manages {
				err = errors.New("the scope of the findings is another caller's")
			}
			return err
		},
		"the malware finds and signature lists": func(s *Server, ctx context.Context, manages bool) error {
			ctx, acc, err := s.downloadAccess(ctx, askedKey)
			if err != nil {
				return err
			}
			x, err := s.keptScopeOf(ctx, acc, s.o.Repositories.Reader, map[int64]qname.Repo{1: askedKey})
			if err == nil && x.remotes[1].managed != manages {
				err = errors.New("the scope of the finds is another caller's")
			}
			return err
		},
		"the queue": func(s *Server, ctx context.Context, _ bool) error {
			w, r := get(ctx)
			s.ListRemoteDownloads(w, r, "it", "npm-remote", gen.ListRemoteDownloadsParams{})
			return statusIs(w, http.StatusOK)
		},
		"a row of the queue": func(s *Server, ctx context.Context, _ bool) error {
			w, r := get(ctx)
			s.GetRemoteDownload(w, r, "it", "npm-remote", "row-mine")
			return statusIs(w, http.StatusOK)
		},
		"a row of a request": func(s *Server, ctx context.Context, manages bool) error {
			w, r := get(ctx)
			s.GetRemoteDownload(w, r, "it", "npm-remote", "row-asked")
			return statusIs(w, map[bool]int{true: http.StatusOK, false: http.StatusNotFound}[manages])
		},
		"the bulks": func(s *Server, ctx context.Context, _ bool) error {
			w, r := get(ctx)
			s.ListRemoteDownloadBulks(w, r, "it", "npm-remote", gen.ListRemoteDownloadBulksParams{})
			return statusIs(w, http.StatusOK)
		},
		"a bulk of a request": func(s *Server, ctx context.Context, manages bool) error {
			w, r := get(ctx)
			s.GetRemoteDownloadBulk(w, r, "it", "npm-remote", "bulk-asked")
			return statusIs(w, map[bool]int{true: http.StatusOK, false: http.StatusNotFound}[manages])
		},
		"the syncs": func(s *Server, ctx context.Context, _ bool) error {
			w, r := get(ctx)
			s.ListRemoteDownloadSyncs(w, r, "it", "npm-remote", gen.ListRemoteDownloadSyncsParams{})
			return statusIs(w, http.StatusOK)
		},
		"the installation's running downloads": func(s *Server, ctx context.Context, manages bool) error {
			if rd := s.panelReaders(ctx)(fills.RepoName{Project: "it", Key: "npm-remote", Format: "npm", URL: "https://registry.example/"}, "", false); rd.upstream != manages || rd.addresses != manages {
				return errors.New("the failures' reader is another caller's")
			}
			return nil
		},
		"the tab Upstream": func(s *Server, ctx context.Context, manages bool) error {
			ctx, acc, err := s.downloadAccess(ctx, askedKey)
			if err != nil {
				return err
			}
			repo, err := s.o.Repositories.Reader.ByName(ctx, askedKey)
			if err != nil {
				return err
			}
			c, err := s.catalogueCallOf(ctx, acc, askedKey, repo)
			if err == nil && (c.manager != manages || (s.catalogueUpstream(c) != nil) != manages) {
				err = errors.New("the tab is another caller's")
			}
			return err
		},
		"the mirror's failures": func(s *Server, ctx context.Context, manages bool) error {
			ctx, acc, err := s.downloadAccess(ctx, askedKey)
			if err != nil {
				return err
			}
			upstream, err := s.mirrorUpstreamReader(ctx, acc, askedKey)
			if err == nil && upstream != manages {
				err = errors.New("the failures' reader is another caller's")
			}
			return err
		},
		"the requests for an allow": func(s *Server, ctx context.Context, manages bool) error {
			_, _, _, manager, err := s.requestSetup(ctx, askedKey)
			if err == nil && manager != manages {
				err = errors.New("the list is another caller's")
			}
			return err
		},
		"a preview's failure": func(s *Server, ctx context.Context, _ bool) error {
			ctx, acc, err := s.downloadAccess(ctx, askedKey)
			if err != nil {
				return err
			}
			s.o.RemoteDownloads.Describer = plainDescriber{}
			_ = s.previewFailure(ctx, acc, downloadTarget{Key: askedKey, Format: "npm"}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "it failed"))
			return nil
		},
	}
	for caller, manages := range map[string]bool{"mia": false, "": false, "lead": true} {
		for name, read := range reads {
			t.Run("R-AUTHZ-029 "+map[string]string{"mia": "a reader", "": "an anonymous reader", "lead": "a manager"}[caller]+", "+name, func(t *testing.T) {
				s, _, rec, reg := askedServer(t, m, askedSource{})
				if err := read(s, askedCaller(t, caller), manages); err != nil {
					t.Fatal(err)
				}
				if n := refusalsCounted(t, reg); len(rec.events) != 0 || n != 0 {
					t.Errorf("%d events (%+v) and %v refused decisions, want none", len(rec.events), rec.events, n)
				}
			})
		}
	}
}

// plainDescriber words a failure by its text.
type plainDescriber struct{}

func (plainDescriber) Attempt(ctx context.Context) context.Context { return ctx }
func (plainDescriber) Describe(_ context.Context, err error) remotecuration.Failure {
	return remotecuration.Failure{Detail: err.Error()}
}

// refusalsCounted is the sum of quader_authz_decisions_total over the refused decisions.
func refusalsCounted(t *testing.T, reg *prometheus.Registry) (n float64) {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() != "quader_authz_decisions_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "outcome" && l.GetValue() == "deny" {
					n += m.GetCounter().GetValue()
				}
			}
		}
	}
	return n
}

// deniedActions are the actions of the refusals recorded, one entry an event.
func deniedActions(t *testing.T, rec *captureRecorder) (out []string) {
	t.Helper()
	for _, ev := range rec.events {
		var d struct {
			Repository string `json:"repository"`
			Action     string `json:"required_action"`
		}
		if err := json.Unmarshal(ev.Details, &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d.Repository+" "+d.Action)
	}
	return out
}

// TestR_AUTHZ_029_ARefusedActRecordsOneRefusal: an act that needs manage records its refusal once, for the right it needed at the
// repository it named, also where the answer is the 404 of what does not exist; an act another right admits records none. Asked of the
// real decision point: mia reads by the level, pia started what the queue calls hers, lead is a Maintainer and pol an Owner of the
// project. Unit, milliseconds, a queue of a dozen entries.
func TestR_AUTHZ_029_ARefusedActRecordsOneRefusal(t *testing.T) {
	m := twoNames()
	m.rows = append(m.rows,
		queue.Row{ID: "row-asked", RepoID: 1, Name: "left-pad", Version: "3.0.0", Origin: remotecuration.OriginRequest, State: remotecuration.StateDone},
		queue.Row{ID: "row-done", RepoID: 1, Name: "left-pad", Version: "4.0.0", Origin: remotecuration.OriginPerson, StartedBy: queueUsers["pia"], State: remotecuration.StateDone})
	m.bulks = append(m.bulks, queue.Bulk{ID: "bulk-asked", RepoID: 1, Level: queue.LevelPackage, Subject: "left-pad", Origin: remotecuration.OriginRequest})
	const manage = "it/npm-remote manage"
	call := func(h func(*Server, http.ResponseWriter, *http.Request)) func(*Server, context.Context) error {
		return func(s *Server, ctx context.Context) error {
			w := httptest.NewRecorder()
			h(s, w, httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/x", nil))
			if w.Code >= 400 {
				return errs.E(map[int]errs.Kind{404: errs.NotFound, 403: errs.Forbidden}[w.Code], "answered", w.Body.String())
			}
			return nil
		}
	}
	startIn := func(key qname.Repo, in downloadRequest, delivers deliversOnly) func(*Server, context.Context) error {
		return func(s *Server, ctx context.Context) error {
			ctx, acc, err := s.downloadAccess(ctx, key)
			if err != nil {
				return err
			}
			_, err = s.mayStart(ctx, acc, downloadTarget{ID: 1, Key: key, Format: "npm", Rules: delivers}, in)
			return err
		}
	}
	start := func(in downloadRequest, delivers deliversOnly) func(*Server, context.Context) error {
		return startIn(askedKey, in, delivers)
	}
	version := downloadRequest{Level: string(queue.LevelVersion), Name: "left-pad", Version: "1.0.0"}
	delivered := deliversOnly{"left-pad@1.0.0": true}
	cancelRow := func(id string) func(*Server, context.Context) error {
		return call(func(s *Server, w http.ResponseWriter, r *http.Request) {
			s.CancelRemoteDownload(w, r, "it", "npm-remote", id, gen.CancelRemoteDownloadParams{})
		})
	}
	retryRow := func(id string) func(*Server, context.Context) error {
		return call(func(s *Server, w http.ResponseWriter, r *http.Request) {
			s.RetryRemoteDownload(w, r, "it", "npm-remote", id, gen.RetryRemoteDownloadParams{})
		})
	}
	cancelBulk := func(id string) func(*Server, context.Context) error {
		return call(func(s *Server, w http.ResponseWriter, r *http.Request) {
			s.CancelRemoteDownloadBulk(w, r, "it", "npm-remote", id, gen.CancelRemoteDownloadBulkParams{})
		})
	}
	validate := func(s *Server, ctx context.Context) error {
		project := "it"
		return s.mayValidate(httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/authz/validate-policy", nil), &project)
	}
	for _, c := range []struct {
		name, caller string
		act          func(*Server, context.Context) error
		refused      []string
	}{
		{"a start of a version the rules do not deliver", "mia", start(version, nil), []string{manage}},
		{"a start of a package", "mia", start(downloadRequest{Level: string(queue.LevelPackage), Name: "left-pad"}, delivered), []string{manage}},
		{"a start of a package by a manager", "lead", start(downloadRequest{Level: string(queue.LevelPackage), Name: "left-pad"}, delivered), nil},
		{"a start of a version the caller may populate", "mia", start(version, delivered), nil},
		{"a read of the index the caller may populate", "mia", start(downloadRequest{Level: levelIndex}, delivered), nil},
		{"a start of a delivered version without the populate right", "mia", startIn(hiddenKey, version, delivered), []string{"it/hidden-remote manage"}},
		{"a cancel of another's row", "mia", cancelRow("row-done"), []string{manage}},
		{"a cancel of the caller's own row", "pia", cancelRow("row-done"), nil},
		{"a retry of the caller's own row the rules do not deliver", "pia", retryRow("row-done"), []string{manage}},
		{"a cancel of a request's row", "mia", cancelRow("row-asked"), []string{manage}},
		{"a retry of a request's row", "mia", retryRow("row-asked"), []string{manage}},
		{"a cancel of a row that does not exist", "mia", cancelRow("row-none"), nil},
		{"a cancel of a request's row by a manager", "lead", cancelRow("row-asked"), nil},
		{"a retry of everything", "mia", call(func(s *Server, w http.ResponseWriter, r *http.Request) {
			s.RetryRemoteDownloads(w, r, "it", "npm-remote", gen.RetryRemoteDownloadsParams{})
		}), []string{manage}},
		{"a cancel of another's bulk", "mia", cancelBulk("section-pia"), []string{manage}},
		{"a cancel of a request's bulk", "mia", cancelBulk("bulk-asked"), []string{manage}},
		{"a pause of a sync", "mia", call(func(s *Server, w http.ResponseWriter, r *http.Request) {
			s.PauseRemoteDownloadSync(w, r, "it", "npm-remote", "kept-pia", gen.PauseRemoteDownloadSyncParams{})
		}), []string{manage}},
		{"a decision on a request for an allow", "mia", func(s *Server, ctx context.Context) error {
			_, _, _, err := s.requestDecider(ctx, askedKey)
			return err
		}, []string{manage}},
		{"a decision on a request for an allow by a manager", "lead", func(s *Server, ctx context.Context) error {
			_, _, _, err := s.requestDecider(ctx, askedKey)
			return err
		}, nil},
		{"a pass of a mirror", "mia", func(s *Server, ctx context.Context) error { return s.requireMirrorWriter(ctx, askedKey) }, []string{manage}},
		{"a pass of a hidden mirror", "mia", func(s *Server, ctx context.Context) error { return s.requireMirrorWriter(ctx, hiddenKey) }, []string{"it/hidden-remote manage"}},
		{"a pass of a mirror by an Owner", "pol", func(s *Server, ctx context.Context) error { return s.requireMirrorWriter(ctx, askedKey) }, nil},
		{"the status of a hidden mirror", "mia", func(s *Server, ctx context.Context) error {
			_, _, err := s.requireMirrorReader(ctx, hiddenKey)
			return err
		}, []string{"it/hidden-remote manage"}},
		{"a validation of a project's policy by its Owner", "pol", validate, nil},
		{"a validation of a project's policy by a Maintainer", "lead", validate, []string{" policies:read"}},
	} {
		t.Run("R-AUTHZ-029 "+c.name, func(t *testing.T) {
			copied := *m
			s, _, rec, _ := askedServer(t, &copied, askedSource{})
			s.o.RemoteDownloads.Decider = deliversOnly{}
			err := c.act(s, askedCaller(t, c.caller))
			if refused := errs.KindOf(err) == errs.Forbidden || errs.KindOf(err) == errs.NotFound; refused != (c.refused != nil) && c.name != "a cancel of a row that does not exist" {
				t.Errorf("answered %v, want refused %v", err, c.refused != nil)
			}
			if got := deniedActions(t, rec); !slices.Equal(got, c.refused) {
				t.Errorf("the refusals recorded %q, want %q", got, c.refused)
			}
		})
	}
}

// readOnlyEndpoint makes every write on the endpoint partners read-only, as exposure rules do.
type readOnlyEndpoint struct{}

func (readOnlyEndpoint) Admits(_ *authz.Index, endpoint string, _ authz.Coordinate, a authz.Action) authz.CeilingVerdict {
	if endpoint == "partners" && a != authz.Read {
		return authz.CeilingReadOnly
	}
	return authz.CeilingAdmits
}

// TestR_AUTHZ_029_TheQuestionAnswersAsTheDecision: whether a caller holds manage is the same as a question and as a decision: by a role,
// without one, without a credential, under a token's scope that narrows it to one package or leaves it out, on an endpoint whose exposure
// makes it read-only, for a repository, a package and a repository that does not exist; and the question brings the request's index up to
// a repository created after the request began, which the decision alone would refuse. Unit, the real decision point, milliseconds.
func TestR_AUTHZ_029_TheQuestionAnswersAsTheDecision(t *testing.T) {
	late := false
	e, err := authz.New(authz.Options{
		Source: askedSource{late: &late}, Changes: noChanges{}, Formats: catalog.Default(), Ceiling: readOnlyEndpoint{},
		Config: config.Authz{HideExistence: true, Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err == nil {
		err = e.Refresh(t.Context())
	}
	if err != nil {
		t.Fatal(err)
	}
	reads, err := scope.ParseStored([]byte(`{"repositories":[{"repositories":["it/*"],"actions":["read"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	readOnly := queueCaller(t, "lead", false)
	readOnly.Credential.Scope, readOnly.Credential.TokenID = &reads, "tok-reads"
	holder := func(p *httpcaller.Principal, endpoint string) (context.Context, *edge.Access) {
		ctx := t.Context()
		if p != nil {
			ctx = httpcaller.WithPrincipal(ctx, *p)
		}
		sub := SubjectFrom(ctx)
		sub.Endpoint = endpoint
		acc, err := edge.Begin(ctx, e, sub)
		if err != nil {
			t.Fatal(err)
		}
		return ctx, acc
	}
	lead, mia, narrowed := queueCaller(t, "lead", false), queueCaller(t, "mia", false), queueCaller(t, "lead", true)
	yes := map[string]int{}
	for _, c := range []struct {
		name, endpoint string
		p              *httpcaller.Principal
	}{
		{"a Maintainer", "", &lead},
		{"a reader", "", &mia},
		{"nobody", "", nil},
		{"a token that manages one package", "", &narrowed},
		{"a token that reads", "", &readOnly},
		{"a Maintainer on a read-only endpoint", "partners", &lead},
	} {
		ctx, acc := holder(c.p, c.endpoint)
		for _, at := range []authz.CheckItem{
			{Repository: askedKey},
			{Repository: askedKey, Package: "left-pad", Path: "left-pad"},
			{Repository: askedKey, Package: "express", Path: "express"},
			{Repository: hiddenKey},
			{Repository: qname.Repo{Project: "it", Key: "none"}},
		} {
			decided := acc.Decide(ctx, authz.Coordinate{Repository: at.Repository, Package: at.Package, Path: at.Path, Kind: authz.KindWrite, Actions: []authz.Action{authz.Manage}}).Allowed()
			if asked := acc.Manages(ctx, at); asked != decided {
				t.Errorf("%s, %+v: the question %v, the decision %v", c.name, at, asked, decided)
			}
			if decided {
				yes[c.name]++
			}
		}
	}
	if yes["a Maintainer"] != 4 || yes["a token that manages one package"] == 0 || len(yes) != 2 {
		t.Errorf("manage held %v, want the Maintainer on what exists and the token on its package", yes)
	}

	ctx, acc := holder(&lead, "")
	late = true
	if err := e.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !acc.Manages(ctx, authz.CheckItem{Repository: lateKey}) || !acc.Decide(ctx, manageCoordinate(lateKey)).Allowed() {
		t.Error("a repository created after the request began: the question or the decision after it says no")
	}
}
