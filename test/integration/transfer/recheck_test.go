//go:build integration

package transfer

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_AUTHZ_015_ADeployIsDecidedAgainWhenItCommits changes what a deploy's
// caller holds while its body is still arriving: a grant removed, a token revoked,
// a session ended. The commit-time re-check refuses the write, for a new file and
// for an identical re-upload alike, and nothing is stored (R-AUTHZ-015, Q-ARCH-208,
// identity-and-authentication.md Q-AUTH-612). Integration in process, one stack,
// bodies of 28 KiB.
func TestR_AUTHZ_015_ADeployIsDecidedAgainWhenItCommits(t *testing.T) {
	e := newWebEnvOpts(t, testenv.StackOptions{SignIn: true})
	e.breakGlass()
	r := e.newReplica("a", webOpts{})
	r.createRepository("generic-up", nil)
	e.user("uploader")
	e.user("revoked")
	browser := e.stack.BrowserSession(testenv.Person{ID: e.user("signed-in").ID}).Headers()
	// The two whose credential is withdrawn keep their grant throughout: only the credential changes.
	e.grant(r, "up-withdrawn", []string{"generic-up"}, authz.PatternLists{}, map[string][]string{
		"user:revoked": {"read", "deploy"}, "user:signed-in": {"read", "deploy"},
	})
	waitFor(t, "the grant of the two taking effect", 10*time.Second, func() bool {
		return r.get("revoked", "/files/it/generic-up/").status == 200
	})
	grant := func() {
		e.grant(r, "up-deploy", []string{"generic-up"}, authz.PatternLists{}, map[string][]string{"user:uploader": {"read", "deploy"}})
		waitFor(t, "the grant taking effect", 10*time.Second, func() bool {
			return r.get("uploader", "/files/it/generic-up/").status == 200
		})
	}
	// upload sends the first part of the body, makes the change, then sends the rest. Expect: 100-continue holds the body back
	// until the server reads it, which it does only after the request was authenticated and decided: the change falls between
	// the start of the request and its commit, never before the authentication stage.
	upload := func(user, path, content string, change func(), hdr ...string) response {
		pr, pw := io.Pipe()
		done := make(chan response, 1)
		hdr = append(hdr, "Expect", "100-continue")
		go func() { done <- r.do(user, "PUT", path, pr, hdr...) }()
		half := len(content) / 2
		if _, err := pw.Write([]byte(content[:half])); err != nil {
			t.Fatal(err)
		}
		change()
		if _, err := pw.Write([]byte(content[half:])); err != nil {
			t.Fatal(err)
		}
		_ = pw.Close()
		return <-done
	}
	// removeGrant removes the grant and waits until the replica's index refuses the uploader.
	removeGrant := func() {
		if _, err := r.policy.Delete(context.Background(), e.actor(), "up-deploy", errs.AnyRevision); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the removal reaching the replica's index", 10*time.Second, func() bool {
			return r.get("uploader", "/files/it/generic-up/").status == 404
		})
	}
	// refused asserts the 401 of a withdrawn credential, its code, and that no item and no object was written.
	refused := func(t *testing.T, res response, code, path string, puts int) {
		t.Helper()
		if res.status != http.StatusUnauthorized || res.json(t)["code"] != code {
			t.Fatalf("the deploy was answered %d %s, want 401 %s", res.status, res.body, code)
		}
		if n := e.number("SELECT count(*) FROM items WHERE path = $1", path); n != 0 {
			t.Fatalf("%d items were written", n)
		}
		if got := r.obj.puts(); got != puts {
			t.Fatalf("%d objects were written", got-puts)
		}
	}
	content := strings.Repeat("quader-", 4096)

	t.Run("R-AUTHZ-015 a new file is refused at commit", func(t *testing.T) {
		grant()
		res := upload("uploader", "/files/it/generic-up/rel/new.bin", content, removeGrant)
		if res.status == 201 || res.status/100 != 4 {
			t.Fatalf("the deploy committed after its grant was removed: %d %s", res.status, res.body)
		}
		if n := e.number("SELECT count(*) FROM items WHERE path = 'rel/new.bin'"); n != 0 {
			t.Fatalf("%d items were written", n)
		}
	})
	t.Run("R-AUTHZ-015 an identical re-upload is refused at commit", func(t *testing.T) {
		grant()
		if res := r.put("uploader", "/files/it/generic-up/rel/same.bin", content); res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		res := upload("uploader", "/files/it/generic-up/rel/same.bin", content, removeGrant)
		if res.status/100 != 4 {
			t.Fatalf("the re-upload was answered %d after its grant was removed", res.status)
		}
	})
	// R-AUTH-023: a revocation committed before the commit-time re-check stops the upload; the grant stays.
	t.Run("R-AUTHZ-015 a token revoked while the body arrives is refused at commit with 401 invalid_token", func(t *testing.T) {
		h := token.Hash(e.token("revoked"))
		id := e.text("SELECT id::text FROM api_token WHERE secret_sha256 = $1", h[:])
		puts := r.obj.puts()
		res := upload("revoked", "/files/it/generic-up/rel/revoked.bin", content, func() {
			if res := r.do("admin", http.MethodDelete, "/api/v1/tokens/"+id, nil); res.status != http.StatusNoContent {
				t.Fatalf("revoke: %d %s", res.status, res.body)
			}
		})
		refused(t, res, errs.CodeInvalidToken, "rel/revoked.bin", puts)
	})
	// R-AUTH-010: a session ended while a browser's upload of the content route runs.
	t.Run("R-AUTHZ-015 a session ended while the body arrives is refused at commit with 401 session_expired", func(t *testing.T) {
		const base = "/api/v1/projects/it/repositories/generic-up/content/rel/"
		// The session deploys before it ends: the refusal below is the end's, not a session the replica never accepted.
		if res := r.do("", "PUT", base+"before.bin", strings.NewReader("before"), browser...); res.status != http.StatusCreated {
			t.Fatalf("the session's upload before the end: %d %s", res.status, res.body)
		}
		puts := r.obj.puts()
		res := upload("", base+"session.bin", content, func() {
			if res := r.do("admin", http.MethodDelete, "/api/v1/users/signed-in/sessions", nil); res.status != http.StatusNoContent {
				t.Fatalf("end the sessions: %d %s", res.status, res.body)
			}
		}, browser...)
		refused(t, res, errs.CodeSessionExpired, "rel/session.bin", puts)
	})
}
