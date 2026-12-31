//go:build e2e

package e2e

// sbt's case of the Maven e2e set (formats/maven.md R-MVN-027 to R-MVN-031, Q-MVN-61, Q-MVN-62): sbt 1 of its pin, in the Maven client
// pod, configured by the sbt snippets of the virtual repository's setup as the API answers them, so the set fails when a snippet does.
// What sbt does that Maven and Gradle do not, and that no cheaper tier shows:
//
//   - the credentials file named in global.sbt reaches Ivy's publish (the 401 of its first PUT, then the credential of realm Quader)
//     and Coursier's resolve of the build and of its meta-build (project/);
//   - sbt 1 publishes a snapshot by its base-version names and Quader stamps each publish as a build (R-MVN-028): a second publish
//     with other bytes is build 2;
//   - the repositories file with the override is all a build resolves through (Q-MVN-60): the second project names a resolver of its
//     own that holds build 1 and still gets build 2 from Quader, by the base-version POM Coursier asks first, and its meta-build gets
//     an sbt plugin that the stub holds by its legacy names alone, which only a remote fetches (R-MVN-029).
//
// sbt itself, Scala 2.12 and the compiler bridge come from the image's read-only repository (sbt-repository.sh), which the case names in
// the repositories file before Quader: the setup's file names Quader alone, and Quader's remote here is the stub, not Maven Central.
// Nothing reaches a host outside the cluster: the pod's Java trusts the dev CA alone. docs/developer/e2e.md#the-maven-tests describes the
// whole; the stamping rule, the checksum files and the legacy names are the unit and integration tiers' (R-MVN-031).

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/mavenstub"
)

const (
	// sbtArtifact is the library the case publishes: `sbtlib` of Scala 2.12, sbt's default Scala version, so its own artifacts serve it.
	sbtArtifact, sbtVersion = "sbtlib_2.12", "0.1.0-SNAPSHOT"
	sbtDir                  = "org/e2e/" + sbtArtifact + "/" + sbtVersion + "/"
	// sbtImageRepository is the image's read-only repository of sbt and Scala (test/e2e/mavenclients/sbt-repository.sh).
	sbtImageRepository = "file:///opt/sbt/repository/"
	// sbtRun starts sbt in a case's home: the launcher reads ~/.sbt/repositories through Java's user.home, which Java takes from the
	// password database (the pod's user), not from HOME; the runner script passes JAVA_OPTS to the JVM.
	sbtRun = `export JAVA_OPTS="-Duser.home=$HOME"; sbt -batch `
)

// sbtSnippets are the sbt snippets of a repository's setup by ID, rendered with the token's reference, the package and the version.
func sbtSnippets(t testing.TB, adm *api, key, pkg, version string) map[string]string {
	t.Helper()
	q := url.Values{"client": {"sbt"}, "credentials": {"env"}, "package": {pkg}, "version": {version}}
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	adm.get(repoAPI(key)+"/client-setup?"+q.Encode()).want(t, "client setup of "+key+" for sbt", 200).JSON(t, &setup)
	out := map[string]string{}
	for _, s := range setup.Snippets {
		out[s.ID] = s.Content
	}
	for _, id := range []string{"sbt.configure.credentials", "sbt.configure.repositories", "sbt.install", "sbt.publish"} {
		if strings.TrimSpace(out[id]) == "" {
			t.Fatalf("client-setup of %s for sbt has no snippet %s: %v", key, id, sortedKeys(out))
		}
	}
	return out
}

// sbtLib is the library's one class, whose method names the build that published it.
func sbtLib(build string) string {
	return "package org.e2e\n\nobject Lib {\n  def build: String = \"" + build + "\"\n}\n"
}

// TestR_MVN_031_Sbt is sbt's case of R-MVN-031's e2e row, on the set's installation, in one home: two publishes of a snapshot through the
// virtual repository, then a second project that resolves it and an sbt plugin.
//
// e2e, set maven: the installation (three repositories, a token) and three sbt runs (about 20 s for the first, which boots sbt from the
// image's repository and compiles the compiler bridge, and 8 to 10 s for each other); the data are the library's POM and three JARs of
// 3.1 KB together per publish with their checksum files, and the stub's plugin of about 750 bytes.
func TestR_MVN_031_Sbt(t *testing.T) {
	e := newMVEnv(t)
	snip := sbtSnippets(t, e.adm, mvVirtual, mvGroup+":"+sbtArtifact, sbtVersion)
	sbtPin := nugetPinned(t, "E2E_MAVENCLIENTS_SBT_VERSION")
	properties := []byte("sbt.version=" + sbtPin + "\n")
	home := mvHome(t, map[string][]byte{
		mvTokenFile:                    []byte(e.token),
		"lib/project/build.properties": properties,
		// the javadoc JAR is published as sbt publishes it, of an empty documentation: Scaladoc's own files would make it 1.1 MB
		"lib/build.sbt": []byte("organization := \"" + mvGroup + "\"\nname := \"sbtlib\"\nversion := \"" + sbtVersion + "\"\n" +
			"Compile / doc / sources := Seq.empty\n" + snip["sbt.publish"]),
		"lib/src/main/scala/Lib.scala": []byte(sbtLib("one")),
		"use/project/build.properties": properties,
		"use/project/plugins.sbt":      []byte("addSbtPlugin(\"" + mavenstub.E2EGroup + "\" % \"" + mavenstub.E2EPlugin + "\" % \"1.0\")\n"),
		// a resolver of the build's own, a folder that the first publish fills with build 1: the override keeps it out
		"use/build.sbt":                 []byte(snip["sbt.install"] + "resolvers += \"elsewhere\" at (baseDirectory.value.getParentFile / \"elsewhere\").toURI.toString\n"),
		"use/src/main/scala/Main.scala": []byte("object Main extends App {\n  println(\"lib build \" + org.e2e.Lib.build)\n}\n"),
	})
	// The setup's two shell snippets as the API answers them, then the image's repository put before Quader's line of the repositories file.
	out := mvMust(t, home, snip["sbt.configure.credentials"]+snip["sbt.configure.repositories"]+
		`sed -i 's|^\(  [^:]*: https://\)|  sbt-image: `+sbtImageRepository+`\n\1|' ~/.sbt/repositories`+"\n"+
		"grep -qx '  sbt-image: "+sbtImageRepository+"' ~/.sbt/repositories\n"+
		"cat ~/.sbt/repositories ~/.config/sbt/sbtopts ~/.sbt/1.0/global.sbt; grep -v '^password=' ~/.sbt/quader.credentials")
	t.Logf("the setup wrote:\n%s", out)
	welcome := regexp.MustCompile(`(?m)welcome to sbt ` + regexp.QuoteMeta(sbtPin) + ` `)

	var builds [2]struct{ stamp, number, sha string }
	published := t.Run("R-MVN-028 R-MVN-030 R-MVN-031 sbt publishes a snapshot twice through the virtual repository and Quader stamps builds 1 and 2", func(t *testing.T) {
		for i, b := range []string{"one", "two"} {
			before := mvServedNow(t)
			out := mvMust(t, home, "printf '%s' "+shellQuoteWord(sbtLib(b))+" >lib/src/main/scala/Lib.scala && cd lib && "+sbtRun+"publish")
			d := mvServedNow(t).since(t, before)
			t.Logf("Quader answered %v to publish %d:\n%s", d, i+1, tailLines(out, 12))
			if !welcome.MatchString(out) {
				t.Errorf("publish %d did not run sbt %s:\n%s", i+1, sbtPin, tailLines(out, 30))
			}
			// The POM, the JAR, the sources and the javadoc JAR, each with its .sha1 and .md5; Ivy's first PUT carries no credential.
			if d.of("maven.put", "PUT", "2") != 4 || d.of("maven.step.put", "PUT", "2") != 8 || d.of("", "PUT", "401") != 1 || d.of("", "PUT", "4") != 1 {
				t.Errorf("Quader answered %v to publish %d, want twelve PUTs answered 2xx after one 401", d, i+1)
			}
			builds[i].stamp, builds[i].number = e.newestBuild(t, sbtDir)
			builds[i].sha = mvSHA256(t, home, "lib/target/scala-2.12/"+sbtArtifact+"-"+sbtVersion+".jar")
			if i == 0 {
				t.Logf("the files of a publish:\n%s", mvMust(t, home, "cd lib/target/scala-2.12 && wc -c "+sbtArtifact+"-"+sbtVersion+"*"))
				mvMust(t, home, "mkdir -p elsewhere/"+sbtDir+" && cp lib/target/scala-2.12/"+sbtArtifact+"-"+sbtVersion+".pom lib/target/scala-2.12/"+
					sbtArtifact+"-"+sbtVersion+".jar elsewhere/"+sbtDir)
			}
		}
		if builds[0].number != "1" || builds[1].number != "2" || builds[0].sha == builds[1].sha {
			t.Errorf("the builds of the two publishes: %+v, want 1 and 2 of other bytes", builds)
		}
		for _, b := range builds {
			e.holdsSHA(t, sbtDir+sbtArtifact+"-0.1.0-"+b.stamp+"-"+b.number+".jar", b.sha)
		}
	})
	if !published {
		return
	}

	t.Run("R-MVN-008 R-MVN-027 R-MVN-029 R-MVN-030 R-MVN-031 a second project resolves build 2 and a plugin by its legacy name through the repositories file alone", func(t *testing.T) {
		e.reset(t)
		before := mvServedNow(t)
		out := mvMust(t, home, "cd use && "+sbtRun+"run")
		d := mvServedNow(t).since(t, before)
		t.Logf("Quader answered %v to the run:\n%s", d, tailLines(out, 12))
		if !regexp.MustCompile(`(?m)^lib build two$`).MatchString(out) {
			t.Errorf("the second project did not run build 2 of the library from Quader (build 1 is its own resolver's):\n%s", tailLines(out, 30))
		}
		// Coursier keeps what it fetched from Quader in its cache; the base-version JAR is build 2's bytes.
		got := mvMust(t, home, "find .cache/coursier -name "+shellQuoteWord(sbtArtifact+"-"+sbtVersion+".jar")+" -exec sha256sum {} +")
		if f := strings.Fields(got); len(f) != 2 || f[0] != builds[1].sha {
			t.Errorf("Coursier's cache holds %q, want one %s-%s.jar of build 2's SHA-256 %s", strings.TrimSpace(got), sbtArtifact, sbtVersion, builds[1].sha)
		}
		// Coursier sends the credential only after a 401: each file it fetched from Quader was asked twice.
		if d.of("", "GET", "2") == 0 || d.of("", "GET", "401") < d.of("", "GET", "2") || d.of("", "PUT", "") != 0 {
			t.Errorf("Quader answered %v to the run, want every file answered after a 401 and no PUT", d)
		}
		// Coursier asked the plugin's Maven-valid POM first, which the stub has not, then its legacy POM and JAR.
		c := e.counts(t)
		for _, p := range []string{
			mavenstub.Path(mavenstub.E2EGroup, mavenstub.E2EPlugin+"_2.12_1.0", "1.0", "1.0", "pom"),
			mavenstub.LegacyPluginPath(mavenstub.E2EGroup, mavenstub.E2EPlugin, "1.0", "pom"),
			mavenstub.LegacyPluginPath(mavenstub.E2EGroup, mavenstub.E2EPlugin, "1.0", "jar"),
		} {
			if n := c.Requests(http.MethodGet, "/"+p); n != 1 {
				t.Errorf("the upstream was asked %d times for %s, want once: %+v", n, p, c)
			}
		}
	})
}
