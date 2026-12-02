//go:build integration

package registry

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_OCI_005_ARegistryTokenGivesNothingOnARepositoryCreatedAgainUnderItsName: a registry token names web/docker-local in its grant,
// but the grant is a ceiling and every request is decided again on the repository the name means now (R-OCI-005, R-AUTHZ-004: a
// policy keeps the repository's ID). After the administrator deleted web/docker-local and created it again with the same image, the
// token of the user who could push and read there pushes nothing to it and mounts nothing from it. One replica of the role all, which
// runs the delete; images of bytes; about 5 s.
func TestR_OCI_005_ARegistryTokenGivesNothingOnARepositoryCreatedAgainUnderItsName(t *testing.T) {
	var mover string
	e := newEnv(t, func(e *env, o *testenv.ReplicaOptions) {
		p := e.st.User("mover")
		e.st.Policy("mover-both", []string{"read", "deploy"}, []string{"web/docker-local", "web/team-local"}, p)
		mover = e.st.Token(p, scope.Default())
		o.Role = "all"
	})
	img := newImage("recreated")
	if a := e.push(bearer(mover), "web/docker-local/app", "1", img); a.Code != http.StatusCreated {
		t.Fatalf("mover's push: %d %s", a.Code, a.Body.String())
	}
	both := registrytoken.Pull | registrytoken.Push
	rgt := e.mint("default", "", mover, registrytoken.Grant{Entries: []registrytoken.Entry{
		{Repo: local, Name: "app", Actions: both}, {Repo: teamLocal, Name: "before", Actions: both}, {Repo: teamLocal, Name: "after", Actions: both},
	}}, false)
	d := digestOf(img.layer)
	mount := func(tgt string) answer {
		return e.send("default", req{method: "POST", auth: bearer(rgt), path: "/v2/web/team-local/" + tgt + "/blobs/uploads/?mount=" + d + "&from=web/docker-local/app"})
	}
	if a := mount("before"); a.Code != http.StatusCreated {
		t.Fatalf("the mount before the delete: %d %s", a.Code, a.Body.String())
	}

	if a := e.send("default", req{method: "DELETE", auth: bearer(e.admin), path: "/api/v1/projects/web/repositories/docker-local"}); a.Code != http.StatusAccepted {
		t.Fatalf("delete: %d %s", a.Code, a.Body.String())
	}
	testenv.WaitFor(t, "the key free", 30*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM repositories WHERE key = 'docker-local'`) == 0
	})
	body, _ := json.Marshal(map[string]any{"key": "docker-local", "class": "local", "format": "oci"})
	if a := e.send("default", req{
		method: "POST", auth: bearer(e.admin), path: "/api/v1/projects/web/repositories", body: body,
		header: map[string]string{"Content-Type": "application/json"},
	}); a.Code != http.StatusCreated {
		t.Fatalf("create again: %d %s", a.Code, a.Body.String())
	}
	testenv.WaitFor(t, "the new repository on the replica", 15*time.Second, func() bool {
		return e.push(bearer(e.admin), "web/docker-local/app", "1", img).Code == http.StatusCreated
	})

	if a := e.push(bearer(rgt), "web/docker-local/app", "2", img); a.Code != http.StatusForbidden && a.Code != http.StatusNotFound &&
		a.Code != http.StatusUnauthorized {
		t.Fatalf("the old token's push to the new repository: %d %s", a.Code, a.Body.String())
	}
	a := mount("after")
	if a.Code != http.StatusAccepted {
		t.Fatalf("the old token's mount from the new repository: %d %s, want the 202 of a source it cannot read", a.Code, a.Body.String())
	}
	if got := e.send("default", req{method: "HEAD", auth: bearer(e.admin), path: "/v2/web/team-local/after/blobs/" + d}); got.Code != http.StatusNotFound {
		t.Fatalf("the refused mount linked the blob: %d", got.Code)
	}
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'docker-local' AND i.path LIKE 'app/_tags/2'`); n != 0 {
		t.Fatal("the old token's push left a tag")
	}
}
