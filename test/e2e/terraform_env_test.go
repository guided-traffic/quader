//go:build e2e

package e2e

// The harness of the Terraform acceptance tests (formats/terraform.md R-TF-014): the repository the dev values bind to a host, a publisher
// with a token, the setup snippets the API renders for it, and the three clients of terraform_clients_test.go. The scenarios are in
// terraform_modules_test.go; docs/developer/e2e.md#the-terraform-tests describes the whole.
//
// The set stays in the default profile: what scatter shows (a write in force on every replica) is the same for every format and is tested
// without a format's client (CLAUDE.md, "Tests stay runnable"). A new repository is waited for on every packages replica there is.

import (
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"
)

const (
	tfPublisher = "e2e-terraform" // the publisher: read, deploy and delete on the set's repository
	// tfRepo is the key of the set's repository in e2eProject; deploy/dev/values-dev.yaml binds tfBoundHost to e2e/terraform
	// (endpoints.default.hostRoots, R-EP-002), so the key is fixed and the repository is made again by every run.
	tfRepo = "terraform"
)

// tfFixture is the installation the Terraform tests share: created once per run.
type tfFixture struct {
	adm   *api
	token string // the publisher's token
}

var (
	tfFxOnce sync.Once
	tfFxVal  *tfFixture
)

// tfFx creates the publisher, its token and the set's repository; the repository goes with the test that made the fixture.
func tfFx(t *testing.T) *tfFixture {
	t.Helper()
	tfFxOnce.Do(func() {
		adm := adminAPI(t)
		fx := &tfFixture{adm: adm}
		ensureSA(t, adm, tfPublisher)
		fx.createRepo(t)
		// a policy names repositories that exist (unknown_repository otherwise), so it follows the repository
		ensurePolicy(t, adm, tfPublisher, []string{tfRepo}, [2]any{"sa:" + tfPublisher, []string{"read", "deploy", "delete"}})
		fx.token = freshSAToken(t, adm, tfPublisher, 3600, map[string]any{"inherit": true}).Token
		tfReadableOnEveryReplica(t, fx.token)
		tfFxVal = fx
	})
	if tfFxVal == nil {
		t.Fatal("the Terraform fixture did not finish (see the first failure)")
	}
	return tfFxVal
}

// createRepo makes the set's repository again: a private local Terraform repository, so every client needs its token. A repository an
// aborted run left is deleted first; its deletion is a job, and a create while it runs answers 409, which is waited out.
func (fx *tfFixture) createRepo(t *testing.T) {
	t.Helper()
	deleteRepository(t, fx.adm, tfRepo)
	body := map[string]any{"key": tfRepo, "class": "local", "format": "terraform"}
	var r reply
	waitFor(t, "the repository "+tfRepo+" to be created", time.Minute, time.Second, func() bool {
		r = fx.adm.do(http.MethodPost, reposRoute, body)
		return r.Status != 409
	})
	r.want(t, "create "+tfRepo, 201)
	t.Cleanup(func() { deleteRepository(t, fx.adm, tfRepo) })
}

// tfReadableOnEveryReplica waits until each packages replica lets the token read the new repository (the bound of R-AUTHZ-028 plus one
// second for the poll and the request): the repository's discovery document answers 200.
func tfReadableOnEveryReplica(t testing.TB, token string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		start := time.Now()
		for {
			r := a.getOverForward("/api/terraform/" + repoRef(tfRepo) + "/.well-known/terraform.json")
			if r.Status == 200 {
				break
			}
			if time.Since(start) > within {
				t.Fatalf("replica %d: repository %s answered %s after its creation, want 200 within %s (R-AUTHZ-028)", i, tfRepo, r, within)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// setupSnippets are the snippets of the client setup of the set's repository for one client by id (credentials=env: the token is the
// reference $QUADER_TOKEN the shell expands).
func (fx *tfFixture) setupSnippets(t testing.TB, client, pkg, version string) map[string]string {
	t.Helper()
	q := url.Values{"client": {client}, "credentials": {"env"}, "package": {pkg}, "version": {version}}
	r := fx.adm.get(repoAPI(tfRepo)+"/client-setup?"+q.Encode()).want(t, "client setup of "+tfRepo+" for "+client, 200)
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	r.JSON(t, &setup)
	out := map[string]string{}
	for _, s := range setup.Snippets {
		out[s.ID] = s.Content
	}
	return out
}

// sh runs a script in a clean home of an image's pod with the publisher's token as $QUADER_TOKEN.
func (fx *tfFixture) sh(t testing.TB, img tfImage, script string) (string, error) {
	t.Helper()
	return tfTry(t, img, []string{"QUADER_TOKEN=" + fx.token}, script)
}

func (fx *tfFixture) must(t testing.TB, img tfImage, script string) string {
	t.Helper()
	out, err := fx.sh(t, img, script)
	if err != nil {
		t.Fatalf("%s: %v\n%s\n%s", img.name, err, script, tailLines(out, 40))
	}
	return out
}
