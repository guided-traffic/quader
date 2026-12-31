//go:build integration

package virtual

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// shadowRefusal is the body of a 409 shadowing_unconfirmed.
type shadowRefusal struct {
	Code         string   `json:"code"`
	Shadowed     []string `json:"shadowed"`
	Unchecked    []string `json:"unchecked"`
	Late         int      `json:"uncheckedLate"`
	Unsettled    int      `json:"uncheckedUnsettled"`
	Unsaved      int      `json:"uncheckedUnsaved"`
	Confirmation string   `json:"confirmation"`
}

// TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent: a remote member is added beside a local one while its upstream does not
// answer. The change is answered with 409 shadowing_unconfirmed inside the handler's bound, the names without an answer unchecked and
// counted, a package document as late, an index a job reads as unsettled, and the same change with the confirmation is stored (R-REPO-048 "Configuration changes", Q-REPO-45760), also when
// the upstream leaves another of the listed names without an answer by then (Q-REPO-53370).
// Integration tier: one replica of the whole server with a handler's bound of 10 s, two charts and two npm packages of about 200 bytes,
// 10 s. The asking takes half of what the first run of the write left, and the second run and the answer have the other half, 5 s, for what
// takes a tenth of a second on an idle machine. Each format waits twice for its asking, 5 s each, so the two run beside each other. What
// the bound does to each kind of question is the unit test of internal/virtual, what a confirmation covers that of internal/repository,
// that a cut probe counts toward no circuit the engine's (integration area proxy). The last subtests use the replica for
// asksWithStoredSettings, asksForEveryEntryOfABatchAtOnce and asksTheIndexOfTheStoredAddress.
func TestR_REPO_048_AChangeIsAnsweredWhileARemoteMemberIsSilent(t *testing.T) {
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(silent.Close)
	// The npm upstream serves every package but the one it is silent about.
	var unanswered atomic.Value
	unanswered.Store("acme-app")
	npm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path[1:]
		if name == unanswered.Load() {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"` + name + `","dist-tags":{"latest":"2.0.0"},"versions":{"2.0.0":{"name":"` + name + `","version":"2.0.0",` +
			`"dist":{"tarball":"http://` + r.Host + `/` + name + `/-/` + name + `-2.0.0.tgz","shasum":"da39a3ee5e6b4b0d3255bfef95601890afd80709"}}}}`))
	}))
	t.Cleanup(npm.Close)
	st := testenv.NewStack(t, testenv.StackOptions{Name: "virtualsilent", Env: []string{
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_HANDLER_TIMEOUT=10s", "QUADER_SERVER_SHUTDOWN_TIMEOUT=10s", // the first may not exceed the second
	}})
	for format, url := range map[string]string{"helm": silent.URL, "npm": npm.URL} {
		st.Repository(format+"-local", "local", format, `{"local":{"autoClaim":false}}`)
		// The row is stored as written here, without the defaults of a save: no limits would be one fetch at a time, and the silent name
		// would hold back the other one.
		remote, err := json.Marshal(map[string]any{"remote": map[string]any{
			"url": url + "/", "authMode": "none", "connectTimeoutMs": 5000, "readTimeoutMs": 60000, "limits": map[string]int{"maxConcurrentFetches": 8},
		}})
		if err != nil {
			t.Fatal(err)
		}
		st.Repository(format+"-remote", "remote", format, string(remote))
		st.Repository(format+"-all", "virtual", format, "")
	}
	ops := st.User("ops")
	st.Bind("admin", ops)
	token := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	r := st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all"})
	names := []string{"acme-app", "acme-db"}
	for _, n := range names {
		chart := targz(t, map[string]string{n + "/Chart.yaml": "apiVersion: v2\nname: " + n + "\nversion: 1.0.0\n"})
		if a := st.Do(r, http.MethodPut, "/files/"+testenv.DefaultProject+"/helm-local/charts/"+n+"/"+n+"-1.0.0.tgz", token, chart); a.Status != http.StatusCreated {
			t.Fatalf("PUT %s: %d %s", n, a.Status, a.Body)
		}
		if a := st.Do(r, http.MethodPut, "/api/npm/"+testenv.DefaultProject+"/npm-local/"+n, token, npmPublish(t, n), "Content-Type", "application/json"); a.Status != http.StatusCreated && a.Status != http.StatusOK {
			t.Fatalf("npm publish %s: %d %s", n, a.Status, a.Body)
		}
	}

	change := func(t *testing.T, format, query string) testenv.Answer {
		return st.For(t).Do(r, http.MethodPatch, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+format+"-all"+query, token,
			[]byte(`{"virtual":{"members":["`+format+`-local","`+format+`-remote"]}}`), "Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	// refused holds the refusal to late and unsettled names, which are the unchecked ones.
	refused := func(t *testing.T, format string, shadowed, unchecked []string, late, unsettled int) string {
		t.Helper()
		a := change(t, format, "")
		var got shadowRefusal
		if err := json.Unmarshal(a.Body, &got); err != nil {
			t.Fatal(err)
		}
		if a.Status != http.StatusConflict || got.Code != "shadowing_unconfirmed" || !slices.Equal(got.Shadowed, shadowed) ||
			!slices.Equal(got.Unchecked, unchecked) || got.Late != late || got.Unsettled != unsettled {
			t.Fatalf("the change: %d %s, want 409 shadowing_unconfirmed with %v shadowed and %v unchecked, %d late and %d unsettled",
				a.Status, a.Body, shadowed, unchecked, late, unsettled)
		}
		return got.Confirmation
	}
	stored := func(t *testing.T, format, confirmation string) {
		t.Helper()
		if a := change(t, format, "?confirmShadowing="+confirmation); a.Status != http.StatusOK {
			t.Fatalf("the confirmed change: %d %s, want 200", a.Status, a.Body)
		}
		if n := st.For(t).Number(`SELECT count(*) FROM virtual_members m JOIN repositories v ON v.id = m.virtual_id WHERE v.key = $1`, format+"-all"); n != 2 {
			t.Errorf("%d members are stored, want 2", n)
		}
	}
	t.Run("a silent upstream", func(t *testing.T) {
		t.Run("an index without an answer", func(t *testing.T) {
			t.Parallel()
			stored(t, "helm", refused(t, "helm", []string{}, names, 0, len(names)))
		})
		t.Run("another name without an answer when it is confirmed", func(t *testing.T) {
			t.Parallel()
			st := st.For(t)
			confirmation := refused(t, "npm", names[1:], names[:1], 1, 0)
			unanswered.Store(names[1])
			stored(t, "npm", confirmation)
			// The events are of the storing request's own check: acme-app is served now, acme-db unchecked.
			for name, member := range map[string]string{names[0]: "exposure", names[1]: "unchecked"} {
				if n := st.Number(`SELECT count(*) FROM quader.audit_event WHERE action = 'repository.remote_package_shadowed'
					AND repository = $1 AND details->>'package' = $2 AND jsonb_array_length(details->$3) = 1`, testenv.DefaultProject+"/npm-local", name, member); n != 1 {
					t.Errorf("%d events name %s under %s, want 1", n, name, member)
				}
			}
		})
	})
	t.Run("R-REPO-048 a remote member is asked with its stored settings, never with those the same change brings", func(t *testing.T) {
		st := st.For(t)
		asksWithStoredSettings(t, st, r, token)
	})
	t.Run("R-REPO-014 R-REPO-048 a batch is evaluated whole and then asks once for all its entries", func(t *testing.T) {
		st := st.For(t)
		asksForEveryEntryOfABatchAtOnce(t, st, r, token)
	})
	t.Run("R-REPO-048 the names of a remote member are read from the index of the address it has now", func(t *testing.T) {
		st := st.For(t)
		asksTheIndexOfTheStoredAddress(t, st, r, token)
	})
	t.Run("R-REPO-048 a stored index is renewed before a name counts as not served", func(t *testing.T) {
		st := st.For(t)
		renewsTheIndexBeforeNotServed(t, st, r, token)
	})
}

// asksTheIndexOfTheStoredAddress: the remote member's index at its first upstream lists none of the local's two charts, at the second one
// of them (Q-REPO-85600). Once the second address is stored, the change that puts the remote beside the local again lists that chart.
// About a second, two indexes of one chart each.
func asksTheIndexOfTheStoredAddress(t *testing.T, st *testenv.Stack, r *testenv.Replica, token string) {
	const project = "/api/v1/projects/" + testenv.DefaultProject + "/repositories"
	type doc = map[string]any
	upstream := func(chart string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/index.yaml" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte("apiVersion: v1\nentries:\n  " + chart + ":\n  - apiVersion: v2\n    name: " + chart + "\n    version: 9.0.0\n    urls: [" + chart + "-9.0.0.tgz]\n"))
		}))
		t.Cleanup(srv.Close)
		return srv.URL + "/"
	}
	first, second := upstream("elsewhere"), upstream("acme-app")
	st.CreateRepository(r, token, doc{"key": "helm-moved", "class": "remote", "format": "helm", "remote": doc{"url": first}})
	st.CreateRepository(r, token, doc{"key": "helm-beside", "class": "virtual", "format": "helm", "virtual": doc{"members": []string{"helm-local"}}})
	members := func(keys ...string) testenv.Answer {
		return st.Do(r, http.MethodPatch, project+"/helm-beside", token, doc{"virtual": doc{"members": keys}}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	if a := members("helm-local", "helm-moved"); a.Status != http.StatusOK {
		t.Fatalf("the remote beside the local, whose charts its upstream does not list: %d %s", a.Status, a.Body)
	}
	if a := members("helm-local"); a.Status != http.StatusOK {
		t.Fatalf("the local alone: %d %s", a.Status, a.Body)
	}
	st.MoveUpstream(r, token, "helm-moved", second)
	var got shadowRefusal
	if a := members("helm-local", "helm-moved"); a.Status != http.StatusConflict || json.Unmarshal(a.Body, &got) != nil ||
		!slices.Equal(got.Shadowed, []string{"acme-app"}) || len(got.Unchecked) != 0 {
		t.Errorf("the remote beside the local once another address is stored: %d %s, want 409 with acme-app shadowed", a.Status, a.Body)
	}
}

// npmPublish is the body of a publish of version 1.0.0 of the package.
func npmPublish(t *testing.T, name string) []byte {
	t.Helper()
	id := map[string]any{"name": name, "version": "1.0.0"}
	packed, _ := json.Marshal(id) // two strings always encode
	tarball := targz(t, map[string]string{"package/package.json": string(packed)})
	sum := sha512.Sum512(tarball)
	id["dist"] = map[string]string{"integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}
	body, err := json.Marshal(map[string]any{
		"_id": name, "name": name, "dist-tags": map[string]string{"latest": "1.0.0"}, "versions": map[string]any{"1.0.0": id},
		"_attachments": map[string]any{name + "-1.0.0.tgz": map[string]any{
			"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tarball), "length": len(tarball),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}
