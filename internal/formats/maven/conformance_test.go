package maven

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/version"
)

// conformance is the fixture of the kit over the local class (R-MVN-001, R-MVN-002): a deploy goes through the PUT route into the
// in-memory twin of the data port, and a file is read back through the GET route with its checksum files (R-MVN-012); the documents,
// the view and the checks of the remote and the virtual class are skipped until their packages join.
func conformance() formattest.Fixture {
	const lib = "org.acme:lib"
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	held := release("org.acme", "lib", "1.0")
	jar := "org/acme/lib/1.0/lib-1.0.jar"
	pom := "org/acme/lib/1.0/lib-1.0.pom"
	build := "org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-7.jar"
	versions := []string{"0.9", "1.0-beta-2", "1.0-rc1", "1.0", "1.0.1", "4.3-SNAPSHOT"}
	return formattest.Fixture{
		Host: hostOptions,
		// A deploy matches every clean path and answers one outside the layout with 400 invalid_path (Q-MVN-3); what no method matches
		// is a path that is not clean.
		Rejects: []string{
			"org//lib/1.0/lib-1.0.jar", "org/acme%2Flib/1.0/lib-1.0.jar", "org/acme/lib/1.0/lib-1.0.jar%", "org/acme/lib/1.0/%ZZ.jar",
		},
		Paths: []formattest.PathCase{
			{Path: jar, Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0"}},
			{Path: pom, Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0"}},
			{Path: "org/acme/lib/1.0/lib-1.0-sources.jar", Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0"}},
			{Path: "org/acme/lib/1.0/lib-1.0.jar.asc", Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0"}},
			{Path: build, Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "4.3-SNAPSHOT"}},
			{Path: "org/acme/lib/4.3-SNAPSHOT/lib-4.3-SNAPSHOT.jar", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib, Version: "4.3-SNAPSHOT"}},
			{Path: "org/acme/lib/maven-metadata.xml", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib}},
			{Path: "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: lib, Version: "4.3-SNAPSHOT"}},
			{Path: "archetype-catalog.xml", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "org/acme/lib/1.0/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{lib}},
			{Spellings: []string{"com.example.tools:http-client"}},
			{Spellings: []string{"org.apache.maven:Maven_Core"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "org.acme:tool", Seed: release("org.acme", "tool", "1.0")},
		Inspect:      formattest.InspectXML(pom),
		Content: []formattest.ContentCase{
			{Name: "a release's JAR", Path: jar, Seed: held},
			{Name: "a release's POM, HEAD", Method: http.MethodHead, Path: pom, Seed: held},
			{Name: "a file the repository does not hold", Path: "org/acme/lib/9.0/lib-9.0.jar", Seed: held, Status: http.StatusNotFound},
			{Name: "an artifact's document", Path: "org/acme/lib/maven-metadata.xml", Seed: held, Status: http.StatusNotFound},
		},
		NoContent: map[string]string{
			routeDocumentGet: "the documents are computed from the rows by R-MVN-010 and the base-version name read by R-MVN-008 (package MVN-3); until then every read answers 404",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version's JAR (OnCommit)", Package: lib, Do: do(deployed(jar, jarOf("1.0")))},
			{Name: "a version's POM after its JAR (OnCommit)", Package: lib, Seed: deployed(jar, jarOf("1.0")), Do: do(deployed(pom, pomOf("org.acme", "lib", "1.0")))},
			{Name: "a second version (OnCommit)", Package: lib, Seed: held, Do: do(release("org.acme", "lib", "1.1"))},
			{Name: "a snapshot build (OnCommit)", Package: lib, Do: do(deployed(build, jarOf("build 7")))},
		},
		NoRevision: map[string]string{
			"OnItemsRemoved": "the removal of a file, a build or a version and its tombstone are R-MVN-013's (package MVN-3), not built yet",
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: lib,
			Prereleases:    []string{"1.0-beta-2", "1.0-rc1", "4.3-SNAPSHOT"},
			NoVersionLine:  "the version line of the cleanup rules is R-MVN-004's VersionLiner, not built yet (package MVN-7)",
			NoDependencies: "a POM's dependencies are not read for the screens yet (R-MVN-023, package MVN-7)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					p := folderOf("org.acme", "lib", v) + "/lib-" + v + ".jar"
					if version.IsSnapshot(v) {
						p = folderOf("org.acme", "lib", v) + "/lib-4.3-20261213.101500-1.jar"
					}
					if err := deployed(p, jarOf(v))(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Sidecars: []formattest.SidecarCase{
			{Name: "a release's JAR", Seed: held, Request: jar, File: jar},
			{Name: "a snapshot build's JAR", Seed: deployed(build, jarOf("build 7")), Request: build, File: build},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-MVN-014 (package MVN-4)",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-MVN-016 (package MVN-6)",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a POM's description is shown as the version's facts (R-MVN-001)",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of Maven and Gradle are R-MVN-020's (package MVN-10)",
		},
	}
}

// TestR_MVN_001_Conformance runs the conformance kit over the format (R-MVN-001, R-ARCH-010): the routes and their examples, the error
// shape, the crafted POMs of check 6, the package rows of a deploy (check 10), the checksum files of a stored file (check 26).
// Milliseconds; files of a few hundred bytes.
func TestR_MVN_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
