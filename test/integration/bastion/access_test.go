//go:build integration

package bastion

import (
	"encoding/base64"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_012_ANarrowedDefaultEndpointReachesABastion: a rollout narrows the default endpoint of the main installation, from everything
// the grants give to its exposure rules (none exist), and takes off the type of a person's token and the token as a password. Every caller's permission answer is kept
// at the Bastion before. The first replica of the new configuration ends them when it starts, and the last one of the old configuration
// ends those it gave meanwhile when it stops: within the bound the Bastion answers what the main installation answers.
func TestR_BAS_012_ANarrowedDefaultEndpointReachesABastion(t *testing.T) {
	var person string
	w := newWorld(t, worldOptions{
		Endpoints: `{"default":{"auth":{"token_types":["pat","sat"]}}}`,
		Seed: func(w *world) {
			p := w.st.User("acme-person")
			w.st.Policy("person-read", []string{"read"}, []string{npmAll, npmLocal, npmRemote}, p)
			person = w.st.Token(p, scope.Default())
		},
	})
	w.content()
	doc, tgz := "/api/npm/"+npmAll+"/plain-lib", tarballPath(npmAll, "plain-lib", "1.0.0")
	account, user := callOpts{token: w.full.token, addr: "198.51.100.173"}, callOpts{token: person, addr: "198.51.100.174"}
	password := callOpts{addr: "198.51.100.175", header: []string{
		"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte("acme-full:"+w.full.token)),
	}}
	// keeps starts a Bastion whose history begins now and lets it keep the answers of every caller for the whole repository.
	keeps := func(t *testing.T) *bastion {
		w.st.Exec(`DELETE FROM audit_event`)
		b := w.newBastion(t, bastionOptions{}).wait()
		for _, c := range []callOpts{account, user, password} {
			warm(t, b, c, doc, tgz)
			mark := w.front.Mark()
			warm(t, b, c, doc, tgz)
			if n := w.front.Cost(mark); n != 0 {
				t.Fatalf("the permission answer is not kept: %d questions", n)
			}
		}
		return b
	}
	ended := func(t *testing.T, since time.Time, b *bastion) {
		t.Helper()
		for _, p := range []string{doc, tgz} {
			t.Logf("not found after %v", refusedSince(t, since, b, p, account, http.StatusNotFound))
			t.Logf("refused after %v", refusedSince(t, since, b, p, user, http.StatusUnauthorized))
			t.Logf("refused after %v", refusedSince(t, since, b, p, password, http.StatusUnauthorized))
		}
	}

	wide := w.main
	b := keeps(t)
	narrow := w.st.Start(t, testenv.ReplicaOptions{Name: "web-narrow", Env: []string{"QUADER_AUTH_CLIENTS_BASIC_ENABLED=false"}, Endpoints: `{"default":{"exposure":"rules","auth":{"token_types":["sat","cit"]}}}`})
	w.front.SetTarget(narrow.Addr("default"))
	ended(t, time.Now(), b)

	// The front still reaches the old replica, which gives its answers anew until it stops.
	w.front.SetTarget(wide.Addr("default"))
	b = keeps(t)
	stopped := time.Now()
	if err := wide.Stop(); err != nil {
		t.Fatal(err)
	}
	w.front.SetTarget(narrow.Addr("default"))
	ended(t, stopped, b)
}
