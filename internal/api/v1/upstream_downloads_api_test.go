package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/fills"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// fakeUpstreamDownloads is the in-memory store of the downloads from upstreams: the view a read gets.
type fakeUpstreamDownloads struct{ v fills.View }

func (f fakeUpstreamDownloads) ReadUpstreamDownloads(context.Context) (fills.View, error) {
	return f.v, nil
}

func (f fakeUpstreamDownloads) ReadRunningDownloads(context.Context) (fills.View, error) {
	return fills.View{Now: f.v.Now, Live: f.v.Live}, nil
}

const (
	udPriya = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"
	udSam   = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10" // the caller of upstreamDownloadSetup
	udGone  = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a22"
	udRow   = "01937d4d-1a2b-7c3d-9e4f-5a6b7c8d9e0f"
)

// upstreamDownloadView holds three live rows (a fresh one of a worker with one download of a removed repository and 140 left out, a
// fresh one of packages, one whose replica stopped writing a minute ago) and three finished downloads (one of a removed repository).
func upstreamDownloadView() fills.View {
	t0 := time.Date(2026, 11, 24, 8, 40, 12, 0, time.UTC)
	total, speed := int64(65536), int64(8192)
	row, by := udRow, udSam
	return fills.View{
		Now: t0,
		Live: []fills.Live{
			{InstanceUID: "a", Replica: "quader-worker-1", WrittenAt: t0.Add(-time.Second), Age: time.Second, Omitted: 140, Downloads: []fills.Entry{
				{
					ID: "01937d4e-0000-7000-8000-000000000002", RepoID: 1, Name: "library/ubuntu", Version: "26.10", Path: "v2/library/ubuntu/blobs/sha256:1a",
					Bytes: 16384, Total: &total, Speed: &speed, StartedAt: t0.Add(-10 * time.Second), ElapsedMs: 9000,
					Origin: "queue", QueueOrigin: "person", QueueRow: udRow, By: udPriya,
				},
				{ID: "01937d4e-0000-7000-8000-000000000003", RepoID: 9, Name: "gone", Path: "gone-1.tgz", StartedAt: t0.Add(-5 * time.Second), Origin: "client"},
			}},
			{InstanceUID: "b", Replica: "quader-packages-1", WrittenAt: t0, Downloads: []fills.Entry{
				{
					ID: "01937d4e-0000-7000-8000-000000000001", RepoID: 2, Name: "@angular/core", Version: "22.0.1", Path: "@angular/core/-/core-22.0.1.tgz",
					Bytes: 100, StartedAt: t0.Add(-20 * time.Second), ElapsedMs: 20000, Origin: "client", By: udGone,
				},
			}},
			{InstanceUID: "c", Replica: "quader-worker-2", WrittenAt: t0.Add(-time.Minute), Age: time.Minute, Omitted: 3, Downloads: []fills.Entry{
				{ID: "01937d4e-0000-7000-8000-000000000004", RepoID: 1, Name: "stalled", StartedAt: t0.Add(-2 * time.Minute), Origin: "mirror"},
			}},
		},
		Finished: []fills.Finished{
			{
				ID: "01937d4c-0000-7000-8000-000000000001", RepoID: 2, Name: "lodash", Version: "4.17.21", Path: "lodash/-/lodash-4.17.21.tgz", Bytes: 3000,
				Total: &total, StartedAt: t0.Add(-3 * time.Second), FinishedAt: t0.Add(-time.Second), DurationMs: 1500, Outcome: fills.OutcomeCompleted,
				Origin: "client", By: &by, Replica: "quader-packages-1",
			},
			{
				ID: "01937d4c-0000-7000-8000-000000000002", RepoID: 1, Name: "library/alpine", Path: "v2/library/alpine/blobs/sha256:2b", Bytes: 10,
				StartedAt: t0.Add(-4 * time.Second), FinishedAt: t0.Add(-2 * time.Second), Outcome: fills.OutcomeFailed,
				Failure: &remotecuration.Failure{
					Class: remotecuration.ClassIntegrity, Side: remotecuration.SideUpstream, Step: remotecuration.StepVerify,
					Code: "upstream_integrity_mismatch", Address: "https://mirror.example.org/v2/library/alpine/blobs/sha256:2b", Status: 200,
					Detail: "mirror.example.org sent bytes that do not match what they are checked against. Another attempt ends the same.",
				},
				Origin: "queue", QueueOrigin: "bulk", QueueRow: &row, Replica: "quader-worker-1",
			},
			{ID: "01937d4c-0000-7000-8000-000000000003", RepoID: 9, Name: "gone", Outcome: fills.OutcomeCompleted, Origin: "mirror", Replica: "quader-worker-1"},
		},
		Repos: map[int64]fills.RepoName{
			1: {Project: "upstream", Key: "docker-hub", Format: "oci", URL: "https://mirror.example.org/"},
			2: {Project: "web", Key: "npm-remote", Format: "npm", URL: "https://registry.npmjs.org/"},
		},
		Principals: map[string]string{udPriya: "priya", udSam: "sam"},
	}
}

// R-OPS-052: the two operations answer the holders of content:metadata-read (the administrator, the auditor) in the document's shape and
// nobody else; a stale live row, its downloads and its count are left out; elapsedSeconds adds the age of the write; a removed
// repository's entries are left out of the list but counted as running; the summary counts the listed and the left-out downloads.
func TestR_OPS_052_TheDownloadsFromUpstreams(t *testing.T) {
	view := upstreamDownloadView()
	callers := map[string]sigCaller{
		"admin":            {name: "admin", caps: authz.RoleCapabilities(authz.RoleAdmin)},
		"auditor":          {name: "auditor", caps: authz.RoleCapabilities(authz.RoleAuditor)},
		"security-admin":   {name: "security-admin", caps: authz.RoleCapabilities(authz.RoleSecurityAdmin)},
		"repository-admin": {name: "repository-admin", caps: authz.RoleCapabilities(authz.RoleRepositoryAdmin)},
		"owner":            {name: "owner", roles: map[string]string{"web": "owner"}},
		"member":           {name: "member", roles: map[string]string{"web": "reader"}},
		"anonymous":        {name: "anonymous", anon: true},
	}
	want := map[string]int{"admin": 200, "auditor": 200, "security-admin": 403, "repository-admin": 403, "owner": 403, "member": 403, "anonymous": 401}
	if r := requirementOf(t, "listUpstreamDownloads"); r.Permission != string(authz.ContentMetadataRead) {
		t.Errorf("list: %+v", r)
	}
	if r := requirementOf(t, "getUpstreamDownloadSummary"); r.Permission != string(authz.ContentMetadataRead) {
		t.Errorf("summary: %+v", r)
	}
	for name, c := range callers {
		for _, path := range []string{"/api/v1/system/upstream-downloads", "/api/v1/system/upstream-downloads/summary"} {
			t.Run("R-OPS-052 "+name+" reads "+path+": "+http.StatusText(want[name]), func(t *testing.T) {
				s := upstreamDownloadSetup(t, c, view)
				if w := s.get(path); w.Code != want[name] {
					t.Fatalf("%d %s", w.Code, w.Body.String())
				}
			})
		}
	}

	t.Run("R-OPS-052 the list holds the fresh downloads of existing repositories in the order of their begin, and the last finished", func(t *testing.T) {
		s := upstreamDownloadSetup(t, callers["auditor"], view)
		h := newValidator(t).Handler(t, s.handler)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/upstream-downloads", nil))
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%d %q %s", w.Code, w.Header().Get("Cache-Control"), w.Body.String())
		}
		var got gen.UpstreamDownloadList
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		// Two fresh rows: three downloads and 140 left out; the stale row of quader-worker-2 and its three left out are not counted.
		if got.RunningCount != 143 || got.PollSeconds != 2 || len(got.Running) != 2 {
			t.Fatalf("count %d poll %v running %+v", got.RunningCount, got.PollSeconds, got.Running)
		}
		first, second := got.Running[0], got.Running[1]
		if first.Name != "@angular/core" || first.By != nil || first.Repository.Key != "npm-remote" || first.ElapsedSeconds != 20 {
			t.Errorf("the oldest first, the removed principal as nobody: %+v", first)
		}
		if second.Name != "library/ubuntu" || second.ElapsedSeconds != 10 || second.Total == nil || *second.Total != 65536 ||
			second.BytesPerSecond == nil || *second.BytesPerSecond != 8192 || second.QueueOrigin == nil || *second.QueueOrigin != gen.UpstreamDownloadQueuePerson ||
			second.QueueRow == nil || second.QueueRow.String() != udRow || second.By != nil || second.Replica != "quader-worker-1" {
			t.Errorf("the queued download, elapsed 9 s at the write plus 1 s of age, another person's and so nobody's to a caller without manage: %+v", second)
		}
		if len(got.Finished) != 2 {
			t.Fatalf("finished %+v", got.Finished)
		}
		done, failed := got.Finished[0], got.Finished[1]
		if done.Outcome != gen.UpstreamDownloadCompleted || done.DurationSeconds != 1.5 || done.BytesPerSecond == nil || *done.BytesPerSecond != 2000 ||
			done.Failure != nil || done.By == nil || done.By.Name != "sam" {
			t.Errorf("completed, the caller's own: %+v", done)
		}
		if failed.Outcome != gen.UpstreamDownloadFailed || failed.Failure == nil || failed.Failure.Class != gen.DownloadClassIntegrity ||
			failed.Failure.Code != "upstream_integrity_mismatch" || failed.BytesPerSecond != nil || failed.Total != nil {
			t.Errorf("failed, duration 0 without an average: %+v", failed)
		}
		// The auditor reads every repository's configuration: the failure's address and its time, the unit's end where it kept none.
		if f := failed.Failure; f == nil || f.Address == nil || *f.Address != "https://mirror.example.org/v2/library/alpine/blobs/sha256:2b" ||
			f.AddressWithheld || f.Status == nil || *f.Status != 200 || !f.At.Equal(view.Now.Add(-2*time.Second)) {
			t.Errorf("R-CUR-036 the auditor's failure: %+v", failed.Failure)
		}
	})

	// A holder of content:metadata-read who may not read a repository's configuration is told its failures as the queue tells a reader
	// of it (remote-curation.md Q-CUR-325, Q-CUR-331): the address withheld, the sentence without its host, and the upstream that is no
	// preset unnamed; the status and the class stay.
	t.Run("R-CUR-036 the panel draws the queue's line of the addresses", func(t *testing.T) {
		v := upstreamDownloadView()
		v.Limited = []fills.Limited{{
			Repo: fills.RepoName{Project: "upstream", Key: "docker-hub", Format: "oci"}, URL: "https://mirror.example.org/",
			Since: v.Now.Add(-time.Minute), Until: v.Now.Add(time.Minute), Waiting: 1,
		}}
		s := upstreamDownloadSetup(t, sigCaller{name: "reader", caps: []authz.Capability{authz.ContentMetadataRead}}, v)
		h := newValidator(t).Handler(t, s.handler)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/upstream-downloads", nil))
		var got gen.UpstreamDownloadList
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK || len(got.Finished) != 2 || len(got.Waiting) != 1 {
			t.Fatalf("%d %v %s", w.Code, err, w.Body.String())
		}
		f := got.Finished[1].Failure
		if f == nil || f.Address != nil || !f.AddressWithheld || f.Status == nil || *f.Status != 200 || strings.Contains(f.Detail, "mirror.example.org") {
			t.Errorf("R-CUR-036 the failure for a reader without the configuration: %+v", f)
		}
		if got.Waiting[0].Upstream != nil {
			t.Errorf("R-CUR-036 the held queue of an upstream that is no preset names %q to a reader without the configuration", *got.Waiting[0].Upstream)
		}
	})

	// A client's pull that two replicas served is one download, counted once; a failed unit names the file it failed at (R-OPS-049).
	t.Run("R-OPS-049 the records of one unit across replicas are one download, and a failure names its file", func(t *testing.T) {
		v := upstreamDownloadView()
		t0 := v.Now
		key := "c|1|library/ubuntu|" + udPriya
		v.Live = []fills.Live{
			{Replica: "quader-packages-1", Age: time.Second, Downloads: []fills.Entry{{
				ID: "01937d4e-0000-7000-8000-00000000000a", Unit: key, RepoID: 1,
				Name: "library/ubuntu", Version: "26.10", Parts: 3, Bytes: 300, StartedAt: t0.Add(-8 * time.Second), ElapsedMs: 7000, Origin: "client", By: udPriya,
			}}},
			{Replica: "quader-packages-2", Age: time.Second, Downloads: []fills.Entry{{
				ID: "01937d4e-0000-7000-8000-00000000000b", Unit: key, RepoID: 1,
				Name: "library/ubuntu", Parts: 2, Bytes: 150, Resumed: 50, StartedAt: t0.Add(-6 * time.Second), ElapsedMs: 5000, Origin: "client", By: udPriya,
			}}},
		}
		v.Finished[1].Unit, v.Finished[1].Parts, v.Finished[1].Failure.File = "q|"+udRow+"|job-1", 31, "library/alpine/_blobs/sha256:2b"
		s := upstreamDownloadSetup(t, callers["admin"], v)
		h := newValidator(t).Handler(t, s.handler)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/upstream-downloads", nil))
		var got gen.UpstreamDownloadList
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.RunningCount != 1 || len(got.Running) != 1 || got.Running[0].Bytes != 500 || got.Running[0].ResumedBytes != 50 || got.Running[0].Parts != 5 || got.Running[0].Version != "26.10" {
			t.Fatalf("one pull: %d %+v", got.RunningCount, got.Running)
		}
		failed := got.Finished[1]
		if failed.Parts != 31 || failed.Failure == nil || failed.Failure.File == nil || *failed.Failure.File != "library/alpine/_blobs/sha256:2b" {
			t.Errorf("the failed run: %+v", failed)
		}
	})

	t.Run("R-OPS-052 the summary counts what the list counts", func(t *testing.T) {
		s := upstreamDownloadSetup(t, callers["admin"], view)
		w := s.get("/api/v1/system/upstream-downloads/summary")
		var got gen.UpstreamDownloadSummary
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Running != 143 || got.PollSeconds != 2 {
			t.Fatalf("%v %s", err, w.Body.String())
		}
	})

	// A queue an upstream's rate limit holds is no running download, and the list says so with the upstream's name (remote-curation.md
	// R-CUR-011, Q-CUR-176): the preset's name where the remote's address is one, else the host.
	t.Run("R-CUR-011 the list names the queues an upstream's rate limit holds", func(t *testing.T) {
		limited := upstreamDownloadView()
		t0 := limited.Now
		limited.Limited = []fills.Limited{
			{
				Repo: fills.RepoName{Project: "upstream", Key: "docker-hub", Format: "oci"}, URL: "https://registry-1.docker.io/", Status: 429,
				Since: t0.Add(-10 * time.Minute), Until: t0.Add(30 * time.Minute), Waiting: 206,
			},
			{
				Repo: fills.RepoName{Project: "web", Key: "npm-remote", Format: "npm"}, URL: "https://npm.example.com/", Hinted: true,
				Since: t0.Add(-time.Minute), Until: t0.Add(time.Minute), Waiting: 3,
			},
		}
		s := upstreamDownloadSetup(t, callers["auditor"], limited)
		h := newValidator(t).Handler(t, s.handler)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/upstream-downloads", nil))
		var got gen.UpstreamDownloadList
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK || len(got.Waiting) != 2 {
			t.Fatalf("%d %v %s", w.Code, err, w.Body.String())
		}
		hub, npm := got.Waiting[0], got.Waiting[1]
		if hub.Upstream == nil || *hub.Upstream != "Docker Hub" || hub.Waiting != 206 || hub.Status == nil || *hub.Status != 429 || !hub.Until.Equal(t0.Add(30*time.Minute)) ||
			hub.Repository.Key != "docker-hub" || hub.Hinted {
			t.Errorf("the held queue of a preset: %+v", hub)
		}
		if npm.Upstream == nil || *npm.Upstream != "npm.example.com" || npm.Status != nil || !npm.Hinted {
			t.Errorf("the held queue of another upstream: %+v", npm)
		}
	})

	t.Run("R-OPS-052 a replica without the reader answers 503", func(t *testing.T) {
		s := upstreamDownloadSetup(t, callers["admin"], view, func(o *Options) { o.UpstreamDownloads = nil })
		if w := s.get("/api/v1/system/upstream-downloads"); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("%d", w.Code)
		}
	})
}

func upstreamDownloadSetup(t *testing.T, c sigCaller, v fills.View, opts ...func(*Options)) setup {
	t.Helper()
	authn := func(*http.Request) (httpcaller.Principal, error) {
		return httpcaller.Principal{Kind: httpcaller.KindUser, ID: udSam, Name: c.name}, nil
	}
	if c.anon {
		authn = nil
	}
	return newSetup(t, func(o *Options) {
		o.Access = sigAccess{c}
		o.UpstreamDownloads, o.UpstreamDownloadInterval = fakeUpstreamDownloads{v}, 2*time.Second
		for _, f := range opts {
			f(o)
		}
	}, authn)
}

// TestR_OPS_052_R_CUR_012_TheTopBarNamesWhomTheQueueNames: the top bar's downloads and the tab Downloads tell who caused a download by one
// rule: to who manages the repository, and to each caller for their own. To any other holder of content:metadata-read by is null, of a
// client's download as of a queued one, running or finished, and the download stays. Asked of the real decision point. Unit,
// milliseconds.
func TestR_OPS_052_R_CUR_012_TheTopBarNamesWhomTheQueueNames(t *testing.T) {
	s, _, _, _ := askedServer(t, twoNames(), askedSource{})
	at := time.Date(2026, 11, 24, 8, 40, 12, 0, time.UTC)
	by, row := queueUsers["pia"], udRow
	v := fills.View{
		Now: at,
		Live: []fills.Live{{InstanceUID: "a", WrittenAt: at, Downloads: []fills.Entry{
			{ID: "01937d4e-0000-7000-8000-000000000001", RepoID: 1, Name: "left-pad", StartedAt: at, Origin: "client", By: by},
			{ID: "01937d4e-0000-7000-8000-000000000002", RepoID: 1, Name: "lodash", StartedAt: at, Origin: "queue", QueueOrigin: "person", QueueRow: row, By: by},
		}}},
		Finished: []fills.Finished{
			{ID: "01937d4c-0000-7000-8000-000000000001", RepoID: 1, Name: "left-pad", Outcome: fills.OutcomeCompleted, Origin: "client", By: &by},
			{ID: "01937d4c-0000-7000-8000-000000000002", RepoID: 1, Name: "lodash", Outcome: fills.OutcomeCompleted, Origin: "queue", QueueOrigin: "person", QueueRow: &row, By: &by},
		},
		Repos:      map[int64]fills.RepoName{1: {Project: askedKey.Project, Key: askedKey.Key, Format: "npm", URL: "https://registry.example/"}},
		Principals: map[string]string{by: "pia"},
	}
	told := map[bool]int{}
	for user := range queueUsers {
		ctx := askedCaller(t, user)
		actx, acc, err := s.downloadAccess(ctx, askedKey)
		if err != nil {
			t.Fatal(err)
		}
		queued, _ := s.starter(actx, acc, downloadTarget{ID: 1, Key: askedKey, Format: "npm"}, by).(map[string]any)
		want := queued["id"] != nil
		told[want]++
		got := upstreamDownloadList(v, 2*time.Second, s.panelReaders(ctx), nil)
		if len(got.Running) != 2 || len(got.Finished) != 2 {
			t.Fatalf("%s reads %+v", user, got)
		}
		for _, d := range got.Running {
			if (d.By != nil) != want {
				t.Errorf("%s reads the running %s download of pia's by %+v, the queue tells it: %v", user, d.Origin, d.By, want)
			}
		}
		for _, d := range got.Finished {
			if (d.By != nil) != want {
				t.Errorf("%s reads the finished %s download of pia's by %+v, the queue tells it: %v", user, d.Origin, d.By, want)
			}
		}
	}
	if told[true] < 2 || told[false] == 0 {
		t.Errorf("the callers show both sides of the rule: %v", told)
	}
}

// countingRunning counts the reads of the running downloads.
type countingRunning struct {
	fakeUpstreamDownloads
	reads *int
}

func (c countingRunning) ReadRunningDownloads(ctx context.Context) (fills.View, error) {
	*c.reads++
	return c.fakeUpstreamDownloads.ReadRunningDownloads(ctx)
}

// R-CUR-012, Q-CUR-337: a running row of the queue carries the progress of its run as the top bar's list merges it (bytes, the total, the
// speed, the time with the age of the write); a row whose run is not published has none, and a page without a running row reads nothing.
func TestR_CUR_012_ARunningRowCarriesItsRunsProgress(t *testing.T) {
	reads := 0
	s := &Server{o: Options{UpstreamDownloads: countingRunning{fakeUpstreamDownloads{upstreamDownloadView()}, &reads}, UpstreamDownloadInterval: 2 * time.Second}}
	other := "01937d4d-1a2b-7c3d-9e4f-5a6b7c8d9e10"
	got := s.runningProgress(context.Background(), []queue.Row{
		{ID: udRow, State: remotecuration.StateRunning}, {ID: other, State: remotecuration.StateRunning},
	})
	p, ok := got[udRow]
	if !ok || p.Bytes != 16384 || p.Total == nil || *p.Total != 65536 || p.BytesPerSecond == nil || *p.BytesPerSecond != 8192 || p.ElapsedSeconds != 10 {
		t.Fatalf("progress = %+v, %v", p, ok)
	}
	if _, ok := got[other]; ok || len(got) != 1 {
		t.Errorf("a run not published has a progress: %+v", got)
	}
	if reads != 1 {
		t.Errorf("reads = %d", reads)
	}
	if p.WaitsForTurnUntil != nil {
		t.Errorf("a run that reads a file waits for its turn until %v", p.WaitsForTurnUntil)
	}
	if got := s.runningProgress(context.Background(), []queue.Row{{ID: udRow, State: remotecuration.StateWaiting}}); got != nil || reads != 1 {
		t.Errorf("a page without a running row read %d times: %+v", reads, got)
	}
}

// R-CUR-012, R-OPS-049: a run that waits for its turn under the remote's pace says until when, before its first file too, in the row's
// progress and in the top bar's list.
func TestR_CUR_012_ARunThatWaitsForItsTurnSaysUntilWhen(t *testing.T) {
	v := upstreamDownloadView()
	until := v.Now.Add(40 * time.Second)
	e := &v.Live[0].Downloads[0]
	e.Path, e.Parts, e.Bytes, e.Total, e.WaitsUntil = "", 0, 0, nil, &until
	s := &Server{o: Options{UpstreamDownloads: fakeUpstreamDownloads{v}, UpstreamDownloadInterval: 2 * time.Second}}
	got, ok := s.runningProgress(context.Background(), []queue.Row{{ID: udRow, State: remotecuration.StateRunning}})[udRow]
	if !ok || got.WaitsForTurnUntil == nil || !got.WaitsForTurnUntil.Equal(until) || got.Bytes != 0 {
		t.Errorf("the row's progress: %+v, %v", got, ok)
	}
	d := runningDownload(fills.RunningUnit{Entry: *e}, v.Repos[1], v.Principals, s.panelReaders(t.Context()))
	if d.WaitsForTurnUntil == nil || !d.WaitsForTurnUntil.Equal(until) || d.Parts != 0 || d.Path != "" {
		t.Errorf("the list's download: %+v", d)
	}
}
