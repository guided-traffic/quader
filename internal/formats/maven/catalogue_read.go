package maven

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): groupId:artifactId with or without its version, a dependency as a
// build file declares it (Maven's <dependency>, Gradle's implementation("…"), sbt's "g" % "a" % "v"), a Gradle plugin's ID or its
// plugins block line, the artifact's page on Maven Central's, mvnrepository.com's or the Gradle Plugin Portal's site, and the address
// of its folder in a repository's Maven 2 layout.

var _ discover.LookupReader = remoteAdapter{}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{Pages: []discover.SitePage{
		{Pattern: regexp.MustCompile(`^central\.sonatype\.com/artifact/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`), Join: ":"},
		{Pattern: regexp.MustCompile(`^(?:www\.)?mvnrepository\.com/artifact/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`), Join: ":"},
		{Pattern: regexp.MustCompile(`^search\.maven\.org/artifact/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`), Join: ":"},
		{Pattern: regexp.MustCompile(`^plugins\.gradle\.org/plugin/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
	}}
}

var (
	// xmlCoordinate is one element of a <dependency>, a <plugin> or a <parent> of a POM.
	xmlCoordinate = regexp.MustCompile(`<(groupId|artifactId|version)>\s*([^<\s]+)\s*</(?:groupId|artifactId|version)>`)
	// gradlePlugin is a line of a plugins block: id("com.gradleup.shadow") version "8.3.5", or id 'x' version 'y'.
	gradlePlugin = regexp.MustCompile(`^id\s*\(?\s*["']([^"']+)["']\s*\)?(?:\s+version\s*\(?\s*["']([^"']+)["']\s*\)?)?\s*(?:apply\s.*)?$`)
	// gradleDependency is a dependency of a Gradle build: a configuration and the quoted coordinate, implementation("g:a:v").
	gradleDependency = regexp.MustCompile(`^[A-Za-z_][\w.]*\s*(?:\(\s*)?(?:platform\s*\(\s*)?["']([^"']+)["']`)
	// sbtDependency is sbt's "g" % "a" % "v"; "g" %% "a" names an artifact with the build's Scala version behind it, which the text
	// does not tell.
	sbtDependency = regexp.MustCompile(`"([^"]+)"\s*%\s*"([^"]+)"(?:\s*%\s*"([^"]+)")?`)
)

// ReadLookup implements [discover.LookupReader]: groupId:artifactId of what the text names (a plugin's marker on the Gradle Plugin
// Portal), the version it names as the version asked.
func (remoteAdapter) ReadLookup(base *url.URL, text string) (discover.Typed, error) {
	name, version := readCoordinate(lookupTexts().Read(text))
	name, v, err := lookupArtifact(base, name)
	if err != nil {
		return discover.Typed{}, err
	}
	if version == "" {
		version = v
	}
	return discover.Typed{Name: name, Version: discover.Pinned(version)}, nil
}

// readCoordinate reads the coordinate a build file's snippet or a repository's address names, the version beside it.
func readCoordinate(t discover.Typed) (name, version string) {
	s := strings.TrimSpace(t.Name)
	if m := xmlCoordinate.FindAllStringSubmatch(s, -1); len(m) > 0 {
		var g, a, v string
		for _, e := range m {
			switch e[1] {
			case "groupId":
				g = e[2]
			case "artifactId":
				a = e[2]
			case "version":
				v = e[2]
			}
		}
		return g + ":" + a, v
	}
	if m := gradlePlugin.FindStringSubmatch(s); m != nil {
		return m[1], m[2]
	}
	if m := sbtDependency.FindStringSubmatch(s); m != nil {
		return m[1] + ":" + m[2], m[3]
	}
	if m := gradleDependency.FindStringSubmatch(s); m != nil {
		return m[1], t.Version
	}
	if g, a, v, ok := layoutFolder(s); ok {
		return g + ":" + a, v
	}
	return s, t.Version
}

// layoutFolder reads the address of an artifact's folder, or of a version's or a file's below it, in a repository's Maven 2 layout:
// https://repo1.maven.org/maven2/org/slf4j/slf4j-api/2.0.16/ is org.slf4j:slf4j-api at 2.0.16. A folder that starts with a digit is a
// version's.
func layoutFolder(s string) (group, artifact, version string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", "", "", false
	}
	p := u.Path
	for _, root := range []string{"/maven2/", "/m2/"} {
		if i := strings.Index(p, root); i >= 0 {
			p = p[i+len(root):]
			break
		}
	}
	segs := strings.FieldsFunc(p, func(r rune) bool { return r == '/' })
	if n := len(segs); n >= 3 && strings.HasPrefix(segs[n-1], segs[n-3]+"-") {
		segs = segs[:n-1] // a file of a version's folder
	}
	if n := len(segs); n >= 3 && segs[n-1][0] >= '0' && segs[n-1][0] <= '9' {
		version, segs = segs[n-1], segs[:n-1]
	}
	if len(segs) < 2 {
		return "", "", "", false
	}
	return strings.Join(segs[:len(segs)-1], "."), segs[len(segs)-1], version, true
}
