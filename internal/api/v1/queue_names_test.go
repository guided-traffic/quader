package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// queueSource is the decision point's snapshot of the remotes of the project it, all internal: npm-remote, deb-remote and the unlisted
// files-remote. lead is a Maintainer of the project; every other signed-in user reads by the level.
type queueSource struct{}

var queueRemotes = []downloadTarget{
	{ID: 1, Key: qname.Repo{Project: "it", Key: "npm-remote"}, Format: "npm"},
	{ID: 2, Key: qname.Repo{Project: "it", Key: "deb-remote"}, Format: "deb"},
	{ID: 3, Key: qname.Repo{Project: "it", Key: "files-remote"}, Format: "generic"},
}

// queueUsers are the principals' IDs by name.
var queueUsers = map[string]string{
	"lead": "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", "mia": "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e02", "pia": "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e03",
	"pol": "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e04", "other": "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e05",
}

func (queueSource) Snapshot(context.Context) (*authz.Snapshot, error) {
	s := &authz.Snapshot{
		Started:  time.Now(),
		Projects: []q.AuthzBuildProjectsRow{{ID: "p1", Key: "it", Visibility: "private"}},
		ProjectMembers: []q.AuthzBuildProjectMembersRow{
			{ProjectID: "p1", PrincipalID: queueUsers["lead"], PrincipalKind: "user", PrincipalName: "lead", Role: "maintainer"},
		},
	}
	for _, t := range queueRemotes {
		cfg := `{}`
		if t.Format == "generic" {
			cfg = `{"unlisted":true}`
		}
		s.Repositories = append(s.Repositories, q.AuthzBuildRepositoriesRow{
			ID: t.ID, Key: t.Key.Key, Class: "remote", Format: t.Format, Config: json.RawMessage(cfg), ProjectID: "p1", ProjectKey: "it",
			VisibilityArtifacts: "internal", VisibilityWiki: "internal",
		})
	}
	return s, nil
}

func (queueSource) Epochs(context.Context) (authz.Label, error) { return authz.Label{}, nil }

// memQueue is a queue in memory, narrowed by a Filter as the statements of remote_downloads.sql narrow theirs. calls counts what the
// operations asked of it.
type memQueue struct {
	queue.Store
	rows  []queue.Row
	bulks []queue.Bulk
	syncs []queue.Sync
	calls int
}

type memQueueTx struct {
	queue.Tx
	m *memQueue
}

func rowShown(s *queue.Shown, r queue.Row) bool {
	return s == nil || (r.Probe != nil && r.Probe.Index) || slices.Contains(s.Names, r.Name)
}

func subjectShown(s *queue.Shown, level queue.Level, subject, by string) bool {
	switch {
	case s == nil:
		return true
	case level == queue.LevelPackage:
		return slices.Contains(s.Names, subject)
	}
	return s.Sections || (by != "" && by == s.StartedBy)
}

func (m *memQueue) List(_ context.Context, f queue.Filter) (out []queue.Row, _ error) {
	m.calls++
	for _, r := range m.rows {
		if r.RepoID == f.RepoID && rowShown(f.Shown, r) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memQueue) StateCounts(ctx context.Context, f queue.Filter) (c queue.Counts, _ error) {
	rows, _ := m.List(ctx, f)
	c.Waiting = int64(len(rows)) // every row of these tests waits
	return c, nil
}

func (m *memQueue) Names(_ context.Context, repoID int64, _ int) (out []string, _ error) {
	for _, r := range m.rows {
		if r.RepoID == repoID && (r.Probe == nil || !r.Probe.Index) {
			out = append(out, r.Name)
		}
	}
	for _, b := range m.bulks {
		if b.RepoID == repoID && b.Level == queue.LevelPackage {
			out = append(out, b.Subject)
		}
	}
	for _, s := range m.syncs {
		if s.RepoID == repoID && s.Level == queue.LevelPackage {
			out = append(out, s.Subject)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func (m *memQueue) ListBulks(_ context.Context, f queue.BulkFilter) (out []queue.Bulk, _ map[string]map[string]int64, _ error) {
	for _, b := range m.bulks {
		if b.RepoID == f.RepoID && subjectShown(f.Shown, b.Level, b.Subject, b.StartedBy) {
			out = append(out, b)
		}
	}
	return out, nil, nil
}

func (m *memQueue) ListSyncs(_ context.Context, f queue.BulkFilter) (out []queue.Sync, _ map[string]queue.Bulk, _ map[string]map[string]int64, _ error) {
	for _, s := range m.syncs {
		if s.RepoID == f.RepoID && subjectShown(f.Shown, s.Level, s.Subject, s.CreatedBy) {
			out = append(out, s)
		}
	}
	return out, nil, nil, nil
}

func (m *memQueue) GetRow(_ context.Context, id string, repoID int64) (queue.Row, bool, error) {
	i := slices.IndexFunc(m.rows, func(r queue.Row) bool { return r.ID == id && r.RepoID == repoID })
	if i < 0 {
		return queue.Row{}, false, nil
	}
	return m.rows[i], true, nil
}

func (m *memQueue) GetBulk(_ context.Context, id string, repoID int64) (queue.Bulk, map[string]int64, bool, error) {
	i := slices.IndexFunc(m.bulks, func(b queue.Bulk) bool { return b.ID == id && b.RepoID == repoID })
	if i < 0 {
		return queue.Bulk{}, nil, false, nil
	}
	return m.bulks[i], nil, true, nil
}

func (m *memQueue) GetSync(_ context.Context, repoID int64, id string) (queue.Sync, *queue.Bulk, map[string]int64, bool, error) {
	i := slices.IndexFunc(m.syncs, func(s queue.Sync) bool { return s.ID == id && s.RepoID == repoID })
	if i < 0 {
		return queue.Sync{}, nil, nil, false, nil
	}
	return m.syncs[i], nil, nil, true, nil
}

func (m *memQueue) Limit(context.Context, int64) (queue.Limit, bool, error) {
	return queue.Limit{}, false, nil
}

func (m *memQueue) InTx(_ context.Context, fn func(queue.Tx) error) error {
	m.calls++
	return fn(memQueueTx{m: m})
}

func (m *memQueue) Within(ctx context.Context, _ meta.Tx, fn func(queue.Tx) error) error {
	return m.InTx(ctx, fn)
}

func (memQueueTx) LockRepository(context.Context, int64) (bool, error) { return true, nil }
func (memQueueTx) Counts(context.Context, int64) (int, int, error)     { return 0, 0, nil }
func (memQueueTx) Limit(context.Context, int64) (queue.Limit, bool, error) {
	return queue.Limit{}, false, nil
}

func (memQueueTx) Due(context.Context, int64, time.Time, int) ([]queue.Row, error) { return nil, nil }

func (memQueueTx) LastFailed(context.Context, int64, string, string, time.Time) (queue.Row, bool, error) {
	return queue.Row{}, false, nil
}

func (t memQueueTx) Active(_ context.Context, repoID int64, name string, versions []string) (out []queue.Row, _ error) {
	for _, r := range t.m.rows {
		if r.RepoID == repoID && r.Name == name && slices.Contains(versions, r.Version) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (t memQueueTx) Insert(_ context.Context, r queue.Row) (queue.Row, bool, error) {
	r.ID, r.State = "started", remotecuration.StateWaiting
	t.m.rows = append(t.m.rows, r)
	return r, true, nil
}

func (t memQueueTx) SyncOfSubject(_ context.Context, repoID int64, level queue.Level, subject string) (queue.Sync, bool, error) {
	i := slices.IndexFunc(t.m.syncs, func(s queue.Sync) bool { return s.RepoID == repoID && s.Level == level && s.Subject == subject })
	if i < 0 {
		return queue.Sync{}, false, nil
	}
	return t.m.syncs[i], true, nil
}

func (t memQueueTx) RetryMatching(ctx context.Context, f queue.Filter, _, _ int) ([]string, error) {
	rows, _ := t.m.List(ctx, f)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out, nil
}

// wholeScope reads every name of every repository.
type wholeScope struct{ authz.ReadScope }

func (wholeScope) Shape(qname.Repo) authz.ReadShape { return authz.ReadAll }

// everyName are the reads of a caller who reads the whole repository.
var everyName = nameReads{scope: wholeScope{}}

// memTxStore runs a transaction of no database.
type memTxStore struct{ Store }

type memMetaTx struct{ meta.TxState }

func (memTxStore) InTx(_ context.Context, fn func(meta.Tx) error) error { return fn(&memMetaTx{}) }

// queueServer is the API over m and the real decision point of queueSource.
func queueServer(t *testing.T, m *memQueue) *Server {
	t.Helper()
	e, err := authz.New(authz.Options{
		Source: queueSource{}, Changes: noChanges{}, Formats: catalog.Default(),
		Config: config.Authz{HideExistence: true, Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	svc, err := queue.New(queue.Options{Store: m})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{
		Authz: AuthzServices{Engine: e}, Repositories: RepositoryServices{Authz: e},
		RemoteDownloads: RemoteDownloadsServices{Queue: svc, Settings: config.ProxyDownloads{MaxVersionsPerBulk: 10, MaxBytesPerBulk: 1 << 20}},
	}
	o.API.Config, o.API.Store = apiConfigForTest(), memTxStore{}
	o.API.Config.MaxRequestBodyBytes = 1 << 16
	o.API.Paging = edgetest.Paging(o.API.Config)
	s := New(o)
	s.remoteOf = func(_ context.Context, key qname.Repo) (downloadTarget, error) {
		return queueRemotes[slices.IndexFunc(queueRemotes, func(t downloadTarget) bool { return t.Key == key })], nil
	}
	return s
}

// The callers: mia and lead read everything, by the level and by the role; pia, pol and lead's token read the package
// left-pad (and left-held, which the catalogue's test holds back by a rule) and no other.
func queueCaller(t *testing.T, id string, narrowed bool) httpcaller.Principal {
	t.Helper()
	p := httpcaller.Principal{Kind: httpcaller.KindUser, ID: queueUsers[id], Name: id}
	if narrowed {
		sc, err := scope.ParseStored([]byte(`{"repositories":[{"repositories":["it/*"],"packages":{"include":["left-pad","left-held"]},"actions":["read","manage"]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		p.Credential.Scope, p.Credential.TokenID = &sc, "tok-"+id
	}
	return p
}

// answer is what an operation answered: its status and its document.
type queueAnswer struct {
	status int
	doc    map[string]any
}

func askQueue(t *testing.T, p httpcaller.Principal, method, body string, h func(http.ResponseWriter, *http.Request)) queueAnswer {
	t.Helper()
	r := httptest.NewRequestWithContext(httpcaller.WithPrincipal(t.Context(), p), method, "/api/v1/projects/it/repositories/r/downloads", strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", MediaJSON)
	}
	w := httptest.NewRecorder()
	h(w, r)
	a := queueAnswer{status: w.Code}
	if err := json.NewDecoder(bytes.NewReader(w.Body.Bytes())).Decode(&a.doc); err != nil {
		t.Fatalf("%d %q: %v", w.Code, w.Body, err)
	}
	return a
}

// ids are the ids of a page's items.
func (a queueAnswer) ids() string {
	items, _ := a.doc["items"].([]any)
	out := make([]string, len(items))
	for i, it := range items {
		out[i], _ = it.(map[string]any)["id"].(string)
	}
	return strings.Join(out, " ")
}

// twoNames is npm-remote's queue of two packages: a row, a bulk and a sync of each, a sub-section's bulk and sync of another person and
// of pia, and a row of pia's bulk that names the package pia does not read.
func twoNames() *memQueue {
	m := &memQueue{}
	for _, n := range []struct{ id, name string }{{"left", "left-pad"}, {"secret", "secret-lib"}} {
		m.rows = append(m.rows, queue.Row{ID: "row-" + n.id, RepoID: 1, Name: n.name, Version: "1.0.0", Origin: remotecuration.OriginClient, State: remotecuration.StateWaiting})
		m.bulks = append(m.bulks, queue.Bulk{ID: "bulk-" + n.id, RepoID: 1, Level: queue.LevelPackage, Subject: n.name, StartedBy: queueUsers["pia"], Origin: remotecuration.OriginBulk})
		m.syncs = append(m.syncs, queue.Sync{ID: "sync-" + n.id, RepoID: 1, Level: queue.LevelPackage, Subject: n.name, CreatedBy: queueUsers["pia"]})
	}
	for _, by := range []string{"other", "pia"} {
		m.bulks = append(m.bulks, queue.Bulk{ID: "section-" + by, RepoID: 1, Level: queue.LevelSection, Subject: "@" + by, StartedBy: queueUsers[by], Origin: remotecuration.OriginBulk})
		m.syncs = append(m.syncs, queue.Sync{ID: "kept-" + by, RepoID: 1, Level: queue.LevelSection, Subject: "@" + by, CreatedBy: queueUsers[by]})
	}
	m.rows = append(m.rows, queue.Row{
		ID: "row-mine", RepoID: 1, Name: "secret-lib", Version: "2.0.0", Origin: remotecuration.OriginBulk, BulkID: "section-pia", StartedBy: queueUsers["pia"],
		State: remotecuration.StateWaiting,
	})
	return m
}

// TestR_CUR_005_TheQueueShowsOnlyTheNamesTheCallerReads: whoever reads one of two packages of a remote was shown the queue's rows, bulks
// and syncs of both (SR-009). A row and a package's bulk and sync are decided by the name alone, their starter and a manager included; a
// sub-section's by the reader of everything, the manager and its starter; what is not shown answers 404 like what does not exist, on its
// read and on every act. Unit: the handlers over a decision point of three repositories and a queue of eleven entries, milliseconds.
func TestR_CUR_005_TheQueueShowsOnlyTheNamesTheCallerReads(t *testing.T) {
	const all = "row-left row-secret row-mine"
	for _, tc := range []struct {
		name               string
		caller             httpcaller.Principal
		rows, bulks, syncs string
		manages            bool
	}{
		{"a reader of the whole repository", queueCaller(t, "mia", false), all, "bulk-left bulk-secret section-other section-pia", "sync-left sync-secret kept-other kept-pia", false},
		{"a manager", queueCaller(t, "lead", false), all, "bulk-left bulk-secret section-other section-pia", "sync-left sync-secret kept-other kept-pia", true},
		{"a reader of one name, who started a sub-section", queueCaller(t, "pia", true), "row-left", "bulk-left section-pia", "sync-left kept-pia", false},
		{"another reader of one name", queueCaller(t, "pol", true), "row-left", "bulk-left", "sync-left", false},
		{"a manager whose token reads one name", queueCaller(t, "lead", true), "row-left", "bulk-left section-other section-pia", "sync-left kept-other kept-pia", true},
	} {
		t.Run("R-CUR-005 "+tc.name, func(t *testing.T) {
			m := twoNames()
			s := queueServer(t, m)
			list := askQueue(t, tc.caller, http.MethodGet, "", func(w http.ResponseWriter, r *http.Request) {
				s.ListRemoteDownloads(w, r, "it", "npm-remote", gen.ListRemoteDownloadsParams{})
			})
			if list.ids() != tc.rows {
				t.Errorf("the rows: %d %q, want %q", list.status, list.ids(), tc.rows)
			}
			if c, _ := list.doc["counts"].(map[string]any); c["waiting"] != float64(len(strings.Fields(tc.rows))) {
				t.Errorf("the counts %v, want %d", c, len(strings.Fields(tc.rows)))
			}
			if a := askQueue(t, tc.caller, http.MethodGet, "", func(w http.ResponseWriter, r *http.Request) {
				s.ListRemoteDownloadBulks(w, r, "it", "npm-remote", gen.ListRemoteDownloadBulksParams{})
			}); a.ids() != tc.bulks {
				t.Errorf("the bulks: %d %q, want %q", a.status, a.ids(), tc.bulks)
			}
			if a := askQueue(t, tc.caller, http.MethodGet, "", func(w http.ResponseWriter, r *http.Request) {
				s.ListRemoteDownloadSyncs(w, r, "it", "npm-remote", gen.ListRemoteDownloadSyncsParams{})
			}); a.ids() != tc.syncs {
				t.Errorf("the syncs: %d %q, want %q", a.status, a.ids(), tc.syncs)
			}
			// found says what a read or an act of one entry must tell of it: 404 for one the lists do not show, anything else otherwise.
			found := func(what, id, shown string, h func(http.ResponseWriter, *http.Request)) {
				t.Helper()
				a := askQueue(t, tc.caller, http.MethodPost, "", h)
				if want := slices.Contains(strings.Fields(shown), id); (a.status != http.StatusNotFound) != want {
					t.Errorf("%s of %s: %d %v, want it found %v", what, id, a.status, a.doc["detail"], want)
				}
			}
			for _, r := range m.rows {
				found("the read", r.ID, tc.rows, func(w http.ResponseWriter, q *http.Request) { s.GetRemoteDownload(w, q, "it", "npm-remote", r.ID) })
				if !slices.Contains(strings.Fields(tc.rows), r.ID) {
					found("the retry", r.ID, "", func(w http.ResponseWriter, q *http.Request) {
						s.RetryRemoteDownload(w, q, "it", "npm-remote", r.ID, gen.RetryRemoteDownloadParams{})
					})
					found("the cancel", r.ID, "", func(w http.ResponseWriter, q *http.Request) {
						s.CancelRemoteDownload(w, q, "it", "npm-remote", r.ID, gen.CancelRemoteDownloadParams{})
					})
				}
			}
			for _, b := range m.bulks {
				found("the read", b.ID, tc.bulks, func(w http.ResponseWriter, q *http.Request) {
					s.GetRemoteDownloadBulk(w, q, "it", "npm-remote", b.ID)
				})
				if !slices.Contains(strings.Fields(tc.bulks), b.ID) {
					found("the cancel", b.ID, "", func(w http.ResponseWriter, q *http.Request) {
						s.CancelRemoteDownloadBulk(w, q, "it", "npm-remote", b.ID, gen.CancelRemoteDownloadBulkParams{})
					})
				}
			}
			for _, y := range m.syncs {
				if slices.Contains(strings.Fields(tc.syncs), y.ID) || !tc.manages {
					continue // the acts on a sync are the managers'; a caller without manage is refused before the sync is read
				}
				for what, h := range map[string]func(http.ResponseWriter, *http.Request){
					"the run": func(w http.ResponseWriter, q *http.Request) {
						s.RunRemoteDownloadSync(w, q, "it", "npm-remote", y.ID, gen.RunRemoteDownloadSyncParams{})
					},
					"the pause": func(w http.ResponseWriter, q *http.Request) {
						s.PauseRemoteDownloadSync(w, q, "it", "npm-remote", y.ID, gen.PauseRemoteDownloadSyncParams{})
					},
					"the resume": func(w http.ResponseWriter, q *http.Request) {
						s.ResumeRemoteDownloadSync(w, q, "it", "npm-remote", y.ID, gen.ResumeRemoteDownloadSyncParams{})
					},
					"the change": func(w http.ResponseWriter, q *http.Request) {
						q.Header.Set("If-Match", "*")
						s.UpdateRemoteDownloadSync(w, q, "it", "npm-remote", y.ID, gen.UpdateRemoteDownloadSyncParams{})
					},
					"the removal": func(w http.ResponseWriter, q *http.Request) {
						s.DeleteRemoteDownloadSync(w, q, "it", "npm-remote", y.ID, gen.DeleteRemoteDownloadSyncParams{})
					},
				} {
					found(what, y.ID, "", h)
				}
			}
			if tc.manages {
				a := askQueue(t, tc.caller, http.MethodPost, "", func(w http.ResponseWriter, r *http.Request) {
					s.RetryRemoteDownloads(w, r, "it", "npm-remote", gen.RetryRemoteDownloadsParams{})
				})
				if a.doc["retried"] != float64(len(strings.Fields(tc.rows))) {
					t.Errorf("the retry of every failed row: %d %v, want the %d rows shown", a.status, a.doc, len(strings.Fields(tc.rows)))
				}
			}
		})
	}
}

// TestR_CUR_012_A409NamesNoRowTheCallerIsNotShown: a manager whose token reads one name starts another that waits already, and keeps in
// sync one that is kept already: the 409 told the row, its ID and its state, and the sync's ID (SR-271). It says that the version waits or
// runs and that the package is kept, and nothing more; a row the caller reads stays in the answer. Unit, milliseconds.
func TestR_CUR_012_A409NamesNoRowTheCallerIsNotShown(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pkg   string
		shown bool
	}{{"a name the caller reads", "left-pad", true}, {"a name the caller does not read", "secret-lib", false}} {
		t.Run("R-CUR-012 "+tc.name, func(t *testing.T) {
			s := queueServer(t, twoNames())
			a := askQueue(t, queueCaller(t, "lead", true), http.MethodPost, `{"level":"version","name":"`+tc.pkg+`","version":"1.0.0"}`,
				func(w http.ResponseWriter, r *http.Request) {
					s.StartRemoteDownload(w, r, "it", "npm-remote", gen.StartRemoteDownloadParams{})
				})
			detail, _ := a.doc["detail"].(string)
			if _, carried := a.doc["download"]; a.status != http.StatusConflict || a.doc["code"] != "already_queued" || carried != tc.shown ||
				strings.Contains(detail, "row-") != tc.shown {
				t.Errorf("the start: %d %v, want 409 already_queued with the row %v", a.status, a.doc, tc.shown)
			}
			a = askQueue(t, queueCaller(t, "lead", true), http.MethodPost, `{"level":"package","name":"`+tc.pkg+`"}`,
				func(w http.ResponseWriter, r *http.Request) {
					s.CreateRemoteDownloadSync(w, r, "it", "npm-remote", gen.CreateRemoteDownloadSyncParams{})
				})
			detail, _ = a.doc["detail"].(string)
			if _, carried := a.doc["sync"]; a.status != http.StatusConflict || a.doc["code"] != "already_synced" || carried != tc.shown ||
				strings.Contains(detail, "sync-") != tc.shown {
				t.Errorf("the set-up: %d %v, want 409 already_synced with the sync %v", a.status, a.doc, tc.shown)
			}
			a = askQueue(t, queueCaller(t, "lead", true), http.MethodPost, `{"level":"package","name":"`+tc.pkg+`"}`,
				func(w http.ResponseWriter, r *http.Request) { s.PreviewRemoteDownload(w, r, "it", "npm-remote") })
			if y, _ := a.doc["sync"].(map[string]any); a.status != http.StatusOK || (y["existing"] != nil) != tc.shown {
				t.Errorf("the preview: %d %v, want the sync that exists named %v", a.status, a.doc, tc.shown)
			}
		})
	}
}

// TestR_CUR_005_AReadOfTheIndexShowsToEveryReader: a read of an upstream's index names a level and no package, and a lookup follows it by
// its row (Q-CUR-297): a reader of one name starts it and finds it by its ID, in the list and in the counts; a second such reader's start
// is answered with the row. Unit, milliseconds.
func TestR_CUR_005_AReadOfTheIndexShowsToEveryReader(t *testing.T) {
	s := queueServer(t, &memQueue{rows: []queue.Row{{ID: "row-secret", RepoID: 2, Name: "secret-lib", Version: "1.0-1", State: remotecuration.StateWaiting}}})
	start := func(p httpcaller.Principal) queueAnswer {
		return askQueue(t, p, http.MethodPost, `{"level":"index","section":"stable/main"}`, func(w http.ResponseWriter, r *http.Request) {
			s.StartRemoteDownload(w, r, "it", "deb-remote", gen.StartRemoteDownloadParams{})
		})
	}
	pia, pol := queueCaller(t, "pia", true), queueCaller(t, "pol", true)
	if a := start(pia); a.status != http.StatusAccepted || a.doc["download"].(map[string]any)["id"] != "started" {
		t.Fatalf("the start: %d %v", a.status, a.doc)
	}
	if a := start(pol); a.status != http.StatusConflict || a.doc["code"] != "already_queued" || a.doc["download"] == nil {
		t.Errorf("another reader's start: %d %v, want 409 already_queued with the row", a.status, a.doc)
	}
	for _, p := range []httpcaller.Principal{pia, pol} {
		if a := askQueue(t, p, http.MethodGet, "", func(w http.ResponseWriter, r *http.Request) {
			s.GetRemoteDownload(w, r, "it", "deb-remote", "started")
		}); a.status != http.StatusOK || a.doc["name"] != "stable/main" {
			t.Errorf("%s's read of the row: %d %v", p.Name, a.status, a.doc)
		}
		a := askQueue(t, p, http.MethodGet, "", func(w http.ResponseWriter, r *http.Request) {
			s.ListRemoteDownloads(w, r, "it", "deb-remote", gen.ListRemoteDownloadsParams{})
		})
		if c, _ := a.doc["counts"].(map[string]any); a.ids() != "started" || c["waiting"] != float64(1) {
			t.Errorf("%s's list: %q %v, want the read of the index alone", p.Name, a.ids(), a.doc["counts"])
		}
	}
}

// TestR_GENERIC_018_AnUnlistedRemotesQueueIsNoListingForItsLevel: whoever reads an unlisted remote only by its level is told no path of
// its queue: its lists answer 404 and so does a row by its ID; a member reads them. Unit, milliseconds.
func TestR_GENERIC_018_AnUnlistedRemotesQueueIsNoListingForItsLevel(t *testing.T) {
	s := queueServer(t, &memQueue{rows: []queue.Row{{ID: "row-file", RepoID: 3, Name: "drop/8d1f/build.zip", State: remotecuration.StateWaiting}}})
	for _, tc := range []struct {
		name   string
		caller httpcaller.Principal
		status int
	}{{"a reader by the level", queueCaller(t, "mia", false), http.StatusNotFound}, {"a member", queueCaller(t, "lead", false), http.StatusOK}} {
		for what, h := range map[string]func(http.ResponseWriter, *http.Request){
			"the list": func(w http.ResponseWriter, r *http.Request) {
				s.ListRemoteDownloads(w, r, "it", "files-remote", gen.ListRemoteDownloadsParams{})
			},
			"the bulks": func(w http.ResponseWriter, r *http.Request) {
				s.ListRemoteDownloadBulks(w, r, "it", "files-remote", gen.ListRemoteDownloadBulksParams{})
			},
			"the syncs": func(w http.ResponseWriter, r *http.Request) {
				s.ListRemoteDownloadSyncs(w, r, "it", "files-remote", gen.ListRemoteDownloadSyncsParams{})
			},
			"the row": func(w http.ResponseWriter, r *http.Request) {
				s.GetRemoteDownload(w, r, "it", "files-remote", "row-file")
			},
		} {
			t.Run("R-GENERIC-018 "+tc.name+", "+what, func(t *testing.T) {
				if a := askQueue(t, tc.caller, http.MethodGet, "", h); a.status != tc.status || (what == "the list" && tc.status == http.StatusOK && a.ids() != "row-file") {
					t.Errorf("%d %v, want %d", a.status, a.doc, tc.status)
				}
			})
		}
	}
}

// TestR_CUR_012_PastItsBoundAPartialReadersListSaysSo: a queue that names more packages than one answer decides is decided up to the
// bound, and the page says that entries may be missing; a reader of the whole repository asks for no name. Unit, a scope that reads
// nothing over names made in memory, a millisecond.
func TestR_CUR_012_PastItsBoundAPartialReadersListSaysSo(t *testing.T) {
	for _, tc := range []struct {
		names int
		want  bool
	}{{maxQueuedNames, false}, {maxQueuedNames + 1, true}} {
		_, incomplete, err := shownOf(t.Context(), manyNames{n: tc.names}, 1, nameReads{}, false)
		if page := markIncomplete(map[string]any{}, incomplete); err != nil || incomplete != tc.want || (page["incomplete"] == true) != tc.want {
			t.Errorf("R-CUR-012 %d names: incomplete %v, page %v, %v; want %v", tc.names, incomplete, page, err, tc.want)
		}
	}
	if shown, _, err := shownOf(t.Context(), nil, 1, everyName, false); shown != nil || err != nil {
		t.Errorf("R-CUR-012 a reader of the whole repository is narrowed to %v, %v", shown, err)
	}
}

// manyNames is a queue of n names.
type manyNames struct {
	queue.Reader
	n int
}

func (m manyNames) Names(_ context.Context, _ int64, bound int) ([]string, error) {
	return make([]string, min(m.n, bound)), nil
}
