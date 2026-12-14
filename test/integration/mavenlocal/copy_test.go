//go:build integration

package mavenlocal

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// promoted is the local repository a copy and a move take versions into (R-MVN-025).
const promoted = "maven-release"

// copyOutcome is what the test reads of a copy's answer (storage.md R-STOR-019).
type copyOutcome struct {
	Files, Unchanged int
	Messages         []struct{ Level, Path, Code string }
}

// aCopyAndAMove: the copy of a snapshot version of two builds through the version route stores every build's files in another local
// repository, whose snapshot document names the newer build per file kind and whose files answer the checksums of their bytes; the
// same copy again is unchanged; a release moved there by its folder is listed by the target's artifact document, and its source path
// takes its own bytes again and no others (R-MVN-011, R-MVN-013, R-MVN-025). Seven files of bytes, about fifteen requests.
func aCopyAndAMove(t *testing.T, e *env) {
	const dir = "org/acme/promo/"
	b1, b2 := "promo-3.0-20261214.090000-1", "promo-3.0-20261214.100000-2"
	jar2 := []byte("PK\x03\x04 build 2 of promo")
	files := map[string][]byte{
		dir + "3.0-SNAPSHOT/" + b1 + ".pom": pomOf("promo", "3.0-SNAPSHOT", "jar"),
		dir + "3.0-SNAPSHOT/" + b1 + ".jar": []byte("PK\x03\x04 build 1 of promo"),
		dir + "3.0-SNAPSHOT/" + b2 + ".pom": pomOf("promo", "3.0-SNAPSHOT", "jar"),
		dir + "3.0-SNAPSHOT/" + b2 + ".jar": jar2,
		dir + "2.0/promo-2.0.pom":           pomOf("promo", "2.0", "jar"),
		dir + "2.0/promo-2.0.jar":           []byte("PK\x03\x04 promo 2.0"),
	}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		status(t, e.put(e.tokA, p, files[p]), http.StatusCreated, "")
	}
	target := func(p string) testenv.Answer {
		return e.send(http.MethodGet, "/api/maven/"+project+"/"+promoted+"/"+p, e.tokC, nil)
	}

	copyOnce := func() copyOutcome {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/org.acme:promo/versions/3.0-SNAPSHOT/copy",
			e.tokA, map[string]any{"target": project + "/" + promoted})
		var out copyOutcome
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		return out
	}
	if got := copyOnce(); got.Files != 4 || len(got.Messages) != 0 {
		t.Fatalf("the copy: %+v", got)
	}
	a := target(dir + "3.0-SNAPSHOT/maven-metadata.xml")
	var d document
	if a.Status != http.StatusOK || xml.Unmarshal(a.Body, &d) != nil || d.Versioning.Snapshot.BuildNumber != 2 ||
		d.snapshotValues()[".jar"] != "3.0-20261214.100000-2" {
		t.Fatalf("the target's snapshot document: %d %s", a.Status, a.Body)
	}
	if s := target(dir + "3.0-SNAPSHOT/" + b2 + ".jar.sha1"); s.Status != http.StatusOK || !bytes.Equal(s.Body, sha1Hex(jar2)) {
		t.Fatalf("the copied JAR's .sha1: %d %q", s.Status, s.Body)
	}
	if got := copyOnce(); got.Files != 0 || got.Unchanged != 4 {
		t.Fatalf("the same copy again: %+v", got)
	}

	mv := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.tokA, map[string]any{
		"source": map[string]string{"repository": project + "/" + repo, "path": dir + "2.0"},
		"target": map[string]string{"repository": project + "/" + promoted, "path": dir + "2.0"},
	})
	if mv.Status != http.StatusOK {
		t.Fatalf("the move: %d %s", mv.Status, mv.Body)
	}
	if a := target(dir + "maven-metadata.xml"); a.Status != http.StatusOK || xml.Unmarshal(a.Body, &d) != nil ||
		!slices.Equal(d.Versioning.Versions, []string{"2.0", "3.0-SNAPSHOT"}) {
		t.Fatalf("the target's artifact document: %d %s", a.Status, a.Body)
	}
	status(t, e.get(e.tokC, dir+"2.0/promo-2.0.jar"), http.StatusNotFound, "not_found")
	status(t, e.put(e.tokA, dir+"2.0/promo-2.0.jar", []byte("PK\x03\x04 other bytes")), http.StatusConflict, "maven_file_exists")
	status(t, e.put(e.tokA, dir+"2.0/promo-2.0.jar", files[dir+"2.0/promo-2.0.jar"]), http.StatusCreated, "")
}
