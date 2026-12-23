//go:build integration

package api

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// pictures is TestR_API_055_ThePicturesOfAProjectAndARepository's installation and shorthands.
type pictures struct {
	*env
	r *testenv.Replica
}

func (p pictures) at(t *testing.T) pictures { p.env = p.env.at(t); return p }

func (p pictures) do(token, method, path string, body any, hdr ...string) testenv.Answer {
	p.t.Helper()
	return p.stack.Do(p.r, method, path, token, body, hdr...)
}

// want sends a request and fails the test unless it answers the status.
func (p pictures) want(status int, token, method, path string, body any, hdr ...string) testenv.Answer {
	p.t.Helper()
	a := p.do(token, method, path, body, hdr...)
	if a.Status != status {
		p.t.Fatalf("%s %s: %d %s, want %d", method, path, a.Status, a.Body, status)
	}
	return a
}

// TestR_API_055_ThePicturesOfAProjectAndARepository drives the pictures of a project and of a repository on the running composition
// root: their records, two changes of the cut with one tag, who reads them, a move and a delete. The images are three PNGs of a few
// hundred bytes; who may set one is TestR_API_055_WhoSetsAPicture (unit).
func TestR_API_055_ThePicturesOfAProjectAndARepository(t *testing.T) {
	const (
		project = "/api/v1/projects/pics"
		repo    = project + "/repositories/npm-libs"
		patch   = "application/merge-patch+json"
	)
	e := newEnv(t, true)
	p := pictures{e, e.stack.Start(t, testenv.ReplicaOptions{Name: "pictures", Role: "all"})}
	admin := e.admin.token
	for _, key := range []string{"pics", "other"} {
		p.want(201, admin, "POST", "/api/v1/projects", map[string]any{"key": key, "displayName": key, "visibility": "public"}, "Idempotency-Key", "p-"+key)
	}
	p.want(201, admin, "POST", project+"/repositories", map[string]any{
		"key": "npm-libs", "class": "local", "format": "npm", "visibility": map[string]any{"artifacts": "public"},
	}, "Idempotency-Key", "r-1")
	urlOf := func(a testenv.Answer) string { t.Helper(); u, _ := a.JSON(t)["avatarUrl"].(string); return u }
	digestOf := func(url string) string { return url[strings.LastIndexByte(url, '/')+1:] }
	queued := func(where string, args ...any) int64 {
		return e.scalar("SELECT count(*) FROM quader.blob_gc_queue WHERE sha256 IN ("+where+")", args...)
	}

	var icon string // the address of the project's icon
	t.Run("R-API-055 a project's icon stands in its record and in the list, and its version stays", func(t *testing.T) {
		p := p.at(t)
		before := p.want(200, admin, "GET", project, nil)
		if v, present := before.JSON(t)["avatarUrl"]; !present || v != nil {
			t.Fatalf("avatarUrl = %v (present %v), want null", v, present)
		}
		put := p.want(200, admin, "PUT", project+"/avatar?zoom=2&x=0.25", avatarPNG(t, 96, 64), "Content-Type", "image/png")
		icon, _ = put.JSON(t)["url"].(string)
		after := p.want(200, admin, "GET", project, nil)
		if !strings.HasPrefix(icon, project+"/avatar/") || urlOf(after) != icon || after.Header.Get("ETag") != before.Header.Get("ETag") {
			t.Fatalf("icon %q, record %q, ETag %s then %s", icon, urlOf(after), before.Header.Get("ETag"), after.Header.Get("ETag"))
		}
		if list := p.want(200, admin, "GET", "/api/v1/projects", nil); strings.Count(string(list.Body), `"avatarUrl":"`+icon+`"`) != 1 {
			t.Errorf("the list: %s", list.Body)
		}
		if n := p.scalar("SELECT count(*) FROM quader.audit_event WHERE action = 'authz.project.avatar_set' AND project = 'pics'"); n != 1 {
			t.Errorf("%d events, want 1", n)
		}
	})
	t.Run("R-API-055 a repository's icon stands in its records and moves their tag, and its revision stays", func(t *testing.T) {
		p := p.at(t)
		before := p.want(200, admin, "GET", repo, nil)
		put := p.want(200, admin, "PUT", repo+"/avatar", avatarPNG(t, 64, 64), "Content-Type", "image/png")
		url, _ := put.JSON(t)["url"].(string)
		full, view := p.want(200, admin, "GET", repo, nil), p.want(200, e.bob.token, "GET", repo, nil)
		if !strings.HasPrefix(url, repo+"/avatar/") || urlOf(full) != url || urlOf(view) != url {
			t.Fatalf("url %q, the record %q, the consumer's view %q", url, urlOf(full), urlOf(view))
		}
		for who, token := range map[string]string{"the administrator": admin, "a reader": e.bob.token} {
			if list := p.want(200, token, "GET", project+"/repositories", nil); strings.Count(string(list.Body), `"avatarUrl":"`+url+`"`) != 1 {
				t.Errorf("the list of %s: %s", who, list.Body)
			}
		}
		if again := p.do(admin, "GET", repo, nil, "If-None-Match", before.Header.Get("ETag")); again.Status != 200 {
			t.Errorf("a conditional read with the tag from before the picture: %d, want 200", again.Status)
		}
		p.want(200, admin, "PATCH", repo, map[string]any{"description": "d"}, "If-Match", before.Header.Get("ETag"), "Content-Type", patch)
	})
	t.Run("R-API-012 of two changes of the cut with one tag at the same time one is taken and the other is 412", func(t *testing.T) {
		p := p.at(t)
		tag := p.want(200, admin, "GET", project+"/avatar", nil).Header.Get("ETag")
		var wg sync.WaitGroup
		status := make([]int, 2)
		for i, zoom := range []float64{1, 1.5} {
			wg.Go(func() {
				status[i] = p.do(admin, "PATCH", project+"/avatar", map[string]any{"cut": map[string]any{"zoom": zoom}}, "If-Match", tag, "Content-Type", patch).Status
			})
		}
		wg.Wait()
		if status[0]+status[1] != 200+412 {
			t.Fatalf("%v, want a 200 and a 412", status)
		}
		if n := queued("decode($1, 'hex')", digestOf(icon)); n != 1 {
			t.Errorf("the replaced icon is queued for collection %d times, want 1", n)
		}
		icon = urlOf(p.want(200, admin, "GET", project, nil))
	})
	t.Run("R-API-016 a visitor reads 60 pictures of a public project at once, and the next call is admitted", func(t *testing.T) {
		p := p.at(t)
		for i := range 60 {
			if a := p.do("", "GET", icon, nil); a.Status != 200 || a.Header.Get("Content-Type") != "image/png" {
				t.Fatalf("picture %d: %d %s", i+1, a.Status, a.Body)
			}
		}
		p.want(200, "", "GET", project, nil)
	})
	t.Run("R-API-055 the address of a user's image answers for a user's icon alone", func(t *testing.T) {
		p := p.at(t)
		p.want(200, e.alice.token, "PUT", "/api/v1/users/me/avatar", avatarPNG(t, 64, 96), "Content-Type", "image/png")
		source := p.stack.Text("SELECT encode(blob_sha256, 'hex') FROM quader.avatars WHERE user_id = $1::uuid AND part = 'source'", e.alice.ID)
		for name, digest := range map[string]string{"a project's icon": digestOf(icon), "a user's whole picture": source} {
			if a := p.do(e.bob.token, "GET", "/api/v1/avatars/"+digest, nil); a.Status != 404 {
				t.Errorf("%s: %d, want 404", name, a.Status)
			}
		}
	})
	t.Run("R-AUTHZ-041 the project upstream has no picture", func(t *testing.T) {
		p := p.at(t)
		if a := p.do(admin, "PUT", "/api/v1/projects/upstream/avatar", avatarPNG(t, 64, 64), "Content-Type", "image/png"); a.Status != 409 || a.Code(t) != "managed_by_product" {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	const moved = "/api/v1/projects/other/repositories/npm-libs"
	t.Run("R-REPO-060 a repository that moves takes its picture along", func(t *testing.T) {
		p := p.at(t)
		old := urlOf(p.want(200, admin, "GET", repo, nil))
		url := urlOf(p.want(200, admin, "POST", repo+"/move", map[string]any{"project": "other"}))
		if url != moved+"/avatar/"+digestOf(old) {
			t.Fatalf("avatarUrl %q after the move, %q before", url, old)
		}
		p.want(200, admin, "GET", url, nil)
		p.want(404, admin, "GET", old, nil)
	})
	t.Run("R-API-055 a repository that is being deleted has no picture, and its two images are queued for collection", func(t *testing.T) {
		p := p.at(t)
		url := urlOf(p.want(200, admin, "GET", moved, nil))
		digests := p.stack.Text(`SELECT string_agg(encode(blob_sha256, 'hex'), ',') FROM quader.avatars WHERE repository_id IS NOT NULL`)
		del := p.want(202, admin, "DELETE", moved, nil, "Idempotency-Key", "d-1")
		p.want(404, e.bob.token, "GET", url, nil)
		p.want(404, admin, "DELETE", moved+"/avatar", nil)
		job, _ := del.JSON(t)["job"].(map[string]any)
		id, _ := job["id"].(string)
		p.stack.WaitJob(t, id)
		if n := queued("SELECT decode(d, 'hex') FROM unnest(string_to_array($1, ',')) d", digests); n != 2 {
			t.Errorf("%d of the two images are queued for collection (%s)", n, digests)
		}
	})
	t.Run("R-API-055 a removed picture is null again", func(t *testing.T) {
		p := p.at(t)
		p.want(http.StatusNoContent, admin, "DELETE", project+"/avatar", nil)
		p.want(404, admin, "GET", project+"/avatar", nil)
		if v := p.want(200, admin, "GET", project, nil).JSON(t)["avatarUrl"]; v != nil {
			t.Errorf("avatarUrl = %v", v)
		}
	})
}
