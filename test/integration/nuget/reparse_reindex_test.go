//go:build integration

package nuget

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_NUGET_025_AReindexServesWhatTheStoredPackageSays (Q-NUGET-182): the row of a stored package is changed under it, as a reader
// with a fault would have written it (another description, the ID in lower case, the search document of other words), and carries a
// deprecation the .nuspec does not hold. The registration is read once, so its rendition is cached under the old revision. A reindex
// requested on the api role and run on a worker reads the package again: the registration, the flat container's version list and the
// search answer what the package says, the deprecation stays, the package's revision rose, and the job records one package read and
// one row rewritten. One stack, one package of about a kilobyte.
func TestR_NUGET_025_AReindexServesWhatTheStoredPackageSays(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Reparse", version: "1.0.0", description: "Original words", deps: true}))
	e.st.Exec(`UPDATE nuget_version
		SET metadata = jsonb_set(metadata, '{description}', '"Garbled"') || '{"deprecation":{"reasons":["Legacy"]}}',
		    declared_id = 'acme.reparse', search_doc = to_tsvector('simple', 'garbled')
		WHERE lower_id = 'acme.reparse'`)
	const registration = "/api/nuget/it/nuget-local/v3/registration-semver2/acme.reparse/index.json"
	if b := string(e.st.Do(a, "GET", registration, e.tokReader, nil).Body); !strings.Contains(b, `"description":"Garbled"`) {
		t.Fatalf("the changed row is not what the registration serves before the reindex: %s", b)
	}
	rev := e.rev("nuget-local", "acme.reparse")

	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	const reindex = "/api/v1/projects/it/repositories/nuget-local/reindex"
	if got := newestReindex(t, e, api, e.tokKeeper); got.Job != nil {
		t.Fatalf("a repository never reindexed answers the job %+v, want null", got.Job)
	}
	if ans := e.st.Do(api, "POST", reindex, e.tokAdmin, nil); ans.Status != 202 {
		t.Fatalf("reindex: %d %s", ans.Status, ans.Body)
	}
	// The keeper, who may manage the repository but read no job another person started, sees the administrator's reindex waiting,
	// without who started it (Q-NUGET-183); a reader may not ask.
	if got := newestReindex(t, e, api, e.tokKeeper); got.Job == nil || got.Job.Kind != "nuget-reindex" || got.Job.State != "queued" || got.Job.TriggeredBy != nil {
		t.Errorf("the keeper reads the waiting reindex as %+v, want the queued nuget-reindex without triggeredBy", got.Job)
	}
	if got := newestReindex(t, e, api, e.tokAdmin); got.Job == nil || got.Job.TriggeredBy == nil {
		t.Errorf("the administrator who started it reads %+v, want triggeredBy", got.Job)
	}
	if ans := e.st.Do(api, "GET", reindex, e.tokReader, nil); ans.Status != 403 {
		t.Errorf("a reader reads the reindex with %d, want 403", ans.Status)
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-a", Role: "worker"})
	testenv.WaitFor(t, "the reindex", 60*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'nuget-reindex' AND state = 'succeeded'`) == 1
	})
	if got := newestReindex(t, e, api, e.tokKeeper); got.Job == nil || got.Job.State != "succeeded" || got.Job.Result["rewritten"] != float64(1) {
		t.Errorf("the keeper reads the ended reindex as %+v, want succeeded with rewritten 1", got.Job)
	}
	if got := e.st.Text(`SELECT concat_ws('|', result->>'read', result->>'rewritten', result->>'refused') FROM job WHERE kind = 'nuget-reindex'`); got != "1|1|0" {
		t.Errorf("the reindex recorded read|rewritten|refused %s, want 1|1|0", got)
	}
	if got := e.rev("nuget-local", "acme.reparse"); got <= rev {
		t.Errorf("the revision is %d, was %d: a rendition cached under it would be served again", got, rev)
	}

	b := string(e.st.Do(a, "GET", registration, e.tokReader, nil).Body)
	for _, want := range []string{`"description":"Original words"`, `"id":"Acme.Reparse"`, `"reasons":["Legacy"]`, `"id":"Contoso.Util"`} {
		if !strings.Contains(b, want) {
			t.Errorf("the registration after the reindex lacks %s: %s", want, b)
		}
	}
	var found struct {
		TotalHits int `json:"totalHits"`
		Data      []struct {
			ID          string `json:"id"`
			Description string `json:"description"`
		} `json:"data"`
	}
	s := e.st.Do(a, "GET", "/api/nuget/it/nuget-local/v3/search?q=original", e.tokReader, nil)
	if err := json.Unmarshal(s.Body, &found); err != nil || found.TotalHits != 1 || found.Data[0].ID != "Acme.Reparse" || found.Data[0].Description != "Original words" {
		t.Errorf("search for a word of the package: %d %s", s.Status, s.Body)
	}
	if v := e.st.Do(a, "GET", "/api/nuget/it/nuget-local/v3/flatcontainer/acme.reparse/index.json", e.tokReader, nil); v.Status != 200 ||
		!strings.Contains(string(v.Body), `"1.0.0"`) {
		t.Errorf("the version list: %d %s", v.Status, v.Body)
	}
}

// reindexAnswer is what GET .../reindex answers.
type reindexAnswer struct {
	Job *struct {
		Kind        string         `json:"kind"`
		State       string         `json:"state"`
		TriggeredBy *string        `json:"triggeredBy"`
		Result      map[string]any `json:"result"`
	} `json:"job"`
}

// newestReindex reads GET .../reindex of nuget-local as the token's holder.
func newestReindex(t *testing.T, e *wenv, r *testenv.Replica, token string) reindexAnswer {
	t.Helper()
	ans := e.st.Do(r, "GET", "/api/v1/projects/it/repositories/nuget-local/reindex", token, nil)
	if ans.Status != 200 {
		t.Fatalf("GET reindex: %d %s", ans.Status, ans.Body)
	}
	var out reindexAnswer
	if err := json.Unmarshal(ans.Body, &out); err != nil {
		t.Fatalf("GET reindex: %v: %s", err, ans.Body)
	}
	return out
}
