//go:build e2e

package e2e

// The harness of the Terraform acceptance tests (formats/terraform.md R-TF-014): a publisher with a token, the two repositories the dev
// values bind to a host each, made by the test that uses one, the setup snippets the API renders for them, and the three clients of
// terraform_clients_test.go. The scenarios are in terraform_modules_test.go, terraform_providers_test.go and terraform_limits_test.go;
// docs/developer/e2e.md#the-terraform-tests describes the whole.
//
// The set stays in the default profile: what scatter shows (a write in force on every replica) is the same for every format and is tested
// without a format's client (CLAUDE.md, "Tests stay runnable"). A new repository is waited for on every packages replica there is.

import (
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"testing"
	"time"
)

const (
	tfPublisher = "e2e-terraform" // the publisher: read, deploy and delete on the set's repositories
	// tfRepo is the key of the set's repository in e2eProject; deploy/dev/values-dev.yaml binds tfBoundHost to e2e/terraform
	// (endpoints.default.hostRoots, R-EP-002), so the key is fixed and the repository is made again by every run.
	tfRepo = "terraform"
	// tfLimitsRepo is the repository of the case of the download limits, bound to tfLimitsHost: its rule refuses the clients' downloads,
	// so it is a repository of its own, and a module address names the host of its registry, so it needs a host of its own (Q-TF-37).
	tfLimitsRepo = "terraform-limits"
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

// tfFx creates the publisher and its token, once per run.
func tfFx(t *testing.T) *tfFixture {
	t.Helper()
	tfFxOnce.Do(func() {
		adm := adminAPI(t)
		fx := &tfFixture{adm: adm}
		ensureSA(t, adm, tfPublisher)
		// one policy for both repositories by a glob (R-AUTHZ-004), which names no repository that must exist yet: each test makes the
		// repository it uses
		ensurePolicy(t, adm, tfPublisher, []string{"terraform*"}, [2]any{"sa:" + tfPublisher, []string{"read", "deploy", "delete"}})
		fx.token = freshSAToken(t, adm, tfPublisher, 3600, map[string]any{"inherit": true}).Token
		tfFxVal = fx
	})
	if tfFxVal == nil {
		t.Fatal("the Terraform fixture did not finish (see the first failure)")
	}
	return tfFxVal
}

// repo makes one of the set's repositories again for a test, a private local Terraform repository, so every client needs its token, and
// waits until every replica lets the publisher read it. The repository goes with the test. One that an aborted run or the test before
// left is deleted first; its deletion is a job, and a create while it runs answers 409, which is waited out.
func (fx *tfFixture) repo(t *testing.T, key string) {
	t.Helper()
	fx.create(t, map[string]any{"key": key, "class": "local", "format": "terraform"})
}

// create makes a repository of the set from its creation body, as repo makes a local one.
func (fx *tfFixture) create(t *testing.T, body map[string]any) {
	t.Helper()
	key, _ := body["key"].(string)
	deleteRepository(t, fx.adm, key)
	var r reply
	waitFor(t, "the repository "+key+" to be created", time.Minute, time.Second, func() bool {
		r = fx.adm.do(http.MethodPost, reposRoute, body)
		return r.Status != 409
	})
	r.want(t, "create "+key, 201)
	t.Cleanup(func() { deleteRepository(t, fx.adm, key) })
	tfReadableOnEveryReplica(t, fx.token, key)
}

// tfReadableOnEveryReplica waits until each packages replica lets the token read a new repository (the bound of R-AUTHZ-028 plus one
// second for the poll and the request): the repository's discovery document answers 200.
func tfReadableOnEveryReplica(t testing.TB, token, key string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		start := time.Now()
		for {
			r := a.getOverForward(tfRepoPath(key) + "/.well-known/terraform.json")
			if r.Status == 200 {
				break
			}
			if time.Since(start) > within {
				t.Fatalf("replica %d: repository %s answered %s after its creation, want 200 within %s (R-AUTHZ-028)", i, key, r, within)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// tfRepoPath is the path of a repository's address below the main host: /api/terraform/<project>/<key>.
func tfRepoPath(key string) string { return "/api/terraform/" + repoRef(key) }

// setupSnippets are the snippets of the client setup of one of the set's repositories for one client by id (credentials=env: the token
// is the reference $QUADER_TOKEN the shell expands).
func (fx *tfFixture) setupSnippets(t testing.TB, key, client, pkg, version string) map[string]string {
	t.Helper()
	q := url.Values{"client": {client}, "credentials": {"env"}, "package": {pkg}, "version": {version}}
	r := fx.adm.get(repoAPI(key)+"/client-setup?"+q.Encode()).want(t, "client setup of "+key+" for "+client, 200)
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
		t.Fatalf("%s: %v\n%s\n%s", img.name, err, script, tailLines(tfPlain(out), 40))
	}
	return out
}

var (
	tfColour = regexp.MustCompile("\x1b\\[[0-9;]*m")
	tfGrant  = regexp.MustCompile(`qdr_sig=[^"&\s]+`)
)

// tfPlain is a client's output without its colours and with the signature of every download grant cut: a grant is a bearer credential
// until it expires (R-EP-021), and the output goes into the run's artifacts.
func tfPlain(out string) string {
	return tfGrant.ReplaceAllString(tfColour.ReplaceAllString(out, ""), "qdr_sig=…")
}
