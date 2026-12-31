package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/fills"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// recordingNames is a VersionNames that names the versions of names and records what it was asked for, by repository.
type recordingNames struct {
	names map[formats.NameVersion]formats.VersionName
	err   error
	asked map[string][]formats.NameVersion
	calls int
}

func (n *recordingNames) VersionNames(_ context.Context, repo formats.RepoRef, of []formats.NameVersion) (map[formats.NameVersion]formats.VersionName, error) {
	if n.asked == nil {
		n.asked = map[string][]formats.NameVersion{}
	}
	n.calls++
	n.asked[string(repo.Format)+" "+repo.Name.String()] = of
	if n.err != nil || repo.Format != "huggingface" {
		return nil, n.err
	}
	return n.names, nil
}

// commitNames names one commit of the model acme/muse by main and its date.
func commitNames(commit string) map[formats.NameVersion]formats.VersionName {
	return map[formats.NameVersion]formats.VersionName{{Name: "acme/muse", Version: commit}: {
		Refs: []formats.VersionRef{{Name: "main", Kind: "branch"}}, CommittedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}}
}

// TestR_CUR_012_ARowNamesACommitByItsRefsAndItsDate: a page's rows carry refs and committedAt where the repository's format names the
// version, asked for once and for the page's versions only; the version stays the hash. A row nothing names, one of another format and
// every row of a failed read carry neither member. Unit, milliseconds.
func TestR_CUR_012_ARowNamesACommitByItsRefsAndItsDate(t *testing.T) {
	commit, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	rows := []queue.Row{{ID: "1", Name: "acme/muse", Version: commit}, {ID: "2", Name: "acme/muse", Version: other}, {ID: "3", Name: "acme/muse"}}
	answer := func(n *recordingNames, format string) []map[string]any {
		s := &Server{o: Options{RemoteDownloads: RemoteDownloadsServices{Names: n}}}
		name := s.rowNamer(context.Background(), downloadTarget{ID: 4, Key: qname.Repo{Project: "web", Key: "hub"}, Format: format}, rows)
		var out []map[string]any
		for _, r := range rows {
			view := map[string]any{"version": r.Version}
			name(r, view)
			out = append(out, view)
		}
		return out
	}
	unnamed := []map[string]any{{"version": commit}, {"version": other}, {"version": ""}}

	n := &recordingNames{names: commitNames(commit)}
	got := answer(n, "huggingface")
	want := []map[string]any{{
		"version": commit, "refs": &[]gen.PackageVersionRef{{Name: "main", Kind: "branch"}}, "committedAt": time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}, unnamed[1], unnamed[2]}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the rows are\n%v\nwant\n%v", got, want)
	}
	asked := map[string][]formats.NameVersion{"huggingface web/hub": {{Name: "acme/muse", Version: commit}, {Name: "acme/muse", Version: other}}}
	if n.calls != 1 || !reflect.DeepEqual(n.asked, asked) {
		t.Errorf("asked %d times for %v, want once for %v", n.calls, n.asked, asked)
	}
	if got := answer(&recordingNames{names: commitNames(commit)}, "npm"); !reflect.DeepEqual(got, unnamed) {
		t.Errorf("rows of npm: %v", got)
	}
	if got := answer(&recordingNames{err: errors.New("no database")}, "huggingface"); !reflect.DeepEqual(got, unnamed) {
		t.Errorf("rows whose names could not be read: %v", got)
	}
}

// TestR_OPS_052_AListedDownloadNamesACommitAndTheSummaryAsksForNone: a running and a finished download of a model's commit carry refs and
// committedAt, those of other formats neither; the names of a repository are read once, and a failed read leaves the list whole. The
// summary, which the top bar of every page asks, reads no name. Unit, milliseconds.
func TestR_OPS_052_AListedDownloadNamesACommitAndTheSummaryAsksForNone(t *testing.T) {
	commit := strings.Repeat("a", 40)
	view := upstreamDownloadView()
	view.Repos[3] = fills.RepoName{Project: "upstream", Key: "hub", Format: "huggingface", URL: "https://huggingface.co/"}
	view.Live[1].Downloads = append(view.Live[1].Downloads, fills.Entry{
		ID: "01937d4e-0000-7000-8000-000000000008", RepoID: 3, Name: "acme/muse", Version: commit, StartedAt: view.Now.Add(-2 * time.Second), Origin: "client",
	})
	view.Finished = append(view.Finished, fills.Finished{
		ID: "01937d4c-0000-7000-8000-000000000008", RepoID: 3, Name: "acme/muse", Version: commit, StartedAt: view.Now.Add(-time.Hour),
		FinishedAt: view.Now.Add(-time.Hour), Outcome: fills.OutcomeCompleted, Origin: "client", Replica: "quader-packages-1",
	})
	read := func(t *testing.T, n *recordingNames, path string) *httptest.ResponseRecorder {
		t.Helper()
		s := upstreamDownloadSetup(t, sigCaller{name: "admin", caps: authz.RoleCapabilities(authz.RoleAdmin)}, view, func(o *Options) { o.RemoteDownloads.Names = n })
		w := httptest.NewRecorder()
		newValidator(t).Handler(t, s.handler).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	const list = "/api/v1/system/upstream-downloads"
	for name, n := range map[string]*recordingNames{"named": {names: commitNames(commit)}, "the read fails": {err: errors.New("no database")}} {
		t.Run(name, func(t *testing.T) {
			var got gen.UpstreamDownloadList
			if err := json.Unmarshal(read(t, n, list).Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Running) != 3 || len(got.Finished) != 3 {
				t.Fatalf("%d running and %d finished downloads, want 3 and 3", len(got.Running), len(got.Finished))
			}
			check := func(format, version string, refs *[]gen.PackageVersionRef, at *time.Time) {
				t.Helper()
				want := format == "huggingface" && n.err == nil
				if (refs != nil) != want || (at != nil) != want || want && (*refs)[0].Name != "main" || format == "huggingface" && version != commit {
					t.Errorf("a download of %s, version %q: refs %v, date %v, want named %v", format, version, refs, at, want)
				}
			}
			for _, d := range got.Running {
				check(d.Repository.Format, d.Version, d.Refs, d.CommittedAt)
			}
			for _, d := range got.Finished {
				check(d.Repository.Format, d.Version, d.Refs, d.CommittedAt)
			}
			if of := n.asked["huggingface upstream/hub"]; len(of) != 2 || n.calls != 3 {
				t.Errorf("asked %d times, of the model's repository for %v; want once a repository", n.calls, of)
			}
		})
	}
	n := &recordingNames{names: commitNames(commit)}
	if read(t, n, list+"/summary"); n.calls != 0 {
		t.Errorf("the summary read names %d times", n.calls)
	}
}
