//go:build integration

package mavenlocal

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // Maven's checksum files are SHA-1 and MD5; nothing here relies on them for security
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
)

// sha1Hex is the text of a file's .sha1 as Maven writes it.
func sha1Hex(b []byte) []byte {
	s := sha1.Sum(b) //nolint:gosec // see the import
	return []byte(hex.EncodeToString(s[:]))
}

// TestR_MVN_002_ALocalRepositoryOnOneInstallation runs the area's cases on one installation, so that each adds its requests and not a
// stack's start (about 3 s): the deploy, the documents of two snapshot builds, a removal, the facts the platform reads of a version,
// what an endpoint with exposure rules serves, the sweep of superseded snapshot builds, and a copy and a move into another local
// repository.
func TestR_MVN_002_ALocalRepositoryOnOneInstallation(t *testing.T) {
	e := newEnv(t)
	t.Run("R-MVN-006 R-MVN-012 R-MVN-018 a deploy by one PUT per file", func(t *testing.T) { deployByOnePUTPerFile(t, e) })
	t.Run("R-MVN-008 R-MVN-010 R-MVN-012 the documents of two snapshot builds", func(t *testing.T) { documentsOfTwoBuilds(t, e) })
	t.Run("R-MVN-011 R-MVN-013 a removal and its tombstone", func(t *testing.T) { aRemoval(t, e) })
	t.Run("R-MVN-021 R-MVN-023 a version's facts reach the platform", func(t *testing.T) { aVersionsFactsReachThePlatform(t, e) })
	t.Run("R-MVN-024 an endpoint serves only what its rule admits", func(t *testing.T) { anEndpointServesOnlyWhatItsRuleAdmits(t, e) })
	t.Run("R-MVN-009 superseded snapshot builds are swept where the repository turns it on", func(t *testing.T) { supersededBuildsAreSwept(t, e) })
	t.Run("R-MVN-025 a copy and a move into another local repository", func(t *testing.T) { aCopyAndAMove(t, e) })
}

// deployByOnePUTPerFile: an anonymous read of a private repository is challenged with Basic and a reader's deploy refused; a release's
// JAR, POM, checksum files and the client's maven-metadata.xml are taken as mvn deploy sends them, and the JAR and its .sha1 read back;
// the same bytes again answer 200 and other bytes 409 maven_file_exists; a path outside the layout answers 400 invalid_path, through
// /files/ a checksum file too; a checksum file before its file waits for it and refuses other bytes with 409 checksum_mismatch, one after
// its file refuses another digest. About twenty requests of files below 300 bytes.
func deployByOnePUTPerFile(t *testing.T, e *env) {
	const dir = "org/acme/lib/1.0/"
	jar := []byte("PK\x03\x04 the classes of org.acme:lib:1.0")

	t.Run("an anonymous read is challenged, a reader's deploy refused", func(t *testing.T) {
		a := e.get("", dir+"lib-1.0.jar")
		status(t, a, http.StatusUnauthorized, "")
		if got := a.Header.Get("WWW-Authenticate"); !strings.HasPrefix(got, "Basic ") {
			t.Fatalf("the challenge is %q", got)
		}
		status(t, e.put(e.tokC, dir+"lib-1.0.jar", jar), http.StatusForbidden, "")
	})

	t.Run("a release is deployed as mvn deploy sends it", func(t *testing.T) {
		status(t, e.put(e.tokA, dir+"lib-1.0.jar", jar), http.StatusCreated, "")
		status(t, e.put(e.tokA, dir+"lib-1.0.jar.sha1", sha1Hex(jar)), http.StatusCreated, "")
		status(t, e.put(e.tokA, dir+"lib-1.0.pom", pom("1.0")), http.StatusCreated, "")
		status(t, e.put(e.tokA, dir+"lib-1.0.pom.sha1", sha1Hex(pom("1.0"))), http.StatusCreated, "")
		doc := []byte("<metadata><groupId>org.acme</groupId><artifactId>lib</artifactId></metadata>")
		status(t, e.put(e.tokA, "org/acme/lib/maven-metadata.xml", doc), http.StatusCreated, "")
		status(t, e.put(e.tokA, "org/acme/lib/maven-metadata.xml.sha1", sha1Hex(doc)), http.StatusCreated, "")
		if a := e.get(e.tokC, dir+"lib-1.0.jar"); a.Status != http.StatusOK || !bytes.Equal(a.Body, jar) {
			t.Fatalf("the JAR: %d %q", a.Status, a.Body)
		}
		if a := e.get(e.tokC, dir+"lib-1.0.jar.sha1"); a.Status != http.StatusOK || !bytes.Equal(a.Body, sha1Hex(jar)) {
			t.Fatalf("the JAR's .sha1: %d %q", a.Status, a.Body)
		}
		n := e.st.Number(`SELECT count(*) FROM maven_files f JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1`, repo)
		v := e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = $1 AND p.name = 'org.acme:lib' AND pv.trashed_at IS NULL`, repo)
		if n != 2 || v != 1 {
			t.Fatalf("%d file rows and %d versions, want 2 and 1: the client's document and the checksum files are no files", n, v)
		}
	})

	t.Run("a file is stored once", func(t *testing.T) {
		status(t, e.put(e.tokA, dir+"lib-1.0.jar", jar), http.StatusOK, "")
		status(t, e.put(e.tokA, dir+"lib-1.0.jar", []byte("other classes")), http.StatusConflict, "maven_file_exists")
	})

	t.Run("a path outside the layout is refused", func(t *testing.T) {
		status(t, e.put(e.tokA, "archetype-catalog.xml", []byte("<archetype-catalog/>")), http.StatusBadRequest, "invalid_path")
		a := e.send(http.MethodPut, files+dir+"lib-1.0.pom.md5", e.tokA, []byte("0123456789abcdef0123456789abcdef"))
		if a.Status != http.StatusBadRequest || !strings.Contains(string(a.Body), "invalid_path") {
			t.Fatalf("a checksum file through /files/: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a checksum file before its file waits for it", func(t *testing.T) {
		sources := []byte("PK\x03\x04 the sources of org.acme:lib:1.0")
		status(t, e.put(e.tokA, dir+"lib-1.0-sources.jar.sha1", sha1Hex(sources)), http.StatusAccepted, "")
		status(t, e.put(e.tokA, dir+"lib-1.0-sources.jar", []byte("other sources")), http.StatusConflict, "checksum_mismatch")
		status(t, e.put(e.tokA, dir+"lib-1.0-sources.jar", sources), http.StatusCreated, "")
	})

	t.Run("a checksum file after its file is checked against it", func(t *testing.T) {
		status(t, e.put(e.tokA, dir+"lib-1.0.jar.sha1", sha1Hex([]byte("other classes"))), http.StatusConflict, "checksum_mismatch")
	})
}
