package maven

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// conformance is the fixture of the kit over the local class (R-MVN-001, R-MVN-002): a deploy goes through the PUT route into the
// in-memory twin of the data port, a file is read back through the GET route with its checksum files (R-MVN-012), the documents and a
// base-version name are computed from the twin's rows (R-MVN-008, R-MVN-010), a removal and a restore run the storage hooks (R-MVN-013)
// and an `.asc` is a signature of its file (R-MVN-022); an artifact's document merges its members' versions (R-MVN-016, mergeFixture of
// virtual_test.go).
func conformance(t testing.TB) formattest.Fixture {
	const lib = "org.acme:lib"
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	held := release("org.acme", "lib", "1.0")
	jar := "org/acme/lib/1.0/lib-1.0.jar"
	pom := "org/acme/lib/1.0/lib-1.0.pom"
	build := "org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-7.jar"
	snapshot := func(h *formattest.Host) error {
		if err := deployed(build, jarOf("build 7"))(h); err != nil {
			return err
		}
		return deployed(strings.TrimSuffix(build, ".jar")+".pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"))(h)
	}
	asc := detachSign(t, jarOf("org.acme:lib:1.0"))
	signed := func(h *formattest.Host) error {
		if err := held(h); err != nil {
			return err
		}
		return deployed(jar+".asc", asc)(h)
	}
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error { return h.Remove(ctx, nil, reason, paths...) }
	}
	versions := []string{"0.9", "1.0-beta-2", "1.0-rc1", "1.0", "1.0.1", "4.3-SNAPSHOT"}
	return formattest.Fixture{
		Reread:      rereadFixture(), // check 39
		SmallData:   "the data is the names of one artifact's versions",
		Host:        hostOptions,
		OptionNames: optionNames(),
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
			{Path: "archetype-catalog.xml", Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: "archetype-catalog.xml.sha1", Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: "org/acme/lib/1.0/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{lib}},
			{Spellings: []string{"com.example.tools:http-client"}},
			{Spellings: []string{"org.apache.maven:Maven_Core"}},
		},
		// Check 36: a snapshot's build and a release's signed JAR with its POM; a path takes no other bytes again (Q-MVN-6).
		Again: &formattest.AgainFixture{First: func(h *formattest.Host) error {
			if err := snapshot(h); err != nil {
				return err
			}
			return signed(h)
		}, Second: deployed(jar, jarOf("other bytes"))},
		OtherPackage: &formattest.OtherPackage{Name: "org.acme:tool", Seed: release("org.acme", "tool", "1.0")},
		Inspect:      formattest.InspectXML(pom),
		Content: []formattest.ContentCase{
			{Name: "a release's JAR", Path: jar, Seed: held},
			{Name: "a release's POM, HEAD", Method: http.MethodHead, Path: pom, Seed: held},
			{Name: "a file the repository does not hold", Path: "org/acme/lib/9.0/lib-9.0.jar", Seed: held, Status: http.StatusNotFound},
			{Name: "an artifact's document", Path: "org/acme/lib/maven-metadata.xml", Seed: held},
			{Name: "an artifact's document's .sha1, HEAD", Method: http.MethodHead, Path: "org/acme/lib/maven-metadata.xml.sha1", Seed: held},
			{Name: "a snapshot version's document", Path: "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml", Seed: snapshot},
			{Name: "a snapshot's base-version name", Path: "org/acme/lib/4.3-SNAPSHOT/lib-4.3-SNAPSHOT.jar", Seed: snapshot},
			{Name: "a group's document", Path: "org/acme/maven-metadata.xml", Seed: plugin("org.acme", "acme-maven-plugin", "1.0", "acme")},
			{Name: "the archetype catalogue", Path: "archetype-catalog.xml", Seed: archetypeRelease("org.acme", "lib", "1.0", "A library's archetype")},
			{Name: "the archetype catalogue's .sha1, HEAD", Method: http.MethodHead, Path: "archetype-catalog.xml.sha1", Seed: archetypeRelease("org.acme", "lib", "1.0", "")},
			{Name: "the archetype catalogue of a repository without an archetype", Path: "archetype-catalog.xml", Seed: held, Status: http.StatusNotFound},
			{Name: "the document of an artifact the repository does not hold", Path: "org/acme/none/maven-metadata.xml", Seed: held, Status: http.StatusNotFound},
		},
		NoRevision: map[string]string{
			routeStepPut: "a checksum file is declared on its file and a client's maven-metadata.xml is discarded: neither changes what a document lists",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version's JAR (OnCommit)", Package: lib, Do: do(deployed(jar, jarOf("1.0")))},
			{Name: "a version's POM after its JAR (OnCommit)", Package: lib, Seed: deployed(jar, jarOf("1.0")), Do: do(deployed(pom, pomOf("org.acme", "lib", "1.0")))},
			{Name: "a second version (OnCommit)", Package: lib, Seed: held, Do: do(release("org.acme", "lib", "1.1"))},
			{Name: "a snapshot build (OnCommit)", Package: lib, Do: do(deployed(build, jarOf("build 7")))},
			{Name: "the delete of a version's files (OnItemsRemoved)", Package: lib, Seed: held, Do: remove("delete", jar, pom)},
			{Name: "a signed JAR to the trash with its signature (OnItemsRemoved)", Package: lib, Seed: signed, Do: remove("trash", jar)},
			{
				Name: "the restore of a file from the trash (OnItemsRestored)", Package: lib,
				Seed: func(h *formattest.Host) error {
					if err := signed(h); err != nil {
						return err
					}
					return h.Remove(context.Background(), nil, "trash", jar)
				},
				Do: func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, jar) },
			},
		},
		Merge: mergeFixture(),
		// A snapshot version of two builds, the newer signed: the copy takes every build's files and the .asc, the newer POM leads
		// (R-MVN-025).
		Copy: &formattest.CopyFixture{Package: lib, Version: "4.3-SNAPSHOT", Seed: twoBuilds(asc)},
		// A rule's range is Maven's syntax by Maven's order, a union of ranges included; a plain version is no range (R-MVN-024).
		Exposure: &formattest.ExposureFixture{
			Ranges: []formattest.ExposureRange{
				{Range: "[2.0,4.0)", In: []string{"2.0", "3.9.9", "4.0-rc1", "4.0-SNAPSHOT"}, Out: []string{"4.0", "1.9", "2.0-rc1"}},
				{Range: "(,1.0]", In: []string{"0.9", "1.0", "1.0-beta-2"}, Out: []string{"1.0.1", "1.0-sp1"}},
				{Range: "[1.0],[3.0,)", In: []string{"1.0", "1.0.0", "3.0", "10.0"}, Out: []string{"2.0", "1.0.1"}},
			},
			Refused: []string{"", "1.0", "[1.0", "[2.0,1.0]", ">=1.0", "[1.0,2.0)x", "[1.0 2.0]", "[1.0,2.0)" + strings.Repeat(",[3.0]", 50)},
			// Check 35 (R-MVN-024): the artifact's document, with the newest version hidden, its <latest> among them, and the archetype
			// catalogue (R-MVN-4900).
			Documents: []string{"org/acme/lib/maven-metadata.xml", "archetype-catalog.xml", "archetype-catalog.xml.sha1"},
			Hidden:    "4.3-SNAPSHOT",
			// The virtual class: the merge of the fixture's first case, and the catalogue over the local member and an upstream.
			Virtual: &formattest.ExposedVirtual{
				Edit: func(o *formattest.HostOptions) {
					virtualOptions(o, &keptMembers{plan: membersPlan()}, &formattest.MemRemote{Docs: map[string][]byte{
						archetypes.Name: catalogueOf("up", mergeArtifact+":0.9", mergeArtifact+":1.2"),
					}})
				},
				Seed:    archetypeRelease("org.acme", "lib", "1.0", ""),
				Package: mergeArtifact, Versions: []string{"0.9", "1.0", "1.2"}, Hidden: "1.2",
				Documents: []string{mergeDocument, archetypes.Name},
			},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: lib,
			Prereleases: []string{"1.0-beta-2", "1.0-rc1", "4.3-SNAPSHOT"},
			// The leading numbers, a pre-release and a snapshot version in their release's (R-MVN-004).
			Lines: map[string]formattest.Line{
				"0.9": {Major: "0", Minor: "9", Patch: "0"}, "1.0-beta-2": {Major: "1", Minor: "0", Patch: "0"},
				"1.0-rc1": {Major: "1", Minor: "0", Patch: "0"}, "1.0": {Major: "1", Minor: "0", Patch: "0"},
				"1.0.1": {Major: "1", Minor: "0", Patch: "1"}, "4.3-SNAPSHOT": {Major: "4", Minor: "3", Patch: "0"},
			},
			// Maven Resolver's ranges by Maven's order, a plain version for its own folder alone (R-MVN-023).
			Ranges: []formattest.RangeCase{
				{Range: "[1.0,2.0)", Version: "1.0.1", Want: formats.RangeHolds},
				{Range: "(,1.0]", Version: "1.0-rc1", Want: formats.RangeHolds},
				{Range: "[4.0,)", Version: "4.3-SNAPSHOT", Want: formats.RangeHolds},
				{Range: "1.0", Version: "1.0", Want: formats.RangeHolds},
				{Range: "[1.0,2.0)", Version: "0.9", Want: formats.RangeOutside},
				{Range: "1.0", Version: "1.0.1", Want: formats.RangeOutside},
				{Range: "", Version: "1.0", Want: formats.RangeUnknown},
				{Range: "${lib.version}", Version: "1.0", Want: formats.RangeUnknown},
				{Range: "[1.0", Version: "1.0", Want: formats.RangeUnknown},
			},
			RunsNothing: "a dependency is put on the class path; a build plugin runs because a project names it",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					p := folderOf("org.acme", "lib", v) + "/lib-" + v + ".jar"
					if version.IsSnapshot(v) {
						p = folderOf("org.acme", "lib", v) + "/lib-4.3-20261213.101500-1.jar"
					}
					if err := deployed(p, archetypeJAR())(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Signatures: []formattest.SignatureCase{{
			Kind: kindSignature, Path: jar + ".asc", Commit: signed,
			Want: []formats.SignatureCandidate{{
				Object: formats.SignatureLocator{Blob: sha256.Sum256(asc)}, SubjectPath: jar, Role: formats.SignatureRolePublisher,
				SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceSibling, Location: jar + ".asc",
			}},
		}},
		GateCases: []formattest.GateCase{
			{Name: "a file of a version is an artifact", Seed: held, Path: jar, Want: formats.GateArtifact, Attested: true},
			{Name: "a snapshot build's file is an artifact", Seed: snapshot, Path: build, Want: formats.GateArtifact, Attested: true},
			{Name: "an .asc beside a file is a signature file", Seed: signed, Path: jar + ".asc", Want: formats.GateSignatureFile},
		},
		Sidecars: []formattest.SidecarCase{
			{Name: "a release's JAR", Seed: held, Request: jar, File: jar},
			{Name: "a snapshot build's JAR", Seed: deployed(build, jarOf("build 7")), Request: build, File: build},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckWiki: "no wiki content: a POM's description is shown as the version's facts (R-MVN-001)",
		},
	}
}

// twoBuilds is a seed step: the builds 6 and 7 of org.acme:lib:4.3-SNAPSHOT, each a JAR and a POM, the JAR of build 7 signed by asc.
func twoBuilds(asc []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		dir := folderOf("org.acme", "lib", "4.3-SNAPSHOT") + "/lib-4.3-"
		for _, b := range []string{"20261212.090000-6", "20261213.101500-7"} {
			if err := deployed(dir+b+".jar", jarOf("build "+b))(h); err != nil {
				return err
			}
			if err := deployed(dir+b+".pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"))(h); err != nil {
				return err
			}
		}
		return deployed(dir+"20261213.101500-7.jar.asc", asc)(h)
	}
}

// TestR_MVN_001_R_MVN_022_Conformance runs the conformance kit over the format (R-MVN-001, R-ARCH-010): the routes and their examples, the
// error shape, the crafted POMs of check 6, the package rows of a deploy and a removal (checks 9 and 10), the documents for every caller
// alike (check 12), the `.asc` and the gate's classes (check 18), a Bastion's duties of a file and a document (check 19), the packages an
// answer names (check 21), the 404s it marks absent (check 25), the checksum files of a stored file (check 26). Milliseconds; files of a
// few hundred bytes and one release key made by the test.
func TestR_MVN_001_R_MVN_022_Conformance(t *testing.T) {
	fx := conformance(t)
	remoteConformance(&fx)
	formattest.Run(t, New(), fx)
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
