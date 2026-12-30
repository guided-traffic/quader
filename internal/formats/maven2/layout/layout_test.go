package layout

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

func build(stamp string) Build {
	b, err := ParseBuild(stamp)
	if err != nil {
		panic(err)
	}
	return b
}

func coords(g, a, v string) Coordinates { return Coordinates{GroupID: g, ArtifactID: a, Version: v} }

func TestR_MVN_003_AFileIsReadByItsCoordinatesBuildClassifierAndExtension(t *testing.T) {
	lib := coords("org.acme.tools", "http-client", "4.2.0")
	snap := coords("org.acme", "lib", "4.3-SNAPSHOT")
	cases := []struct {
		path string
		want Path
	}{
		{"org/acme/tools/http-client/4.2.0/http-client-4.2.0.jar", Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "jar"}}},
		{"org/acme/tools/http-client/4.2.0/http-client-4.2.0.pom", Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "pom"}}},
		{"org/acme/tools/http-client/4.2.0/http-client-4.2.0.module", Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "module"}}},
		{
			"org/acme/tools/http-client/4.2.0/http-client-4.2.0-sources.jar",
			Path{Kind: KindFile, File: File{Coordinates: lib, Classifier: "sources", Extension: "jar"}},
		},
		{
			"org/acme/tools/http-client/4.2.0/http-client-4.2.0-bin.tar.gz",
			Path{Kind: KindFile, File: File{Coordinates: lib, Classifier: "bin", Extension: "tar.gz"}},
		},
		{"org/acme/tools/http-client/4.2.0/http-client-4.2.0.tar.bz2", Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "tar.bz2"}}},
		{"org/acme/tools/http-client/4.2.0/http-client-4.2.0.tar.xz", Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "tar.xz"}}},
		{
			"org/acme/tools/http-client/4.2.0/http-client-4.2.0-linux.x86_64.gz",
			Path{Kind: KindFile, File: File{Coordinates: lib, Classifier: "linux.x86_64", Extension: "gz"}},
		},
		{
			"org/acme/tools/http-client/4.2.0/http-client-4.2.0.jar.sha1",
			Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "jar"}, Checksum: "sha1"},
		},
		{
			"org/acme/tools/http-client/4.2.0/http-client-4.2.0.pom.sha512",
			Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "pom"}, Checksum: "sha512"},
		},
		{
			"org/acme/tools/http-client/4.2.0/http-client-4.2.0.jar.asc",
			Path{Kind: KindFile, File: File{Coordinates: lib, Extension: "jar"}, Signature: true},
		},
		{
			"org/acme/tools/http-client/4.2.0/http-client-4.2.0-sources.jar.asc.md5",
			Path{Kind: KindFile, File: File{Coordinates: lib, Classifier: "sources", Extension: "jar"}, Signature: true, Checksum: "md5"},
		},
		{
			"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-7.jar",
			Path{Kind: KindFile, File: File{Coordinates: snap, Build: build("20261213.101500-7"), Extension: "jar"}},
		},
		{
			"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-12-tests.jar.sha256",
			Path{
				Kind: KindFile, File: File{Coordinates: snap, Build: build("20261213.101500-12"), Classifier: "tests", Extension: "jar"},
				Checksum: "sha256",
			},
		},
		{"org/acme/lib/4.3-SNAPSHOT/lib-4.3-SNAPSHOT.pom", Path{Kind: KindSnapshotName, File: File{Coordinates: snap, Extension: "pom"}}},
		{
			"org/acme/lib/4.3-SNAPSHOT/lib-4.3-SNAPSHOT-sources.jar.sha1",
			Path{Kind: KindSnapshotName, File: File{Coordinates: snap, Classifier: "sources", Extension: "jar"}, Checksum: "sha1"},
		},
		// A release folder's file whose classifier looks like a stamp is a classifier: only a snapshot's folder holds builds.
		{
			"org/acme/lib/4.3/lib-4.3-20261213.101500-7.jar",
			Path{Kind: KindFile, File: File{Coordinates: coords("org.acme", "lib", "4.3"), Classifier: "20261213.101500-7", Extension: "jar"}},
		},
		{
			"com/Acme/My_Lib/1.0+build.5/My_Lib-1.0+build.5.jar",
			Path{Kind: KindFile, File: File{Coordinates: coords("com.Acme", "My_Lib", "1.0+build.5"), Extension: "jar"}},
		},
		{
			"org/acme/lib.core/2.0.0-rc-1/lib.core-2.0.0-rc-1.jar",
			Path{Kind: KindFile, File: File{Coordinates: coords("org.acme", "lib.core", "2.0.0-rc-1"), Extension: "jar"}},
		},
	}
	for _, c := range cases {
		got, err := Parse(c.path)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.path, err)
			continue
		}
		if got != c.want {
			t.Errorf("Parse(%q) = %+v, want %+v", c.path, got, c.want)
		}
		if s := got.String(); s != c.path {
			t.Errorf("Parse(%q).String() = %q", c.path, s)
		}
	}
	if p := lib.Package(); p != "org.acme.tools:http-client" {
		t.Errorf("Package() = %q", p)
	}
}

func TestR_MVN_003_ADocumentIsReadByEveryLevelItsFolderCanBe(t *testing.T) {
	cases := []struct {
		path string
		want Document
		sum  string
	}{
		{"org/maven-metadata.xml", Document{Folder: "org", Group: "org"}, ""},
		{"org/acme/maven-metadata.xml", Document{Folder: "org/acme", Group: "org.acme", Artifact: coords("org", "acme", "")}, ""},
		{"org/acme/lib.core/maven-metadata.xml.sha1", Document{Folder: "org/acme/lib.core", Artifact: coords("org.acme", "lib.core", "")}, "sha1"},
		{"org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml", Document{
			Folder:   "org/acme/lib/4.3-SNAPSHOT",
			Artifact: coords("org.acme.lib", "4.3-SNAPSHOT", ""),
			Snapshot: coords("org.acme", "lib", "4.3-SNAPSHOT"),
		}, ""},
		{"org/acme/lib/4.3/maven-metadata.xml.md5", Document{Folder: "org/acme/lib/4.3", Artifact: coords("org.acme.lib", "4.3", "")}, "md5"},
	}
	for _, c := range cases {
		got, err := Parse(c.path)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.path, err)
			continue
		}
		if got.Kind != KindDocument || got.Document != c.want || got.Checksum != c.sum {
			t.Errorf("Parse(%q) = %+v, want the document %+v", c.path, got, c.want)
		}
		if s := got.String(); s != c.path {
			t.Errorf("Parse(%q).String() = %q", c.path, s)
		}
	}
}

// TestR_MVN_003_APackageNameHasAtMost1024Bytes: a groupId:artifactId of 1,024 bytes is read as a file and as a document, one of 1,025 is
// refused with ErrPackageTooLong and without the path in the text; a folder is read at every level whose name is within the bound, and
// refused only when none is. Microseconds.
func TestR_MVN_003_APackageNameHasAtMost1024Bytes(t *testing.T) {
	// folder is n bytes of group folders below org: a group of n bytes.
	folder := func(n int) string { return "org/" + strings.Repeat(strings.Repeat("g", 199)+"/", 6)[:n-5] + "x" }
	group := folder(1020) // with ":lib" 1,024 bytes
	pkg := strings.ReplaceAll(group, "/", ".") + ":lib"
	if len(pkg) != 1024 {
		t.Fatalf("the name has %d bytes", len(pkg))
	}
	for _, p := range []string{group + "/lib/1.0/lib-1.0.jar", group + "/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-7.pom.sha1"} {
		if got, err := Parse(p); err != nil || got.File.Package() != pkg {
			t.Errorf("a file of a name of 1024 bytes: %q, %v", got.File.Package(), err)
		}
	}
	doc, err := Parse(group + "/lib/" + MetadataName)
	if err != nil || doc.Document.Artifact.Package() != pkg {
		t.Errorf("the document of a name of 1024 bytes: %+v, %v", doc.Document, err)
	}
	// The snapshot version's folder read as an artifact's is longer than the bound, and is no level of the document.
	doc, err = Parse(group + "/lib/4.3-SNAPSHOT/" + MetadataName)
	if err != nil || doc.Document.Snapshot.Package() != pkg || doc.Document.Artifact != (Coordinates{}) || doc.Document.Group != "" {
		t.Errorf("the snapshot's document of a name of 1024 bytes: %+v, %v", doc.Document, err)
	}
	// The longest group with an artifact: one byte of an artifact ID and the colon fit after it.
	if doc, err = Parse(folder(1022) + "/" + MetadataName); err != nil || len(doc.Document.Group) != 1022 {
		t.Errorf("the document of a group of 1022 bytes: %d bytes, %v", len(doc.Document.Group), err)
	}
	over := folder(1021) + "/lib/"
	for _, p := range []string{over + "1.0/lib-1.0.jar", over + "1.0/lib-1.0.jar.asc.md5", over + MetadataName, over + "4.3-SNAPSHOT/" + MetadataName} {
		_, err := Parse(p)
		if !errors.Is(err, ErrPackageTooLong) || !errors.Is(err, ErrInvalidPath) || strings.Contains(err.Error(), "ggg") {
			t.Errorf("a name of 1025 bytes: %v, want ErrPackageTooLong without the path", err)
		}
	}
}

// TestR_MVN_003_AFileAtTheLongestNameHasItsChecksumFiles: the ending of a checksum file is not counted into the 255 bytes of a name, that
// of a signature, a stored file, is. Strings of 300 bytes, microseconds.
func TestR_MVN_003_AFileAtTheLongestNameHasItsChecksumFiles(t *testing.T) {
	const dir, head = "org/acme/lib/1.0/", "lib-1.0-"
	name := func(n int, ending string) string {
		return dir + head + strings.Repeat("c", n-len(head)-len(ending)) + ending
	}
	for _, c := range []struct {
		path string
		ok   bool
	}{
		{name(255, ".jar"), true},
		{name(255, ".jar") + ".sha512", true},
		{name(255, ".jar") + ".md5", true},
		{name(255, ".jar.asc") + ".sha256", true},
		{name(256, ".jar"), false},
		{name(256, ".jar") + ".sha512", false},
		{name(255, ".jar") + ".asc", false},
		{name(255, ".jar") + ".asc.sha1", false},
	} {
		if p, err := Parse(c.path); (err == nil) != c.ok || c.ok && p.String() != c.path {
			t.Errorf("a file name of %d bytes: %v, want it read: %v", len(c.path)-len(dir), err, c.ok)
		}
	}
}

func TestR_MVN_003_APathOutsideTheLayoutIsRefused(t *testing.T) {
	long := "org/acme/lib/1.0/lib-1.0-" + strings.Repeat("c", MaxSegmentBytes) + ".jar"
	for _, p := range []string{
		"", "maven-metadata.xml", "archetype-catalog.xml", ".index/index.gz", ".meta/prefixes.txt",
		"org.acme/lib/1.0/lib-1.0.jar",          // a dot in a group's folder
		"org//lib/1.0/lib-1.0.jar",              // an empty segment
		"org/acme/../1.0/..-1.0.jar",            // a parent segment
		"org/acme lib/1.0/acme lib-1.0.jar",     // a space
		"acme/lib/1.0/lib-1.0.jar/",             // a folder
		"acme/lib/1.0",                          // too short for a file
		"org/acme/lib/1.0/other-1.0.jar",        // another artifact's name
		"org/acme/lib/1.0/lib-1.0.1.jar",        // another version's name
		"org/acme/lib/1.0/lib-1.0",              // no extension
		"org/acme/lib/1.0/lib-1.0-.jar",         // an empty classifier
		"org/acme/lib/1.0/lib-1.0.jar.sha1.md5", // a checksum's checksum
		"org/acme/lib/1.0/lib-1.0.asc",
		"org/acme/lib/1.0/lib-1.0.sha256",
		"org/acme/lib/1.0/lib-1.0%2Ejar",
		"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261313.101500-7.jar", // month 13
		"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.246000-7.jar", // hour 24
		"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-0.jar",
		"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-07.jar",
		"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-1234567890.jar",
		"org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213101500-7.jar",
		"org/acme/lib/4.3-SNAPSHOT/lib-4.4-20261213.101500-7.jar",
		"org/acme/lib/4.3-20261213.101500-7/lib-4.3-20261213.101500-7.jar", // a build's version as a folder
		"org/acme/maven-metadata.xml/x",
		"org/acme.tools/1.0/maven-metadata.xml/lib-1.0.jar",
		"org.acme/lib.core/maven-metadata.xml/..",
		"o%rg/maven-metadata.xml",
		long,
	} {
		if got, err := Parse(p); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Parse(%q) = %+v, %v; want ErrInvalidPath", p, got, err)
		}
	}
	for _, p := range []string{"org/acme/lib/1.0./lib-1.0..jar", "org/acme/lib/" + strings.Repeat("1", 129) + "/lib-1.jar"} {
		if _, err := Parse(p); !errors.Is(err, version.ErrInvalid) {
			t.Errorf("Parse(%q): %v, want version.ErrInvalid", p, err)
		}
	}
}

func TestR_MVN_008_ABuildStampIsReadAndWrittenAsItCame(t *testing.T) {
	b, err := ParseBuild("20261213.101500-7")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC); !b.Time.Equal(want) || b.Number != 7 {
		t.Errorf("ParseBuild = %+v", b)
	}
	if b.String() != "20261213.101500-7" || b.Timestamp() != "20261213.101500" {
		t.Errorf("String() = %q, Timestamp() = %q", b.String(), b.Timestamp())
	}
	for _, s := range []string{
		"", "20261213.101500", "20261213.101500-", "20261230.101500-1x", "20260230.101500-1", "2026121.3101500-1",
		"+0261213.101500-1", "20261213.101560-1", "20261213.101500-123456789-",
	} {
		if _, err := ParseBuild(s); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ParseBuild(%q): %v", s, err)
		}
	}
	if _, err := ParseBuild("20261213.101500-999999999"); err != nil {
		t.Errorf("nine digits: %v", err)
	}
	if !(Build{}).IsZero() || b.IsZero() {
		t.Error("IsZero")
	}
	later, next := build("20261213.101501-7"), build("20261212.101500-8")
	if b.Compare(later) >= 0 || b.Compare(next) >= 0 || next.Compare(later) <= 0 || b.Compare(b) != 0 {
		t.Error("Compare orders by number, then by time")
	}
	f := File{Coordinates: coords("org.acme", "lib", "4.3-SNAPSHOT"), Build: b, Classifier: "sources", Extension: "jar"}
	if got := f.Path(); got != "org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-7-sources.jar" {
		t.Errorf("Path() = %q", got)
	}
}

// TestR_MVN_029_AnSbtPluginsLegacyNameIsAKindOfItsOwn: in an artifact folder ending in `_2.12_1.0` or `_2.10_0.13`, a release's file named by
// the artifact ID without the suffix reads as KindLegacyPluginName of the folder's coordinates, with its classifier, `.asc` and checksum
// files, and Path.String writes it back; the Maven-valid name in the same folder stays KindFile; a snapshot's, another suffix's, the
// suffix alone and another name stay outside the layout (Q-MVN-58). Microseconds; strings.
func TestR_MVN_029_AnSbtPluginsLegacyNameIsAKindOfItsOwn(t *testing.T) {
	asm := coords("com.eed3si9n", "sbt-assembly_2.12_1.0", "2.3.1")
	old := coords("org.acme", "sbt-old_2.10_0.13", "0.9")
	legacy := func(c Coordinates, classifier, ext string) File {
		return File{Coordinates: c, Classifier: classifier, Extension: ext, Legacy: true}
	}
	cases := []struct {
		path string
		want Path
	}{
		{"com/eed3si9n/sbt-assembly_2.12_1.0/2.3.1/sbt-assembly-2.3.1.pom", Path{Kind: KindLegacyPluginName, File: legacy(asm, "", "pom")}},
		{"com/eed3si9n/sbt-assembly_2.12_1.0/2.3.1/sbt-assembly-2.3.1.jar", Path{Kind: KindLegacyPluginName, File: legacy(asm, "", "jar")}},
		{
			"com/eed3si9n/sbt-assembly_2.12_1.0/2.3.1/sbt-assembly-2.3.1-sources.jar.asc.sha1",
			Path{Kind: KindLegacyPluginName, File: legacy(asm, "sources", "jar"), Signature: true, Checksum: "sha1"},
		},
		{"com/eed3si9n/sbt-assembly_2.12_1.0/2.3.1/sbt-assembly-2.3.1.pom.md5", Path{Kind: KindLegacyPluginName, File: legacy(asm, "", "pom"), Checksum: "md5"}},
		{"org/acme/sbt-old_2.10_0.13/0.9/sbt-old-0.9.jar", Path{Kind: KindLegacyPluginName, File: legacy(old, "", "jar")}},
		{"com/eed3si9n/sbt-assembly_2.12_1.0/2.3.1/sbt-assembly_2.12_1.0-2.3.1.pom", Path{Kind: KindFile, File: File{Coordinates: asm, Extension: "pom"}}},
	}
	for _, c := range cases {
		got, err := Parse(c.path)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.path, err)
			continue
		}
		if got != c.want {
			t.Errorf("Parse(%q) = %+v, want %+v", c.path, got, c.want)
		}
		if s := got.String(); s != c.path {
			t.Errorf("Parse(%q).String() = %q", c.path, s)
		}
	}
	if p := asm.Package(); p != "com.eed3si9n:sbt-assembly_2.12_1.0" {
		t.Errorf("Package() = %q", p)
	}
	for _, p := range []string{
		"org/acme/sbt-x_2.12_1.0/1.0-SNAPSHOT/sbt-x-1.0-SNAPSHOT.jar",          // a snapshot's base-version name
		"org/acme/sbt-x_2.12_1.0/1.0-SNAPSHOT/sbt-x-1.0-20261213.101500-1.jar", // a snapshot build
		"org/acme/sbt-x_2.13/1.0/sbt-x-1.0.jar",                                // another suffix
		"org/acme/sbt-x_2.12_1.0_extra/1.0/sbt-x-1.0.jar",                      // no suffix at the end
		"org/acme/_2.12_1.0/1.0/-1.0.jar",                                      // the suffix alone
		"org/acme/sbt-x_2.12_1.0/1.0/sbt-y-1.0.jar",                            // another name
		"org/acme/sbt-x_2.12_1.0/1.0/sbt-x_2.10_0.13-1.0.jar",                  // the other suffix's name
		"org/acme/sbt-x_2.12_1.0/1.0/sbt-x-1.0.1.jar",                          // another version's name
	} {
		if got, err := Parse(p); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Parse(%q) = %+v, %v; want ErrInvalidPath", p, got, err)
		}
	}
}
