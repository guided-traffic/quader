//go:build integration

package mavenlocal

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // Maven's checksum files are SHA-1 and MD5; nothing here relies on them for security
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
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
// what an endpoint with exposure rules serves, the sweep of superseded snapshot builds, a copy and a move into another local
// repository, sbt 1's base-version publishes stamped as builds, and names of up to 1,024 bytes.
func TestR_MVN_002_ALocalRepositoryOnOneInstallation(t *testing.T) {
	e := newEnv(t)
	t.Run("R-MVN-006 R-MVN-012 R-MVN-018 a deploy by one PUT per file", func(t *testing.T) { deployByOnePUTPerFile(t, e) })
	t.Run("R-STOR-009 R-MVN-006 matrix parameters and a deploy through /files/", func(t *testing.T) {
		e := e.at(t)
		matrixParametersAndFiles(t, e)
	})
	t.Run("R-MVN-008 R-MVN-010 R-MVN-012 the documents of two snapshot builds", func(t *testing.T) {
		e := e.at(t)
		documentsOfTwoBuilds(t, e)
	})
	t.Run("R-MVN-011 R-MVN-013 a removal and its tombstone", func(t *testing.T) {
		e := e.at(t)
		aRemoval(t, e)
	})
	t.Run("R-MVN-021 R-MVN-023 a version's facts reach the platform", func(t *testing.T) {
		e := e.at(t)
		aVersionsFactsReachThePlatform(t, e)
	})
	t.Run("R-MVN-024 an endpoint serves only what its rule admits", func(t *testing.T) {
		e := e.at(t)
		anEndpointServesOnlyWhatItsRuleAdmits(t, e)
	})
	t.Run("R-MVN-009 superseded snapshot builds are swept where the repository turns it on", func(t *testing.T) {
		e := e.at(t)
		supersededBuildsAreSwept(t, e)
	})
	t.Run("R-MVN-009 a changed retention holds for the next removal", func(t *testing.T) {
		e := e.at(t)
		aChangedRetentionHoldsForTheNextRemoval(t, e)
	})
	t.Run("R-MVN-025 a copy and a move into another local repository", func(t *testing.T) {
		e := e.at(t)
		aCopyAndAMove(t, e)
	})
	t.Run("R-MVN-028 sbt 1's base-version publishes are builds Quader stamps", func(t *testing.T) {
		e := e.at(t)
		sbtPublishesAreStamped(t, e)
	})
	t.Run("R-MVN-4900 the archetype catalogue", func(t *testing.T) {
		e := e.at(t)
		theArchetypeCatalogue(t, e)
	})
	t.Run("R-MVN-003 R-REPO-023 a package of a long name is stored and claimed like any other", func(t *testing.T) {
		e := e.at(t)
		longNames(t, e)
	})
	t.Run("R-STOR-018 a removal for good holds the package before the version", func(t *testing.T) {
		e := e.at(t)
		aPermanentRemovalHoldsThePackageFirst(t, e)
	})
}

// deployByOnePUTPerFile: an anonymous read of a private repository is challenged with Basic and a reader's deploy refused; a release's
// JAR, POM, checksum files and the client's maven-metadata.xml are taken as mvn deploy sends them, and the JAR and its .sha1 read back;
// the same bytes again answer 200 and other bytes 409 maven_file_exists; a path outside the layout answers 400 invalid_path; a checksum file before its file waits for it and refuses other bytes with 409 checksum_mismatch, one after
// its file refuses another digest. About twenty requests of files below 300 bytes.
func deployByOnePUTPerFile(t *testing.T, e *env) {
	const dir = "org/acme/lib/1.0/"
	jar := []byte("PK\x03\x04 the classes of org.acme:lib:1.0")

	t.Run("an anonymous read is challenged, a reader's deploy refused", func(t *testing.T) {
		e := e.at(t)
		a := e.get("", dir+"lib-1.0.jar")
		status(t, a, http.StatusUnauthorized, "")
		if got := a.Header.Get("WWW-Authenticate"); !strings.HasPrefix(got, "Basic ") {
			t.Fatalf("the challenge is %q", got)
		}
		status(t, e.put(e.tokC, dir+"lib-1.0.jar", jar), http.StatusForbidden, "")
	})

	t.Run("a release is deployed as mvn deploy sends it", func(t *testing.T) {
		e := e.at(t)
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
		e := e.at(t)
		status(t, e.put(e.tokA, dir+"lib-1.0.jar", jar), http.StatusOK, "")
		status(t, e.put(e.tokA, dir+"lib-1.0.jar", []byte("other classes")), http.StatusConflict, "maven_file_exists")
	})

	t.Run("a path outside the layout is refused", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put(e.tokA, "archetype-catalog.xml", []byte("<archetype-catalog/>")), http.StatusBadRequest, "invalid_path")
	})

	t.Run("a checksum file before its file waits for it", func(t *testing.T) {
		e := e.at(t)
		sources := []byte("PK\x03\x04 the sources of org.acme:lib:1.0")
		status(t, e.put(e.tokA, dir+"lib-1.0-sources.jar.sha1", sha1Hex(sources)), http.StatusAccepted, "")
		status(t, e.put(e.tokA, dir+"lib-1.0-sources.jar", []byte("other sources")), http.StatusConflict, "checksum_mismatch")
		status(t, e.put(e.tokA, dir+"lib-1.0-sources.jar", sources), http.StatusCreated, "")
	})

	t.Run("a checksum file after its file is checked against it", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put(e.tokA, dir+"lib-1.0.jar.sha1", sha1Hex([]byte("other classes"))), http.StatusConflict, "checksum_mismatch")
	})
}

// matrixParametersAndFiles: matrix parameters after the repository key of Maven's own address are properties of the file a PUT stores,
// and a read of such an address is served without them, the artifact's document included (R-STOR-009, Q-MVN-51); a malformed one
// refuses the PUT with 400. Through /files/ a POM with matrix parameters is the format's deploy with its properties, a checksum file is
// answered as R-STOR-010's (201 after its file, 409 checksum_mismatch for another digest, 202 before its file) and a maven-metadata.xml
// with its checksum file 201 without a body (Q-MVN-52). Twelve requests of files below 300 bytes.
func matrixParametersAndFiles(t *testing.T, e *env) {
	const dir = "org/acme/props/1.0/"
	jar := []byte("PK\x03\x04 the classes of org.acme:props:1.0")
	pomBytes := pomOf("props", "1.0", "jar")
	matrix := "/api/maven/" + project + "/" + repo + ";build.number=17;targets=linux,darwin/"
	props := func(p string) map[string][]string {
		t.Helper()
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/properties?path="+p, e.tokC, nil)
		var v struct{ Properties map[string][]string }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &v) != nil {
			t.Fatalf("the properties of %s: %d %s", p, a.Status, a.Body)
		}
		return v.Properties
	}

	t.Run("on Maven's address a PUT takes them and a read ignores them", func(t *testing.T) {
		e := e.at(t)
		status(t, e.send(http.MethodPut, matrix+dir+"props-1.0.jar", e.tokA, jar), http.StatusCreated, "")
		if got := props(dir + "props-1.0.jar"); !reflect.DeepEqual(got["build.number"], []string{"17"}) ||
			!reflect.DeepEqual(got["targets"], []string{"darwin", "linux"}) {
			t.Errorf("the JAR's properties: %v", got)
		}
		if a := e.send(http.MethodGet, matrix+dir+"props-1.0.jar", e.tokC, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, jar) {
			t.Errorf("a read with matrix parameters: %d %q", a.Status, a.Body)
		}
		status(t, e.send(http.MethodPut, "/api/maven/"+project+"/"+repo+";build.number/"+dir+"props-1.0.pom", e.tokA, pomBytes),
			http.StatusBadRequest, "")
	})

	t.Run("through /files/ a POM with matrix parameters, its checksum files and the client's document", func(t *testing.T) {
		e := e.at(t)
		a := e.send(http.MethodPut, "/files/"+project+"/"+repo+";stage=qa/"+dir+"props-1.0.pom", e.tokA, pomBytes)
		status(t, a, http.StatusCreated, "")
		if got := props(dir + "props-1.0.pom"); !reflect.DeepEqual(got["stage"], []string{"qa"}) {
			t.Errorf("the POM's properties: %v", got)
		}
		if a := e.send(http.MethodGet, matrix+"org/acme/props/maven-metadata.xml", e.tokC, nil); a.Status != http.StatusOK ||
			!strings.Contains(string(a.Body), "<version>1.0</version>") {
			t.Errorf("the artifact's document read with matrix parameters: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodPut, files+dir+"props-1.0.pom.sha1", e.tokA, sha1Hex(pomBytes)); a.Status != http.StatusCreated ||
			!strings.Contains(string(a.Body), "props-1.0.pom") {
			t.Errorf("the POM's .sha1: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodPut, files+dir+"props-1.0.pom.md5", e.tokA, []byte("0123456789abcdef0123456789abcdef")); a.Status != http.StatusConflict ||
			!strings.Contains(string(a.Body), "checksum_mismatch") {
			t.Errorf("another digest: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodPut, files+dir+"props-1.0-sources.jar.sha1", e.tokA, sha1Hex([]byte("sources"))); a.Status != http.StatusAccepted {
			t.Errorf("a checksum file before its file: %d %s", a.Status, a.Body)
		}
		doc := []byte("<metadata><groupId>org.acme</groupId><artifactId>props</artifactId></metadata>")
		for p, body := range map[string][]byte{"maven-metadata.xml": doc, "maven-metadata.xml.sha1": sha1Hex(doc)} {
			if a := e.send(http.MethodPut, files+"org/acme/props/"+p, e.tokA, body); a.Status != http.StatusCreated || len(a.Body) != 0 ||
				a.Header.Get("Location") != "" {
				t.Errorf("%s: %d %q, Location %q", p, a.Status, a.Body, a.Header.Get("Location"))
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM maven_files f JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1 AND f.path LIKE 'org/acme/props/%'`, repo); n != 2 {
			t.Errorf("%d file rows of org.acme:props, want the JAR and the POM", n)
		}
	})
}
