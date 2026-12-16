//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
)

// goneOf is what the packages API says of a version's upstream: the version list's entry, the version's detail and the remote's
// entry in its repositories, each the time of upstreamGone or "" without one.
type goneOf struct{ list, detail, entry string }

func (r *renv) upstreamGone(rep *testenv.Replica, id, version string) goneOf {
	r.t.Helper()
	type gone struct {
		At string `json:"at"`
	}
	at := func(g *gone) string {
		if g == nil {
			return ""
		}
		return g.At
	}
	var out goneOf
	a := r.st.Do(rep, http.MethodGet, "/api/v1/packages/"+id+"/versions", r.tokA, nil)
	var l struct {
		Items []struct {
			Version      string `json:"version"`
			UpstreamGone *gone  `json:"upstreamGone"`
		} `json:"items"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &l) != nil {
		r.t.Fatalf("the version list: %d %.300s", a.Status, a.Body)
	}
	for _, v := range l.Items {
		if v.Version == version {
			out.list = at(v.UpstreamGone)
		}
	}
	a = r.st.Do(rep, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+version, r.tokA, nil)
	var d struct {
		UpstreamGone *gone `json:"upstreamGone"`
		Repositories []struct {
			Key          string `json:"key"`
			UpstreamGone *gone  `json:"upstreamGone"`
		} `json:"repositories"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &d) != nil {
		r.t.Fatalf("the version: %d %.300s", a.Status, a.Body)
	}
	out.detail = at(d.UpstreamGone)
	for _, e := range d.Repositories {
		if strings.HasSuffix(e.Key, rRemote) {
			out.entry = at(e.UpstreamGone)
		}
	}
	return out
}

// TestR_REPO_079_AVersionTheUpstreamDroppedCarriesTheFactUntilItIsListedAgain: the remote learns from the document it revalidates anyway
// that the upstream no longer lists a version it holds, and from the upstream's 404 for the package's document that every version is
// gone; the packages API says so on the version list, the version and the remote's entry, on a replica of the role api, and the fact
// is gone again once the upstream lists the version again. Quader sends no request of its own for it.
func TestR_REPO_079_AVersionTheUpstreamDroppedCarriesTheFactUntilItIsListedAgain(t *testing.T) {
	// No period and no negative entry: every request asks the upstream for the document, the answer after a 404 too.
	r := newRemoteEnv(t, remoteOptions{MetadataTTL: everyRequest, Valkey: true, SignIn: true, Remote: map[string]any{"cache": map[string]any{
		"storeArtifacts": true, "metadataTtlSeconds": everyRequest, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 0,
		"maxStaleSeconds": 0, "unusedRetentionHours": 0,
	}}})
	rep := r.start(1)[0]
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	api := r.st.Start(t, testenv.ReplicaOptions{Name: "api-gone", Role: "api"})
	p := upstreamPackage(t, 3)
	held := p.Versions[1].Version
	if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
		t.Fatal(a.Status)
	}
	if a := r.tarball(rep, rRemote, p.Name, held, r.tokA); a.Status != 200 {
		t.Fatalf("the tarball is not cached: %d", a.Status)
	}
	testenv.WaitFor(t, "the row of the cached version", 30*time.Second, func() bool { return r.heldRow(rRemote, p.Name, held) })
	var id string
	testenv.WaitFor(t, "the package in the packages API", 10*time.Second, func() bool {
		a := r.st.Do(api, http.MethodGet, "/api/v1/packages/lookup?format=npm&name="+p.Name, r.tokA, nil)
		id, _ = a.JSON(t)["id"].(string)
		return a.Status == http.StatusOK && id != ""
	})
	if g := r.upstreamGone(api, id, held); g != (goneOf{}) {
		t.Fatalf("a version the upstream lists carries upstreamGone: %+v", g)
	}
	// The version's read renewed the stored document in the background (Q-REPO-625): it ends before the upstream's requests are counted.
	testenv.WaitFor(t, "the end of the renewal the version's read started", 10*time.Second, func() bool {
		return !r.renewing(api, id, held, r.tokA).refreshing
	})

	t.Run("the revalidated document that leaves the version out marks it", func(t *testing.T) {
		r := r.at(t)
		if err := r.stub.Drop(p.Name, held); err != nil {
			t.Fatal(err)
		}
		before := time.Now().Add(-time.Second)
		r.stub.Reset()
		if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
			t.Fatal(a.Status)
		}
		if got := r.stub.Counts().Total(); got != 1 {
			t.Errorf("the upstream saw %d requests, want the client's one document: no request of Quader's own", got)
		}
		g := r.upstreamGone(api, id, held)
		at, err := time.Parse(time.RFC3339Nano, g.detail)
		if err != nil || at.Before(before) || g.list != g.detail || g.entry != g.detail {
			t.Fatalf("upstreamGone %+v, want one time since the document was read", g)
		}
	})

	t.Run("the document that lists it again clears it", func(t *testing.T) {
		r := r.at(t)
		if err := r.stub.Restore(p.Name, held); err != nil {
			t.Fatal(err)
		}
		if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
			t.Fatal(a.Status)
		}
		if g := r.upstreamGone(api, id, held); g != (goneOf{}) {
			t.Fatalf("upstreamGone after the upstream listed the version again: %+v", g)
		}
	})

	t.Run("the upstream's 404 for the package's document marks every held version, and its return clears them", func(t *testing.T) {
		r := r.at(t)
		if err := r.stub.SetMode(npmstub.Mode{NotFound: []string{p.Name}}); err != nil {
			t.Fatal(err)
		}
		if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
			t.Fatalf("the stored document of a package the upstream deleted: %d", a.Status)
		}
		if g := r.upstreamGone(api, id, held); g.detail == "" || g.list == "" || g.entry == "" {
			t.Fatalf("upstreamGone after the upstream's 404: %+v", g)
		}
		if err := r.stub.SetMode(npmstub.Mode{}); err != nil {
			t.Fatal(err)
		}
		if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
			t.Fatal(a.Status)
		}
		if g := r.upstreamGone(api, id, held); g != (goneOf{}) {
			t.Fatalf("upstreamGone after the package came back: %+v", g)
		}
	})

	// R-REPO-027, Q-REPO-625, Q-REPO-626: a person's screen, which reads with the session cookie, renews the stored document that is past
	// its period in the background on a replica of the role api: the answer says refreshing, the upstream gets one request, and a later
	// read shows the version's new state. A document the remote does not store is renewed by no screen. A replica of its own, so that no
	// renewal of the reads above holds the document in its pause.
	t.Run("a screen's read renews the stored document past its period in the background, and a document not stored never", func(t *testing.T) {
		r := r.at(t)
		renew := r.st.Start(t, testenv.ReplicaOptions{Name: "api-renew", Role: "api"})
		browser := r.st.BrowserSession(testenv.Person{ID: r.alice.ID}).Headers()
		r.st.Exec(`DELETE FROM remote_cache_entries c USING repositories r WHERE r.id = c.repo_id AND r.key = $1 AND c.path = $2`, rRemote, p.Name)
		r.stub.Reset()
		if s := r.renewing(renew, id, held, "", browser...); s.refreshing {
			t.Fatalf("a read of a version whose document the remote does not store started a renewal: %+v", s)
		}
		if got := r.stub.Counts().Total(); got != 0 {
			t.Fatalf("the upstream saw %d requests for a document the remote does not store, want none", got)
		}

		if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 { // a client stores it again
			t.Fatal(a.Status)
		}
		if err := r.stub.Drop(p.Name, held); err != nil {
			t.Fatal(err)
		}
		r.stub.Reset()
		if s := r.renewing(renew, id, held, "", browser...); !s.refreshing || s.gone {
			t.Fatalf("the first read of a version whose document is past its period: %+v, want refreshing and the state stored", s)
		}
		testenv.WaitFor(t, "the mark the renewal brought, read in place", 10*time.Second, func() bool {
			return r.renewing(renew, id, held, "", browser...).gone
		})
		if got, docs := r.stub.Counts().Total(), r.stub.Counts().Documents(p.Name); got != 1 || docs != 1 {
			t.Errorf("the upstream saw %d requests (%d of the document), want the renewal's one: %s", got, docs, r.stub.Counts().Summary())
		}
	})
}

// renewal is what a version's read says of a remote's renewal (Q-REPO-625): whether one runs, and whether the version carries the mark of
// R-REPO-079.
type renewal struct{ refreshing, gone bool }

// renewing reads a version through the packages API with a token or a browser's headers.
func (r *renv) renewing(rep *testenv.Replica, id, version, token string, hdr ...string) renewal {
	r.t.Helper()
	a := r.st.Do(rep, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+version, token, nil, hdr...)
	var d struct {
		Refreshing   bool            `json:"refreshing"`
		UpstreamGone json.RawMessage `json:"upstreamGone"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &d) != nil {
		r.t.Fatalf("the version: %d %.300s", a.Status, a.Body)
	}
	return renewal{refreshing: d.Refreshing, gone: len(d.UpstreamGone) > 0 && string(d.UpstreamGone) != "null"}
}
