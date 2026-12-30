//go:build integration

package mavenlocal

import (
	"crypto/sha1" //nolint:gosec // G505: the checksum file Maven reads
	"encoding/hex"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
)

// letters are n letters and digits that do not compress, so an index holds every one of them.
func letters(seed uint64, n int) string {
	const set = "abcdefghijklmnopqrstuvwxyz0123456789"
	r := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // a test's names, no secret
	b := make([]byte, n)
	for i := range b {
		b[i] = set[r.IntN(len(set))]
	}
	return string(b)
}

// longNames: the marker of a Gradle plugin whose ID has 121 characters, a name of 257 bytes, and the widest path of the layout (a name of
// 1,024 bytes, a version of 128 and a file name of 255) are stored, each name with its automatic claim; the last file's checksum file is
// answered and taken, whose own name is longer (R-MVN-012); a name of 1,025 bytes answers
// 400 with the reason and not the path. The widest version is copied and moved into another local repository, which claims the name too,
// and deleted there and restored from the trash can (R-MVN-003, R-REPO-023). About twelve requests of files below 100 bytes.
func longNames(t *testing.T, e *env) {
	claims := func(repo, name string) int64 {
		t.Helper()
		return e.st.Number(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id
			WHERE r.key = $1 AND c.pattern = $2 AND c.source = 'auto'`, repo, name)
	}
	id := "com.example.build." + letters(1, 121-18)
	marker := id + ".gradle.plugin"
	if n := len(id + ":" + marker); n != 257 {
		t.Fatalf("the marker's name has %d bytes", n)
	}
	status(t, e.put(e.tokA, strings.ReplaceAll(id, ".", "/")+"/"+marker+"/1.0/"+marker+"-1.0.module", []byte("{}")), http.StatusCreated, "")
	if n := claims(repo, id+":"+marker); n != 1 {
		t.Errorf("%d claims of the marker, want 1", n)
	}

	// A group of four folders of up to 255 bytes and an artifact ID of 40: 1,024 bytes with the colon.
	group := []string{letters(2, 255), letters(3, 255), letters(4, 255), letters(5, 215)}
	artifact, version := letters(6, 40), "1."+letters(7, 126)
	name := strings.Join(group, ".") + ":" + artifact
	dir := strings.Join(group, "/") + "/" + artifact + "/" + version
	file := artifact + "-" + version + "-"
	file += letters(8, 255-len(file)-len(".jar")) + ".jar"
	if len(name) != 1024 || len(file) != 255 || len(dir+"/"+file) != 1409 {
		t.Fatalf("a name of %d bytes, a file name of %d, a path of %d", len(name), len(file), len(dir+"/"+file))
	}
	status(t, e.put(e.tokA, dir+"/"+file, []byte("PK\x03\x04 wide")), http.StatusCreated, "")
	status(t, e.get(e.tokC, dir+"/"+file), http.StatusOK, "")
	sum := sha1.Sum([]byte("PK\x03\x04 wide")) //nolint:gosec // G401: the checksum file Maven reads
	digest := hex.EncodeToString(sum[:])
	if got := e.get(e.tokC, dir+"/"+file+".sha1"); got.Status != http.StatusOK || string(got.Body) != digest {
		t.Errorf("the checksum file of a file name of 255 bytes: %d %q, want %s", got.Status, got.Body, digest)
	}
	status(t, e.put(e.tokA, dir+"/"+file+".sha1", []byte(digest)), http.StatusCreated, "")
	if n := claims(repo, name); n != 1 {
		t.Errorf("%d claims of the name of 1024 bytes, want 1", n)
	}
	usedAndFound(t, e, name, version)
	long := e.put(e.tokA, strings.Join(group, "/")+"x/"+artifact+"/"+version+"/"+file, []byte("PK"))
	if status(t, long, http.StatusBadRequest, "invalid_path"); !strings.HasPrefix(string(long.Body), "invalid_path: The package name groupId:artifactId is longer than 1024 bytes.") {
		t.Errorf("the refusal of a name of 1025 bytes: %q", long.Body)
	}

	for _, act := range []struct{ how, from, to string }{{"copy", repo, promoted}, {"move", promoted, swept}} {
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/"+act.how, e.tokA, map[string]any{
			"source": map[string]string{"repository": project + "/" + act.from, "path": dir},
			"target": map[string]string{"repository": project + "/" + act.to, "path": dir},
		})
		if a.Status != http.StatusOK {
			t.Fatalf("the %s: %d %s", act.how, a.Status, a.Body)
		}
		if n := claims(act.to, name); n != 1 {
			t.Errorf("%d claims of the name after the %s, want 1", n, act.how)
		}
	}
	at := "/" + project + "/" + swept + "/" + dir + "/" + file
	status(t, e.send(http.MethodDelete, "/files"+at, e.tokA, nil), http.StatusNoContent, "")
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.tokA, map[string]any{
		"source": map[string]string{"repository": project + "/" + swept, "path": dir + "/" + file},
	}); a.Status != http.StatusOK {
		t.Fatalf("the restore: %d %s", a.Status, a.Body)
	}
	status(t, e.send(http.MethodGet, "/api/maven"+at, e.tokC, nil), http.StatusOK, "")
}

// usedAndFound: a POM that depends on the stored name of 1,024 bytes is in the list of its dependents and in the package list filtered by
// dependsOn (R-API-086). One upload of 1.3 KB and two reads.
func usedAndFound(t *testing.T, e *env, name, version string) {
	t.Helper()
	group, artifact, _ := strings.Cut(name, ":")
	pom := `<project><modelVersion>4.0.0</modelVersion><groupId>com.example</groupId><artifactId>uses-long</artifactId><version>1.0</version>` +
		`<dependencies><dependency><groupId>` + group + `</groupId><artifactId>` + artifact + `</artifactId><version>1</version></dependency></dependencies></project>`
	status(t, e.put(e.tokA, "com/example/uses-long/1.0/uses-long-1.0.pom", []byte(pom)), http.StatusCreated, "")
	for what, path := range map[string]string{
		"its dependents":        "/" + url.PathEscape(view.ID("maven", name)) + "/versions/" + url.PathEscape(version) + "/dependents",
		"the list by dependsOn": "?format=maven&dependsOn=" + url.QueryEscape(name),
	} {
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages"+path, e.tokC, nil)
		var list struct{ Items []struct{ Name string } }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &list) != nil || len(list.Items) != 1 || list.Items[0].Name != "com.example:uses-long" {
			t.Errorf("%s: %d %.300s, want com.example:uses-long alone", what, a.Status, a.Body)
		}
	}
}
