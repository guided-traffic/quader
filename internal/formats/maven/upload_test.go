package maven

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // a client's checksum file, as Maven writes it
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

func newHost() *formattest.Host { return newHostOf(hostOptions()) }

// mustPut sends PUT of body to p and holds the answer to status and, for a refusal, to the code its one line of text starts with.
func mustPut(t *testing.T, h *formattest.Host, p string, body []byte, status int, code string) {
	t.Helper()
	r, err := put(h, p, body)
	if err != nil {
		t.Fatalf("PUT %s: %v", p, err)
	}
	if r.Code != status || (code != "" && !strings.HasPrefix(r.Body.String(), code+": ")) {
		t.Fatalf("PUT %s = %d %q, want %d %s", p, r.Code, r.Body.String(), status, code)
	}
}

// stored reports whether the repository holds an item at p.
func stored(t *testing.T, h *formattest.Host, p string) bool {
	t.Helper()
	_, found, err := h.Items().Stat(context.Background(), h.Ref(), formats.Path{Path: p})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// versionRow is the live version v of org.acme:lib.
func versionRow(t *testing.T, h *formattest.Host, v string) formats.VersionRow {
	t.Helper()
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), "org.acme:lib")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range vs {
		if r.Version == v {
			return r
		}
	}
	t.Fatalf("org.acme:lib holds no version %s among %d", v, len(vs))
	return formats.VersionRow{}
}

// TestR_MVN_006_ARemovedFilesPathTakesItsOwnBytesAlone: a path whose file is gone and whose row is the tombstone of its bytes refuses
// other bytes with 409 maven_file_exists and takes the same bytes again (Q-MVN-6, R-MVN-013). Milliseconds; files of a few dozen bytes.
func TestR_MVN_006_ARemovedFilesPathTakesItsOwnBytesAlone(t *testing.T) {
	const p = "org/acme/lib/1.0/lib-1.0.jar"
	h := newHost()
	held := jarOf("1.0")
	twinOf(h).files[at(p)] = rows.File{RepoID: 1, Path: p, GroupID: "org.acme", ArtifactID: "lib", Version: "1.0", Extension: "jar", SHA256: sha256.Sum256(held), Removed: true}
	mustPut(t, h, p, jarOf("other"), http.StatusConflict, "maven_file_exists")
	mustPut(t, h, p, held, http.StatusCreated, "")
	if !stored(t, h, p) {
		t.Fatal("the same bytes were not stored at the tombstone's path")
	}
}

// TestR_MVN_006_AClientsMetadataIsTakenAndNothingIsStored: a maven-metadata.xml at the artifact's and the snapshot's level and its
// checksum file answer 201 and store nothing (Q-MVN-9); one larger than 4 MiB is 413. Milliseconds; bodies of bytes, one of 4 MiB.
func TestR_MVN_006_AClientsMetadataIsTakenAndNothingIsStored(t *testing.T) {
	h := newHost()
	doc := []byte("<metadata><groupId>org.acme</groupId><artifactId>lib</artifactId></metadata>")
	for _, p := range []string{
		"org/acme/lib/maven-metadata.xml", "org/acme/lib/maven-metadata.xml.sha1", "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml",
		"org/acme/maven-metadata.xml.md5",
	} {
		mustPut(t, h, p, doc, http.StatusCreated, "")
		if stored(t, h, p) {
			t.Fatalf("%s was stored", p)
		}
	}
	mustPut(t, h, "org/acme/lib/maven-metadata.xml", make([]byte, maxDocumentBytes+1), http.StatusRequestEntityTooLarge, "payload_too_large")
}

// TestR_MVN_006_APathOutsideTheLayoutIsRefused: a deploy of a path that is no file of the Maven 2 layout answers 400 invalid_path, of a
// version folder that is no version 400 invalid_version (Q-MVN-3, R-MVN-004). Milliseconds; bytes.
func TestR_MVN_006_APathOutsideTheLayoutIsRefused(t *testing.T) {
	h := newHost()
	for _, p := range []string{".index/nexus-maven-repository-index.gz", "org/acme/lib/1.0/other-1.0.jar", "lib-1.0.jar"} {
		mustPut(t, h, p, jarOf(p), http.StatusBadRequest, "invalid_path")
	}
	mustPut(t, h, "org/acme/lib/1.0./lib-1.0..jar", jarOf("x"), http.StatusBadRequest, "invalid_version")
}

// TestR_MVN_4900_AnUploadedCatalogueIsRefusedWithTheReason: a PUT of the root's archetype-catalog.xml and of its checksum files, on the
// format's route and through /files/, answers 400 invalid_path with the sentence that the catalogue is computed, and stores nothing.
// Milliseconds; bytes.
func TestR_MVN_4900_AnUploadedCatalogueIsRefusedWithTheReason(t *testing.T) {
	const sentence = "A repository's archetype-catalog.xml is computed from the archetypes it holds and cannot be uploaded. " +
		"Deploy the archetype; the catalogue then lists it."
	h := newHost()
	for _, p := range []string{"archetype-catalog.xml", "archetype-catalog.xml.sha1", "archetype-catalog.xml.sha512"} {
		r, err := put(h, p, []byte("<archetype-catalog/>"))
		if err != nil {
			t.Fatal(err)
		}
		if want := "invalid_path: " + sentence; r.Code != http.StatusBadRequest || r.Body.String() != want {
			t.Errorf("PUT %s: %d %q, want 400 %q", p, r.Code, r.Body, want)
		}
		rq, err := h.NewRequest(context.Background(), http.MethodPut, p, strings.NewReader("<archetype-catalog/>"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := New().RawDeploy(context.Background(), rq, formats.Digests{}); err == nil || !strings.Contains(err.Error(), "invalid_path: "+sentence) {
			t.Errorf("a deploy of %s through /files/: %v", p, err)
		}
		if stored(t, h, p) {
			t.Errorf("%s was stored", p)
		}
	}
}

// TestR_MVN_003_ANameOver1024BytesIsRefusedWithTheReasonFirst: a deploy of a file and of the client's document of a groupId:artifactId
// of 1,025 bytes answers 400 invalid_path with the bound and not the path, and the name rule takes 1,024 bytes and no more, so no
// pattern, address or claim names what the layout does not store. Milliseconds; bytes.
func TestR_MVN_003_ANameOver1024BytesIsRefusedWithTheReasonFirst(t *testing.T) {
	h := newHost()
	group := "org" + strings.Repeat("."+strings.Repeat("g", 203), 5) // 1,023 bytes
	dir := strings.ReplaceAll(group, ".", "/") + "/a/"
	for _, p := range []string{dir + "1.0/a-1.0.jar", dir + "maven-metadata.xml"} {
		r, err := put(h, p, jarOf("x"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(r.Body.String()); r.Code != http.StatusBadRequest ||
			got != "invalid_path: The package name groupId:artifactId is longer than 1024 bytes." {
			t.Errorf("a name of 1025 bytes: %d %q", r.Code, got)
		}
	}
	if _, ok := (names{}).Normalize(group + ":a"); ok {
		t.Error("a name of 1025 bytes is a name of the format")
	}
	if _, ok := (names{}).Normalize(group[:1022] + ":a"); !ok {
		t.Error("a name of 1024 bytes is no name of the format")
	}
}

// TestR_MVN_029_ALocalRefusesAnSbtPluginsLegacyName: a local answers a deploy of an sbt plugin's file by its legacy name, and of its
// checksum file, 400 invalid_path and stores nothing; a read of it is 404; the Maven-valid name in the same folder is stored (Q-MVN-58).
// Milliseconds; bytes.
func TestR_MVN_029_ALocalRefusesAnSbtPluginsLegacyName(t *testing.T) {
	const legacy, valid = "org/acme/sbt-kit_2.12_1.0/1.0/sbt-kit-1.0.jar", "org/acme/sbt-kit_2.12_1.0/1.0/sbt-kit_2.12_1.0-1.0.jar"
	h := newHost()
	mustPut(t, h, legacy, jarOf("legacy"), http.StatusBadRequest, "invalid_path")
	mustPut(t, h, legacy+".sha1", sha1Of(jarOf("legacy")), http.StatusBadRequest, "invalid_path")
	if stored(t, h, legacy) {
		t.Fatal("the legacy name was stored")
	}
	if r, err := get(h, legacy); err != nil || r.Code != http.StatusNotFound {
		t.Errorf("GET of the legacy name: %v %v, want 404", r, err)
	}
	mustPut(t, h, valid, jarOf("valid"), http.StatusCreated, "")
}

// TestR_MVN_007_APOMNamesItsPathsCoordinates: a POM whose coordinates, its parent's applied, differ from its path's answers 409
// pom_coordinates; one that names them through its parent and a property is stored; one that does not parse, and one that gives an
// element of its identity twice (Q-MVN-28), answer 400 invalid_pom. The version keeps the stored POM's facts. Milliseconds; POMs of a few
// hundred bytes.
func TestR_MVN_007_APOMNamesItsPathsCoordinates(t *testing.T) {
	const p = "org/acme/lib/1.0/lib-1.0.pom"
	h := newHost()
	mustPut(t, h, p, pomOf("org.acme", "lib", "1.1"), http.StatusConflict, "pom_coordinates")
	mustPut(t, h, p, []byte("not a POM"), http.StatusBadRequest, "invalid_pom")
	twice := strings.Replace(string(pomOf("org.acme", "lib", "1.0")), "<name>", "<groupId>org.other</groupId><name>", 1)
	mustPut(t, h, p, []byte(twice), http.StatusBadRequest, "invalid_pom")
	inherited := []byte(`<project><modelVersion>4.0.0</modelVersion>
  <parent><groupId>org.acme</groupId><artifactId>parent</artifactId><version>1.0</version></parent>
  <artifactId>lib</artifactId><packaging>pom</packaging><description>${project.artifactId} of ${project.groupId}</description>
</project>`)
	mustPut(t, h, p, inherited, http.StatusCreated, "")
	var fx facts
	if err := json.Unmarshal(versionRow(t, h, "1.0").Attributes, &fx); err != nil {
		t.Fatal(err)
	}
	if fx.Packaging != "pom" || fx.Parent == nil || fx.Parent.ArtifactID != "parent" {
		t.Fatalf("the version's facts are %+v", fx)
	}
}

// TestR_MVN_008_ASnapshotIsDeployedUnderItsBuildsStamp: two builds a client stamped are two rows below one version, and the version's
// lead is the newest build's POM whichever arrives last (R-MVN-008). A base-version name is stamped by Quader (stamp_test.go).
// Milliseconds; files of a few hundred bytes.
func TestR_MVN_008_ASnapshotIsDeployedUnderItsBuildsStamp(t *testing.T) {
	const dir = "org/acme/lib/4.3-SNAPSHOT/"
	h := newHost()
	mustPut(t, h, dir+"lib-4.3-20261213.101500-8.jar", jarOf("8"), http.StatusCreated, "")
	mustPut(t, h, dir+"lib-4.3-20261213.101500-8.pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"), http.StatusCreated, "")
	mustPut(t, h, dir+"lib-4.3-20261212.090000-7.pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"), http.StatusCreated, "")
	if got := buildOf(versionRow(t, h, "4.3-SNAPSHOT").Attributes); got != 8 {
		t.Fatalf("the version's facts are build %d's, want build 8's", got)
	}
	if n := len(twinOf(h).builds); n != 2 {
		t.Fatalf("%d builds recorded, want 2", n)
	}
	if f := twinOf(h).files[at(dir+"lib-4.3-20261212.090000-7.pom")]; f.BuildNumber != 7 || f.BuildTime.IsZero() {
		t.Fatalf("the build's file row is %+v", f)
	}
}

// TestR_MVN_005_AVersionPolicyRefusesTheOtherKind: a repository that takes releases only refuses a snapshot build's file and its
// checksum file with 400 version_policy and takes a release; one that takes snapshots only refuses the release (R-MVN-005). Milliseconds;
// bytes.
func TestR_MVN_005_AVersionPolicyRefusesTheOtherKind(t *testing.T) {
	const build = "org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-7.jar"
	const rel = "org/acme/lib/1.0/lib-1.0.jar"
	h := newHost()
	h.Repo().Config = json.RawMessage(`{"maven":{"versionPolicy":"releases"}}`)
	mustPut(t, h, build, jarOf("7"), http.StatusBadRequest, "version_policy")
	mustPut(t, h, build+".sha1", []byte(strings.Repeat("0", 40)), http.StatusBadRequest, "version_policy")
	mustPut(t, h, rel, jarOf("1.0"), http.StatusCreated, "")
	h = newHost()
	h.Repo().Config = json.RawMessage(`{"maven":{"versionPolicy":"snapshots"}}`)
	mustPut(t, h, rel, jarOf("1.0"), http.StatusBadRequest, "version_policy")
	mustPut(t, h, build, jarOf("7"), http.StatusCreated, "")
}

// TestR_MVN_019_GradlesModuleFileIsAVersionFile: Gradle's publication, its .module beside the POM and the JAR, is stored as a file of its
// version, its own row's extension `module`, and read back with its bytes as JSON (R-MVN-019, H-3424). Milliseconds; files of bytes.
func TestR_MVN_019_GradlesModuleFileIsAVersionFile(t *testing.T) {
	const dir = "org/acme/lib/1.0/"
	module := []byte(`{"formatVersion":"1.1","component":{"group":"org.acme","module":"lib","version":"1.0"}}`)
	h := newHost()
	mustPut(t, h, dir+"lib-1.0.jar", jarOf("1.0"), http.StatusCreated, "")
	mustPut(t, h, dir+"lib-1.0.module", module, http.StatusCreated, "")
	mustPut(t, h, dir+"lib-1.0.pom", pomOf("org.acme", "lib", "1.0"), http.StatusCreated, "")
	if f := twinOf(h).files[at(dir+"lib-1.0.module")]; f.Extension != "module" || f.Version != "1.0" {
		t.Fatalf("the .module's row is %+v", f)
	}
	r, err := get(h, dir+"lib-1.0.module")
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusOK || r.Body.String() != string(module) || !strings.HasPrefix(r.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("GET the .module = %d %q (%s)", r.Code, r.Body.String(), r.Header().Get("Content-Type"))
	}
}

// TestR_MVN_006_ADeployThroughFilesTakesWhatTheMavenRouteTakes: through /files/ a JAR is stored; its .sha1 after it is declared for it
// and answered as the checksum file of the JAR, one before its file waits; a maven-metadata.xml and its .sha1 are taken and discarded,
// so a whole ~/.m2 folder uploads; a folder is 400 (R-MVN-006, R-MVN-012, Q-MVN-52). Unit over the twin; bodies of a few dozen bytes;
// milliseconds.
func TestR_MVN_006_ADeployThroughFilesTakesWhatTheMavenRouteTakes(t *testing.T) {
	h, f := newHost(), New()
	deploy := func(p string, folder bool, body []byte) (formats.Deployed, error) {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), http.MethodPut, p, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		rq.Path.Folder = folder
		rq.ContentLength = int64(len(body))
		return f.RawDeploy(context.Background(), rq, formats.Digests{})
	}
	const dir = "org/acme/lib/1.0/"
	jar, sources := jarOf("org.acme:lib:1.0"), jarOf("org.acme:lib:1.0 sources")
	if d, err := deploy(dir+"lib-1.0.jar", false, jar); err != nil || d.Path != dir+"lib-1.0.jar" || !d.Created || d.Checksum != nil || d.Discarded {
		t.Fatalf("the JAR: %+v %v", d, err)
	}
	sum := sha1.Sum(jar) //nolint:gosec // a client's checksum file
	d, err := deploy(dir+"lib-1.0.jar.sha1", false, []byte(hex.EncodeToString(sum[:])))
	if err != nil || d.Path != dir+"lib-1.0.jar" || d.Checksum == nil || d.Checksum.Algorithm != "sha1" || d.Checksum.Pending {
		t.Fatalf("the JAR's .sha1 after it: %+v %v", d, err)
	}
	sum = sha1.Sum(sources) //nolint:gosec // as above
	d, err = deploy(dir+"lib-1.0-sources.jar.sha1", false, []byte(hex.EncodeToString(sum[:])))
	if err != nil || d.Path != dir+"lib-1.0-sources.jar" || d.Checksum == nil || !d.Checksum.Pending {
		t.Fatalf("a .sha1 before its file: %+v %v", d, err)
	}
	for _, p := range []string{"org/acme/lib/maven-metadata.xml", "org/acme/lib/maven-metadata.xml.sha1"} {
		if d, err := deploy(p, false, []byte("<metadata/>")); err != nil || !d.Discarded || d.Checksum != nil || stored(t, h, p) {
			t.Fatalf("%s: %+v %v, want taken and discarded", p, d, err)
		}
	}
	if _, err := deploy("org/acme/lib", true, nil); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("a folder: %v, want 400", err)
	}
}
