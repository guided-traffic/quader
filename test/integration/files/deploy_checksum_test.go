//go:build integration

package files

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// deployByChecksum drives both forms of a deploy by checksum through /files/ of a web replica with the real decision point and object
// store (storage.md R-STOR-008, api-and-ui.md R-API-026), on the stack of TestR_STOR_020_ItemProperties: about 1 s there, 0.7 s of it the
// declaration of a role. Its repositories and users are its own, so nothing of the property cases reaches it: ci reads generic-a and
// deploys to generic-c, outsider reads and deploys generic-b only, inspector deploys to generic-b and reads metadata everywhere (the role
// auditor). The content is 12 bytes.
func deployByChecksum(t *testing.T, e *env, r *replica) {
	e.user("ci")
	e.user("outsider")
	e.user("inspector")
	r.createRepository("generic-a", nil)
	r.createRepository("generic-b", nil)
	r.createRepository("generic-c", nil)
	e.grant(r, "ci", []string{"generic-a", "generic-c"}, authz.PatternLists{}, map[string][]string{"user:ci": {"read", "deploy"}})
	e.grant(r, "outsider", []string{"generic-b"}, authz.PatternLists{}, map[string][]string{"user:outsider": {"read", "deploy"}})
	e.grant(r, "inspector", []string{"generic-b"}, authz.PatternLists{}, map[string][]string{"user:inspector": {"deploy"}})
	if err := testenv.DeclareRoleBindings(e.cfg, config.AuthzRoleBinding{Role: "auditor", User: "inspector"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the policies", 10*time.Second, func() bool {
		return r.get("outsider", "/api/v1/projects/it/repositories/generic-b").status == 200 &&
			r.get("ci", "/api/v1/projects/it/repositories/generic-a").status == 200
	})
	const content = "widget bytes"
	if res := r.put("admin", "/files/it/generic-a/tools/widget.bin", content); res.status != 201 {
		t.Fatalf("upload: %d %s", res.status, res.body)
	}
	sum := sha256.Sum256([]byte(content))
	digest := "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
	explicit := func(user, path, digest string) response {
		return r.put(user, path, "", "Quader-Deploy-By-Checksum", "?1", "Repr-Digest", digest)
	}

	t.Run("R-STOR-008 R-API-026 the explicit form creates the file from the stored blob, without an object write", func(t *testing.T) {
		r := r.at(t)
		puts := r.obj.puts.Load()
		res := explicit("ci", "/files/it/generic-c/copy/widget.bin", digest)
		if digests, _ := res.json(t)["digests"].(map[string]any); res.status != 201 || digests["sha256"] != hex.EncodeToString(sum[:]) {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got := r.obj.puts.Load() - puts; got != 0 {
			t.Errorf("%d objects written for a deploy by checksum", got)
		}
		if got := r.get("ci", "/files/it/generic-c/copy/widget.bin"); got.status != 200 || got.text() != content {
			t.Errorf("the linked file answers %d %q", got.status, got.body)
		}
		if again := explicit("ci", "/files/it/generic-c/copy/widget.bin", digest); again.status != 200 {
			t.Errorf("the same deploy again: %d %s", again.status, again.body)
		}
		// The deploy that linked, and not the one that found the file, is a download of the file it was decided on (R-STOR-015).
		var downloads []audit.Event
		for _, ev := range r.rec.ofType(audit.EventArtifactDownloaded) {
			if ev.Repository == "it/generic-a" && ev.Path == "tools/widget.bin" {
				downloads = append(downloads, ev)
			}
		}
		if len(downloads) != 1 || downloads[0].Actor.Name != "ci" || !strings.Contains(string(downloads[0].Details), hex.EncodeToString(sum[:])) {
			t.Errorf("the downloads recorded on the source: %+v", downloads)
		}
		if err := r.stats.Flush(t.Context()); err != nil {
			t.Fatal(err)
		}
		if n := r.get("admin", "/api/v1/projects/it/repositories/generic-a/stats?path=tools/widget.bin").json(t)["downloads"]; n != 1.0 {
			t.Errorf("the source counts %v downloads, want 1", n)
		}
	})

	t.Run("R-STOR-008 R-API-026 a reference the caller may not read answers exactly as unknown content", func(t *testing.T) {
		r := r.at(t)
		hidden := problemOf(t, explicit("outsider", "/files/it/generic-b/mine.bin", digest), 404, "content_not_found")
		other := sha256.Sum256([]byte("nobody stores this"))
		unknown := problemOf(t, explicit("outsider", "/files/it/generic-b/mine.bin", "sha-256=:"+base64.StdEncoding.EncodeToString(other[:])+":"),
			404, "content_not_found")
		if hidden["detail"] != unknown["detail"] || hidden["title"] != unknown["title"] {
			t.Errorf("hidden %v, unknown %v", hidden, unknown)
		}
		if res := r.get("outsider", "/files/it/generic-b/mine.bin"); res.status != 404 {
			t.Errorf("a refused deploy by checksum stored a file: %d", res.status)
		}
	})

	t.Run("R-STOR-008 a caller who reads metadata alone lists the file and gets the answer of unknown content", func(t *testing.T) {
		r := r.at(t)
		const list = "/api/v1/projects/it/repositories/generic-a/children?path=tools"
		waitFor(t, "the role", 10*time.Second, func() bool { return strings.Contains(r.get("inspector", list).text(), "widget.bin") })
		if res := r.get("inspector", "/files/it/generic-a/tools/widget.bin"); res.status != 404 && res.status != 403 {
			t.Fatalf("the caller fetches the file: %d", res.status)
		}
		puts := r.obj.puts.Load()
		listed := problemOf(t, explicit("inspector", "/files/it/generic-b/listed.bin", digest), 404, "content_not_found")
		other := sha256.Sum256([]byte("nobody stores this"))
		unknown := problemOf(t, explicit("inspector", "/files/it/generic-b/listed.bin", "sha-256=:"+base64.StdEncoding.EncodeToString(other[:])+":"),
			404, "content_not_found")
		if listed["detail"] != unknown["detail"] || listed["title"] != unknown["title"] {
			t.Errorf("listed %v, unknown %v", listed, unknown)
		}
		if got := r.obj.puts.Load() - puts; got != 0 {
			t.Errorf("%d objects written", got)
		}
		if res := r.get("admin", "/files/it/generic-b/listed.bin"); res.status != 404 {
			t.Errorf("a refused deploy by checksum stored a file: %d", res.status)
		}
	})

	t.Run("R-STOR-008 the transparent form answers 201 before the body; a caller who may not read the content sends it", func(t *testing.T) {
		puts := r.obj.puts.Load()
		if first := r.expectContinue(t, "ci", "/files/it/generic-c/expect/widget.bin", digest, content); first != "201" {
			t.Fatalf("the first answer is %s, want 201 without 100 Continue", first)
		}
		if got := r.obj.puts.Load() - puts; got != 0 {
			t.Errorf("%d objects written", got)
		}
		if first := r.expectContinue(t, "outsider", "/files/it/generic-b/expect/widget.bin", digest, content); first != "100 201" {
			t.Errorf("the answers are %s, want 100 Continue and then 201 of the upload", first)
		}
	})
}

// expectContinue sends a PUT with Expect: 100-continue over its own connection and returns the status codes it read, space-separated:
// "201" when the final answer came before the body, "100 201" when the server asked for the body, which is then sent.
func (r *replica) expectContinue(t *testing.T, user, path, digest, body string) string {
	t.Helper()
	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(r.baseURL, "http://"), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	head := "PUT " + path + " HTTP/1.1\r\nHost: " + strings.TrimPrefix(r.baseURL, "http://") + "\r\nAuthorization: Bearer " + user +
		"\r\nExpect: 100-continue\r\nRepr-Digest: " + digest + "\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n"
	if _, err := conn.Write([]byte(head)); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	res, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusContinue {
		return strconv.Itoa(res.StatusCode)
	}
	if _, err := conn.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	final, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = final.Body.Close()
	return "100 " + strconv.Itoa(final.StatusCode)
}
