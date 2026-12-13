package maven

import "github.com/guided-traffic/quader/internal/formats/catalog"

// googleProbePath is the probe of the preset google (Q-MVN-33): the artifact document of the Android Gradle plugin, the artifact every
// Android build reads there. Google's repository holds none of Maven Central's artifacts, so the format's probePath answers 404 there.
const googleProbePath = "com/android/tools/build/gradle/maven-metadata.xml"

// upstreamPresets are the three upstreams a JVM build meets (R-MVN-015, Q-MVN-15, repositories-and-proxy.md R-REPO-062), Maven Central
// the default; each is a switched-off repository of the project upstream from the release that brings the format (R-REPO-066). A host a
// preset's upstream redirects to is its extra host and never receives the repository's account [V-live 2026-12-13]: Google's repository
// answers every path with a redirect to dl.google.com; Gradle's plugin portal a plugin's file with one to plugins-artifacts.gradle.org and
// every other path with one to Maven Central.
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{ID: "maven-central", DisplayName: "Maven Central", URL: "https://repo.maven.apache.org/maven2/", Default: true},
		{
			ID: "google", DisplayName: "Google Maven", URL: "https://maven.google.com/",
			ExtraHosts: []catalog.PresetHost{{Pattern: "dl.google.com"}}, ProbePath: googleProbePath,
		},
		{
			ID: "gradle-plugins", DisplayName: "Gradle Plugin Portal", URL: "https://plugins.gradle.org/m2/",
			ExtraHosts: []catalog.PresetHost{{Pattern: "plugins-artifacts.gradle.org"}, {Pattern: "repo.maven.apache.org"}},
		},
	}
}
