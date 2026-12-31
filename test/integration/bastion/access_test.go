//go:build integration

package bastion

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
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

// TestR_BAS_019_PasswordsSwitchedOffAtTheMainInstallationAreRefusedAtTheBastion: the main installation is restarted with
// auth.clients.basic.enabled off. From the replica's next handshake on, a token presented as a password is refused there without a
// request, for a file the Bastion holds and at the registry's sign-in; the same token as Bearer is served. About 6 s, one tarball and one document of bytes.
func TestR_BAS_019_PasswordsSwitchedOffAtTheMainInstallationAreRefusedAtTheBastion(t *testing.T) {
	w := newWorld(t, worldOptions{})
	w.content()
	b := w.newBastion(t, bastionOptions{}).wait()
	r := b.reps[0]
	tgz := tarballPath(npmAll, "plain-lib", "1.0.0")
	bearer := callOpts{token: w.full.token, addr: "198.51.100.176"}
	password := callOpts{addr: "198.51.100.177", header: []string{
		"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte("acme-full:"+w.full.token)),
	}}
	warm(t, b, bearer, tgz)
	warm(t, b, password, tgz)
	off := w.st.Start(t, testenv.ReplicaOptions{Name: "web-nobasic", Env: []string{"QUADER_AUTH_CLIENTS_BASIC_ENABLED=false"}})
	w.front.SetTarget(off.Addr("default"))
	// Until the handshake the main installation refuses the password itself; from then on the Bastion does, which costs no request. Each
	// question comes from an address of its own, so no timeout answers one.
	asked := 0
	testenv.WaitFor(t, "the Bastion to refuse a password it has no answer for without a request", 15*time.Second, func() bool {
		unseen, err := token.Generate(token.TypeSAT)
		if err != nil {
			t.Fatal(err)
		}
		asked++
		m := w.front.Mark()
		got := r.do(t, "GET", tgz, callOpts{addr: fmt.Sprintf("203.0.113.%d", asked%250+1), header: []string{
			"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte("x:"+unseen)),
		}})
		if got.Status != http.StatusUnauthorized {
			t.Fatalf("a password: %d %s", got.Status, got.Body)
		}
		return w.front.Cost(m) == 0
	})
	mark := w.front.Mark()
	for _, p := range []string{tgz, "/v2/_token"} {
		if got := r.do(t, "GET", p, password); got.Status != http.StatusUnauthorized || got.Header.Get("Www-Authenticate") != `Basic realm="quader"` {
			t.Errorf("the password on %s: %d %v", p, got.Status, got.Header)
		}
	}
	if n := w.front.Cost(mark); n != 0 {
		t.Errorf("the refused passwords cost %d requests", n)
	}
	if got := r.do(t, "GET", tgz, bearer); got.Status != http.StatusOK {
		t.Errorf("the same token as Bearer: %d %s", got.Status, got.Body)
	}
}
