//go:build integration

package huggingfaceremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The repositories of the case of a former name beside newEnv's: one whose rule blocks the former name, one whose rule blocks the current
// name, one that delivers the former name alone.
const (
	rFormerBlocked  = "hf-former-blocked"
	rCurrentBlocked = "hf-current-blocked"
	rFormerAllowed  = "hf-former-allowed"
)

// unfollowed is a client that follows no redirect: what it reads is Quader's own answer.
var unfollowed = &http.Client{
	Transport: testenv.Client.Transport, Timeout: 30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// first is the first answer to a request for a path below the repository URL, as the administrator: its status, its headers and the
// Location it names.
func (e *tenv) first(r *testenv.Replica, method, repo, p string) (status int, h http.Header, location string) {
	e.t.Helper()
	req, err := http.NewRequestWithContext(e.t.Context(), method, e.st.Origin(r.Addr("default"))+base(repo)+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Authorization", "Bearer "+e.admin)
	res, err := unfollowed.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode, res.Header, res.Header.Get("Location")
}

// documents lists the metadata documents a repository stores whose path holds part, in the order of the paths.
func (e *tenv) documents(repo, part string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(c.path, ' ' ORDER BY c.path), '') FROM remote_cache_entries c JOIN repositories r ON r.id = c.repo_id
		JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2 AND c.path LIKE '%' || $3 || '%'`, project, repo, part)
}

// expire ends the metadata period of every document a repository stores.
func (e *tenv) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries c SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
		FROM repositories r WHERE r.id = c.repo_id AND r.key = $1 AND c.kind <> 'artifact'`, repo)
}

// TestR_HF_002_AFormerNameIsAnsweredWithTheCurrentOne reads a dataset and a model by names the stub's Hub moved: every answer is a 307 of
// the same route under the current name at the repository's own address, the query kept; the remote stores the name and nothing else under
// the former one, the second request asks the upstream nothing, and a client that follows gets the file, which is the current name's; a
// block of the former name refuses without naming the current one, a block of the current name and a remote that delivers the former name
// alone refuse the followed request; a model moved while its documents are stored redirects once the period ends (R-HF-002, R-REPO-029); a file
// the upstream serves by a former name without a redirect, as the Hub does for a model's name of one segment, redirects as well.
// Integration, shard c; about 1.5 s with its installation, documents of a few hundred bytes and one file of 777.
func TestR_HF_002_AFormerNameIsAnsweredWithTheCurrentOne(t *testing.T) {
	e := newEnv(t, nil)
	e.repo(rFormerBlocked, nil)
	e.st.DeliveryRule(rFormerBlocked, testenv.Rule{Kind: "package", Name: hfstub.MovedDataset, Effect: "block"})
	e.repo(rCurrentBlocked, nil)
	e.st.DeliveryRule(rCurrentBlocked, testenv.Rule{Kind: "package", Name: hfstub.DatasetTickets, Effect: "block"})
	e.repo(rFormerAllowed, map[string]any{"delivery": testenv.OnlyAllowed()})
	e.st.DeliveryRule(rFormerAllowed, testenv.Rule{Kind: "package", Name: hfstub.MovedDataset, Effect: "allow"})
	r := e.start()
	former := "api/" + hfstub.MovedDataset

	t.Run("a former name redirects and is stored as a name only", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		e.stub.Reset()
		status, h, loc := e.first(r, http.MethodGet, repo, former+"/revision/main")
		if status != http.StatusTemporaryRedirect || loc != base(repo)+dsAPI("/revision/main") || h.Get("Cache-Control") != "no-store" {
			t.Fatalf("the info by the former name: %d %q %v", status, loc, h)
		}
		asked := e.stub.Counts().Total()
		for method, p := range map[string]string{http.MethodGet: former + "/tree/main?recursive=true&expand=false", http.MethodHead: hfstub.MovedDataset + "/resolve/main/README.md"} {
			want := base(repo) + strings.Replace(p, "tickets-legacy", ticketsID, 1)
			if status, _, loc := e.first(r, method, repo, p); status != http.StatusTemporaryRedirect || loc != want {
				t.Errorf("%s %s: %d %q, want 307 to %s", method, p, status, loc, want)
			}
		}
		if n := e.stub.Counts().Total(); n != asked {
			t.Errorf("the further requests by the former name asked the upstream %d times", n-asked)
		}
		if got := e.documents(repo, "tickets-legacy"); got != "names/datasets/tickets-legacy" {
			t.Errorf("stored under the former name: %q, want the name alone", got)
		}
		c := e.commit(hfstub.DatasetTickets, hfstub.DefaultBranch)
		if a := e.get(r, repo, hfstub.MovedDataset+"/resolve/main/"+hfstub.TicketsTest); a.Status != http.StatusOK || !bytes.Equal(a.Body, file(c, hfstub.TicketsTest).Body) {
			t.Errorf("the file by the former name, redirect followed: %d, %d bytes", a.Status, len(a.Body))
		}
		if got, want := e.packagesOf(repo), hfstub.DatasetTickets+"@"+c.SHA; got != want {
			t.Errorf("packages %q, want %q", got, want)
		}
	})

	t.Run("a file the upstream serves by a model's former name is not stored under it", func(t *testing.T) {
		e := e.at(t)
		repo, c := e.fresh(), e.commit(hfstub.ModelTiny, hfstub.DefaultBranch)
		for _, p := range []string{"/resolve/" + c.SHA + "/config.json", "/resolve/main/config.json"} {
			if status, _, loc := e.first(r, http.MethodGet, repo, hfstub.MovedModel+p); status != http.StatusTemporaryRedirect || loc != base(repo)+hfstub.ModelTiny+p {
				t.Errorf("%s by the former name: %d %q", p, status, loc)
			}
		}
		if got := e.documents(repo, hfstub.MovedModel); got != "names/models/"+hfstub.MovedModel {
			t.Errorf("stored under the former name: %q, want the name alone", got)
		}
	})

	t.Run("a rule is decided on the name each request carries", func(t *testing.T) {
		e := e.at(t)
		e.stub.Reset()
		if status, h, loc := e.first(r, http.MethodGet, rFormerBlocked, former); status/100 != 4 || loc != "" || strings.Contains(h.Get("X-Error-Message"), ticketsID) {
			t.Errorf("the blocked former name: %d %q %v", status, loc, h)
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("the refused request asked the upstream %d times", n)
		}
		for _, repo := range []string{rCurrentBlocked, rFormerAllowed} {
			if status, _, loc := e.first(r, http.MethodGet, repo, former); status != http.StatusTemporaryRedirect || loc != base(repo)+dsAPI("") {
				t.Errorf("%s: the former name: %d %q", repo, status, loc)
			}
			if a := e.get(r, repo, former); a.Status/100 != 4 {
				t.Errorf("%s: the followed request: %d %s, want the rule's refusal", repo, a.Status, a.Body)
			}
		}
	})

	t.Run("R-REPO-029 a name moved while its documents are stored redirects after the period", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		info, refs := "api/models/"+hfstub.ModelPaged, "api/models/"+hfstub.ModelPaged+"/refs"
		read := func(when string, want int) {
			t.Helper()
			for _, p := range []string{refs, info} {
				status, _, loc := e.first(r, http.MethodGet, repo, p)
				if status != want || want == http.StatusTemporaryRedirect && loc != base(repo)+strings.Replace(p, hfstub.ModelPaged, "t/paged-new", 1) {
					t.Errorf("%s: %s: %d %q, want %d", when, p, status, loc, want)
				}
			}
		}
		read("before the move", http.StatusOK)
		e.stub.SetMode(hfstub.Mode{Moved: map[string]string{hfstub.ModelPaged: "t/paged-new"}})
		read("within the period", http.StatusOK)
		e.expire(repo)
		read("after the period", http.StatusTemporaryRedirect)
	})
}
