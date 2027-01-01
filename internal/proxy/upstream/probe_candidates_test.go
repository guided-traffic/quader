package upstream

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_024_TheProbeAsksAFormatsCandidatesInOrder: a format whose upstream has no one place for the probe names several, which the
// test asks in order (formats/alpine.md Q-APK-108080). A 404, a 410 and a refusal go on to the next; the first other answer is the
// probe's, a 5xx too, and the format's own stage reads what was asked and hands the form a list. Where none answers the first answer is
// the test's, with its exchange, and the format's hint reads it. A format that names none keeps its probe path. Milliseconds, bytes.
func TestR_REPO_024_TheProbeAsksAFormatsCandidatesInOrder(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, file, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		switch {
		case strings.HasPrefix(file, "gone"):
			http.Error(w, file, http.StatusGone)
		case strings.HasPrefix(file, "closed"):
			http.Error(w, file, http.StatusForbidden)
		case strings.HasPrefix(file, "later"):
			w.Header().Set("Retry-After", "1")
			http.Error(w, file, http.StatusForbidden)
		case strings.HasPrefix(file, "broken"):
			http.Error(w, file, http.StatusBadGateway)
		case strings.HasPrefix(file, "there"):
			_, _ = w.Write([]byte(file))
		default:
			http.Error(w, file, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	var paths []string
	var ran *catalog.ProbeRun
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}, entries: []catalog.Entry{{
		Facts: catalog.Facts{
			ID: "treefmt", Classes: []catalog.Class{catalog.Remote}, Layout: "treefmt", ProtocolBasePath: "/api/treefmt/{project}/{key}/",
			PatternSubject: catalog.SubjectPath, ProbePath: "there-by-default",
		},
		ProbePaths: func(string, json.RawMessage) []string { return paths },
		Hint: func(a catalog.ProbeAnswer) (catalog.ProbeHint, bool) {
			return catalog.ProbeHint{Code: "treefmt_missing", Message: a.Address + " said " + strings.TrimSpace(string(a.Body))}, a.Status == http.StatusNotFound
		},
		Stages: []string{"tree"}, Stage: func(_ context.Context, _ string, r catalog.ProbeRun) catalog.ProbeVerdict {
			ran = &r
			return catalog.ProbeVerdict{Offer: &catalog.ProbeOffer{Setting: "/treefmt/list", Values: []string{"a", "b"}}}
		},
	}}})
	for i, c := range []struct {
		name   string
		paths  []string
		asked  int
		stage  string // the stage that fails, "" for none
		reason string
	}{
		{"the first answers", []string{"there", "never"}, 1, "", ""},
		{"after a missing, a gone and a refused one", []string{"a", "gone", "closed", "there", "never"}, 4, "", ""},
		{"a server error is an answer", []string{"a", "broken", "there"}, 2, StageHTTP, ReasonUpstreamServerError},
		{"a refusal that ends by itself is an answer", []string{"later", "there"}, 1, "credential", ReasonLoginRequired},
		{"none answers", []string{"first", "closed", "last"}, 3, StageFormat, "treefmt_missing"},
		{"no candidate", nil, 1, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			paths, ran = c.paths, nil
			r := repo(int64(600+i), "tree"+string(rune('a'+i)), 1)
			r.Format = "treefmt"
			url := srv.URL + "/" + string(rune('a'+i)) + "/"
			res := f.clients.TestSaved(t.Context(), r, settings(url, repository.AuthNone), "", &recorded{})
			if c.stage != "" {
				st := wantFailure(t, res, c.stage, c.reason)
				if want := url + c.paths[0]; c.stage == StageFormat && (!strings.Contains(st.Detail, want+" said first") || st.Exchange == nil || st.Exchange.URL != want) {
					t.Errorf("the failed stage says %q with %+v, want the first answer, of %s", st.Detail, st.Exchange, want)
				}
			} else {
				wantPassed(t, res)
			}
			var requests []string
			for _, s := range res.Stages {
				for _, x := range s.Facts {
					if s.Name == StageHTTP && x.Name == "request" {
						requests = append(requests, strings.TrimPrefix(x.Value, "GET "+url))
					}
				}
			}
			want := c.paths[:min(c.asked, len(c.paths))]
			if c.paths == nil {
				want = []string{"there-by-default"}
			}
			if !slices.Equal(requests, want) {
				t.Errorf("the test asked for %q, want %q", requests, want)
			}
			if c.stage != "" {
				return
			}
			var tried []string
			for _, x := range ran.Tried {
				if x.Refused != (x.Path == "closed") || x.Status == 0 {
					t.Errorf("the stage reads %+v", x)
				}
				tried = append(tried, x.Path)
			}
			if c.paths == nil {
				want = nil
			}
			if !slices.Equal(tried, want) || ran.Upstream != url {
				t.Errorf("the stage reads %q of %s, want %q of %s", tried, ran.Upstream, want, url)
			}
			last := res.Stages[len(res.Stages)-1]
			if last.Offer == nil || last.Offer.Setting != "/treefmt/list" || !slices.Equal(last.Offer.Values, []string{"a", "b"}) || last.State != outbound.StagePassed {
				t.Errorf("the format's stage: %+v, want it passed with the list offered", last)
			}
		})
	}
}

// TestR_REPO_024_EachRequestOfATestHasItsOwnTime: a stage that asks several files gives each the time one request has, so an upstream that
// answers slowly and works passes, in the stage HTTP and in the format's own. An upstream that stops answering fails its stage after the
// time of one request. Two seconds of waiting, bytes.
func TestR_REPO_024_EachRequestOfATestHasItsOwnTime(t *testing.T) {
	const each, answers = 600 * time.Millisecond, 200 * time.Millisecond
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wait := answers
		if strings.HasSuffix(r.URL.Path, "/silent") {
			wait = time.Minute
		}
		select {
		case <-time.After(wait):
		case <-r.Context().Done():
		}
		if !strings.HasSuffix(r.URL.Path, "/there") {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	var paths []string
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}, entries: []catalog.Entry{{
		Facts: catalog.Facts{
			ID: "slowfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "slowfmt", ProtocolBasePath: "/api/slowfmt/{project}/{key}/",
			PatternSubject: catalog.SubjectPath,
		},
		ProbePaths: func(string, json.RawMessage) []string { return paths },
		Stages:     []string{"tree"}, Stage: func(ctx context.Context, _ string, r catalog.ProbeRun) catalog.ProbeVerdict {
			for range 4 {
				if _, err := r.Fetch(ctx, "there", nil); err != nil {
					return catalog.ProbeVerdict{Err: err}
				}
			}
			return catalog.ProbeVerdict{}
		},
	}}})
	run := func(id int64, asked ...string) outbound.TestResult {
		paths = asked
		r := repo(id, "slow", 1)
		r.Format = "slowfmt"
		s := settings(srv.URL+"/", repository.AuthNone)
		s.ConnectTimeoutMs, s.ReadTimeoutMs = int(each.Milliseconds()), -int(probeSlack.Milliseconds()) // the slack taken off again
		return f.clients.TestSaved(t.Context(), r, s, "", &recorded{})
	}
	wantPassed(t, run(650, "a", "b", "c", "there"))
	start := time.Now()
	st := wantFailure(t, run(651, "silent", "there"), StageHTTP, outbound.ReasonTimeout)
	if took := time.Since(start); st.Detail != "no answer within "+each.String() || took > 2*each {
		t.Errorf("a silent upstream: %q after %s, want it failed after %s", st.Detail, took, each)
	}
}
