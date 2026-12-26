//go:build integration

package mavenvirtual

import (
	"bytes"
	"encoding/xml"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/mavenstub"
)

// Integration, area mavenvirtual: one installation, a virtual repository over a local member and a remote of the stub with the local as
// its deploy target, a second one over the local and a remote of releases alone without one, two readers (R-MVN-016, R-MVN-017,
// R-MVN-005), and a group's document marked partial while the remote member cannot be asked. The stub's counts show what the members
// asked; the rows show where a deploy landed. About fifty requests of files and
// documents below 1 KiB.
func TestR_MVN_016_R_MVN_017_AVirtualRepositoryMergesItsMembersAndDeploysToItsTarget(t *testing.T) {
	e := newEnv(t)
	lib := group + ":lib"
	localBuild := mavenstub.Path(group, "lib", "2.1-SNAPSHOT", "2.1-"+localStamp+"-1", "jar")
	upBuild := mavenstub.Path(group, "lib", "3.0-SNAPSHOT", "3.0-"+upStamp+"-3", "jar")

	t.Run("R-MVN-016 a deploy through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		deploys := []struct {
			p    string
			body []byte
		}{
			{mavenstub.Path(group, "lib", "1.0", "1.0", "jar"), mavenstub.JAR("lib 1.0 local")},
			{mavenstub.Path(group, "lib", "1.0", "1.0", "jar") + ".sha1", []byte(sha1Hex(mavenstub.JAR("lib 1.0 local")))},
			{mavenstub.Path(group, "lib", "1.0", "1.0", "pom"), mavenstub.POM(group, "lib", "1.0")},
			{mavenstub.Path(group, "lib", "1.5", "1.5", "pom"), mavenstub.POM(group, "lib", "1.5")},
			{localBuild, mavenstub.JAR("lib local build 1")},
			{strings.TrimSuffix(localBuild, ".jar") + ".pom", mavenstub.POM(group, "lib", "2.1-SNAPSHOT")},
			{mavenstub.DocumentPath(group, "lib", ""), mavenstub.Document(group, "lib", "1.0")},
			{mavenstub.Path(group, "claimed", "1.0", "1.0", "pom"), mavenstub.POM(group, "claimed", "1.0")},
			{mavenstub.Path(longGroup, "claimed", "1.0", "1.0", "pom"), mavenstub.POM(longGroup, "claimed", "1.0")},
			{mavenstub.Path(group, "acme-maven-plugin", "1.0", "1.0", "jar"), pluginJAR(t, "acme")},
		}
		for _, d := range deploys {
			if a := e.do(http.MethodPut, all, d.p, e.admin, d.body); a.Status != http.StatusCreated {
				t.Fatalf("the deploy of %s: %d %q", d.p, a.Status, a.Body)
			}
		}
		if got := e.versions(local, lib); got != "1.0 1.5 2.1-SNAPSHOT" {
			t.Errorf("the deploy target holds %q of %s", got, lib)
		}
		status(t, e.do(http.MethodPut, ro, mavenstub.Path(group, "lib", "1.6", "1.6", "pom"), e.admin, mavenstub.POM(group, "lib", "1.6")),
			http.StatusMethodNotAllowed, "no_deploy_target")
		if got := e.versions(local, lib); got != "1.0 1.5 2.1-SNAPSHOT" {
			t.Errorf("a deploy without a deploy target changed the local member: %q", got)
		}
	})

	t.Run("R-MVN-016 an artifact's document merges the members' versions after claims", func(t *testing.T) {
		e := e.at(t)
		a := e.get(all, mavenstub.DocumentPath(group, "lib", ""))
		want := []string{"1.0", "1.5", "2.0", "2.1-SNAPSHOT", "2.5", "3.0-SNAPSHOT"}
		if a.Status != http.StatusOK || !slices.Equal(listed(a.Body), want) || !has(string(a.Body), "<latest>3.0-SNAPSHOT</latest>", "<release>2.5</release>") {
			t.Fatalf("the merged document: %d %q, want the versions %v", a.Status, a.Body, want)
		}
		if s := e.get(all, mavenstub.DocumentPath(group, "lib", "")+".sha1"); s.Status != http.StatusOK || string(s.Body) != sha1Hex(a.Body) {
			t.Errorf("the merged document's .sha1: %d %q, want the SHA-1 of its bytes", s.Status, s.Body)
		}
		for _, g := range []string{group, longGroup} { // a name's length changes nothing (R-REPO-023)
			doc := mavenstub.DocumentPath(g, "claimed", "")
			before := e.requests(doc)
			if a := e.get(all, doc); a.Status != http.StatusOK || !slices.Equal(listed(a.Body), []string{"1.0"}) {
				t.Errorf("the document of a claimed artifact: %d %q, want the local member's 1.0 alone", a.Status, a.Body)
			}
			if n := e.requests(doc) - before; n != 0 {
				t.Errorf("the remote member asked the stub %d times for %s:claimed, which the local member claims", n, g)
			}
		}
		status(t, e.get(all, mavenstub.DocumentPath(group, "none", "")), http.StatusNotFound, "")
	})

	t.Run("R-MVN-016 a group's document takes each plugin prefix from the first member that names it", func(t *testing.T) {
		e := e.at(t)
		a := e.get(all, "org/acme/maven-metadata.xml")
		if a.Status != http.StatusOK || !has(string(a.Body), "<prefix>acme</prefix>", "<artifactId>acme-maven-plugin</artifactId>",
			"<prefix>up</prefix>", "<artifactId>up-maven-plugin</artifactId>") || strings.Contains(string(a.Body), "remote-acme-maven-plugin") {
			t.Errorf("the merged group document: %d %q", a.Status, a.Body)
		}
	})

	t.Run("R-MVN-016 a snapshot version's document and its base-version name come whole from the first member that has it", func(t *testing.T) {
		e := e.at(t)
		a := e.get(all, mavenstub.DocumentPath(group, "lib", "2.1-SNAPSHOT"))
		if a.Status != http.StatusOK || !has(string(a.Body), "2.1-"+localStamp+"-1") || strings.Contains(string(a.Body), upStamp) {
			t.Errorf("the snapshot document of the local member's version: %d %q", a.Status, a.Body)
		}
		if a := e.get(all, "org/acme/lib/2.1-SNAPSHOT/lib-2.1-SNAPSHOT.jar"); a.Status != http.StatusOK || !bytes.Equal(a.Body, mavenstub.JAR("lib local build 1")) {
			t.Errorf("the base-version name of the local member's snapshot: %d %q", a.Status, a.Body)
		}
		if n := e.requests(mavenstub.DocumentPath(group, "lib", "2.1-SNAPSHOT")); n != 0 {
			t.Errorf("the stub was asked %d times for a snapshot the local member has", n)
		}
		a = e.get(all, mavenstub.DocumentPath(group, "lib", "3.0-SNAPSHOT"))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, mavenstub.SnapshotDocument(group, "lib", "3.0-SNAPSHOT", upStamp, 3, "jar", "pom")) {
			t.Errorf("the snapshot document of the remote member: %d %q, want the upstream's as written", a.Status, a.Body)
		}
		if a := e.get(all, "org/acme/lib/3.0-SNAPSHOT/lib-3.0-SNAPSHOT.jar"); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, mavenstub.JAR("lib upstream build 3.0-"+upStamp+"-3")) {
			t.Errorf("the base-version name of the remote member's snapshot: %d %q", a.Status, a.Body)
		}
	})

	t.Run("R-MVN-016 R-MVN-017 a file comes from the first member that has it, its POM as stored", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(all, mavenstub.Path(group, "lib", "1.0", "1.0", "jar")); a.Status != http.StatusOK || !bytes.Equal(a.Body, mavenstub.JAR("lib 1.0 local")) {
			t.Errorf("the local member's JAR: %d %q", a.Status, a.Body)
		}
		jar, pom := mavenstub.Path(group, "lib", "2.0", "2.0", "jar"), mavenstub.Path(group, "lib", "2.0", "2.0", "pom")
		if a := e.get(all, jar); a.Status != http.StatusOK || !bytes.Equal(a.Body, mavenstub.JAR("lib 2.0")) {
			t.Errorf("the remote member's JAR: %d %q", a.Status, a.Body)
		}
		if a := e.get(all, pom); a.Status != http.StatusOK || !bytes.Equal(a.Body, mavenstub.POM(group, "lib", "2.0")) {
			t.Errorf("the remote member's POM: %d %q, want the upstream's bytes", a.Status, a.Body)
		}
		if a := e.get(all, jar+".sha1"); a.Status != http.StatusOK || string(a.Body) != sha1Hex(mavenstub.JAR("lib 2.0")) {
			t.Errorf("the remote member's JAR's .sha1: %d %q", a.Status, a.Body)
		}
		for _, p := range []string{jar, jar + ".sha1"} {
			if n := e.requests(p); n != 1 {
				t.Errorf("the stub was asked for %s %d times, want once", p, n)
			}
		}
		if a := e.get(all, mavenstub.Path(group, "lib", "1.0", "1.0", "jar")+".sha1"); a.Status != http.StatusOK || string(a.Body) != sha1Hex(mavenstub.JAR("lib 1.0 local")) {
			t.Errorf("the local member's JAR's .sha1: %d %q", a.Status, a.Body)
		}
	})

	t.Run("R-MVN-005 a member that does not take the kind of version of the path is skipped", func(t *testing.T) {
		e := e.at(t)
		a := e.get(ro, mavenstub.DocumentPath(group, "lib", ""))
		if want := []string{"1.0", "1.5", "2.0", "2.1-SNAPSHOT", "2.5"}; a.Status != http.StatusOK || !slices.Equal(listed(a.Body), want) {
			t.Errorf("the document over a remote of releases: %d %q, want %v", a.Status, a.Body, want)
		}
		// The folder of 3.0-SNAPSHOT can also be read as an artifact's, which the remote of releases asks its upstream for as it does
		// when it is addressed itself; the snapshot it names is not taken, and no build of it is asked for.
		before := e.requests(upBuild)
		status(t, e.get(ro, mavenstub.DocumentPath(group, "lib", "3.0-SNAPSHOT")), http.StatusNotFound, "")
		status(t, e.get(ro, upBuild), http.StatusNotFound, "")
		if n := e.requests(upBuild) - before; n != 0 {
			t.Errorf("the remote of releases asked the stub %d times for a snapshot's build", n)
		}
	})

	t.Run("R-MVN-016 a caller who may not fill the remote member sees what it stored", func(t *testing.T) {
		e := e.at(t)
		a := e.do(http.MethodGet, all, mavenstub.DocumentPath(group, "lib", ""), e.carol, nil)
		// The remote stored 2.0's POM and JAR, and of 3.0-SNAPSHOT a build's JAR alone: a version counts as stored by its POM, its lead
		// file, and not by its JAR (Q-MVN-38), so the artifact's document lists 2.0 and not 3.0-SNAPSHOT, whose snapshot document still
		// names the JAR.
		if want := []string{"1.0", "1.5", "2.0", "2.1-SNAPSHOT"}; a.Status != http.StatusOK || !slices.Equal(listed(a.Body), want) {
			t.Errorf("carol's document: %d %q, want %v: the local member's versions and the ones the remote stored", a.Status, a.Body, want)
		}
		a = e.do(http.MethodGet, all, mavenstub.DocumentPath(group, "lib", "3.0-SNAPSHOT"), e.carol, nil)
		if a.Status != http.StatusOK || !has(string(a.Body), "3.0-"+upStamp+"-3", "<extension>jar</extension>") || strings.Contains(string(a.Body), "<extension>pom</extension>") {
			t.Errorf("carol's snapshot document: %d %q, want the build's JAR the remote stored and no POM", a.Status, a.Body)
		}
		a = e.do(http.MethodGet, all, "org/acme/maven-metadata.xml", e.carol, nil)
		if a.Status != http.StatusOK || !has(string(a.Body), "<prefix>acme</prefix>") || strings.Contains(string(a.Body), "up-maven-plugin") {
			t.Errorf("carol's group document: %d %q, want the local member's plugin alone", a.Status, a.Body)
		}
		status(t, e.do(http.MethodGet, all, mavenstub.Path(group, "lib", "2.5", "2.5", "jar"), e.carol, nil), http.StatusNotFound, "")
		if n := e.requests(mavenstub.Path(group, "lib", "2.5", "2.5", "jar")); n != 0 {
			t.Errorf("carol's read made the remote member ask the stub %d times", n)
		}
	})
	t.Run("R-MVN-4900 the archetype catalogue lists each member's part, as each caller can fetch it", func(t *testing.T) {
		e := e.at(t)
		const catalogue = "archetype-catalog.xml"
		if a := e.do(http.MethodPut, all, mavenstub.Path(group, "starter", "1.0", "1.0", "jar"), e.admin, archetypeJAR(t)); a.Status != http.StatusCreated {
			t.Fatalf("the archetype's deploy: %d %q", a.Status, a.Body)
		}
		// The upstream lists claimed 9.9, other 1.0, starter 2.0 and starter 1.0: the local member claims the first and has the last.
		for _, c := range []struct {
			who, repo, token string
			want             []string
		}{
			{"the administrator", all, e.admin, []string{"starter 1.0", "other 1.0 up", "starter 2.0 up"}},
			{"carol, who may not fill the remote", all, e.carol, []string{"starter 1.0"}},
			{"dan, who reads one package", all, e.dan, []string{"starter 1.0", "starter 2.0 up"}},
			{"dan on the remote itself", remote, e.dan, []string{"starter 2.0 up", "starter 1.0 up"}},
		} {
			a := e.do(http.MethodGet, c.repo, catalogue, c.token, nil)
			if a.Status != http.StatusOK || !slices.Equal(archetypesOf(t, a.Body), c.want) {
				t.Errorf("%s: %d %s, want %v", c.who, a.Status, a.Body, c.want)
			}
			if s := e.do(http.MethodGet, c.repo, catalogue+".sha1", c.token, nil); s.Status != http.StatusOK || string(s.Body) != sha1Hex(a.Body) {
				t.Errorf("%s: the .sha1 is %d %q, want the digest of the bytes served", c.who, s.Status, s.Body)
			}
		}
		if n := e.requests(catalogue); n != 1 {
			t.Errorf("the stub was asked for the catalogue %d times, want once in 600 s", n)
		}
	})
	// Last, since the stub's failures count against the remote member's circuit.
	t.Run("R-MVN-016 a group's document says that a member could not be asked", func(t *testing.T) {
		e := e.at(t)
		if a := e.do(http.MethodPut, all, mavenstub.Path("org.other", "other-maven-plugin", "1.0", "1.0", "jar"), e.admin, pluginJAR(t, "other")); a.Status != http.StatusCreated {
			t.Fatalf("the plugin's deploy: %d %q", a.Status, a.Body)
		}
		e.stub.Fail("org/other/maven-metadata.xml")
		a := e.get(all, "org/other/maven-metadata.xml")
		if a.Status != http.StatusOK || !has(string(a.Body), "<prefix>other</prefix>") {
			t.Fatalf("the group's document without the remote member: %d %q, want the local member's plugin", a.Status, a.Body)
		}
		if cs := a.Header.Get("Cache-Status"); !strings.Contains(cs, "detail=partial") {
			t.Errorf("Cache-Status = %q, want the partial mark", cs)
		}
	})
}

// archetypesOf are a catalogue's entries as "<artifact> <version>[ <description>]", in its order.
func archetypesOf(t *testing.T, body []byte) []string {
	t.Helper()
	var c struct {
		Archetypes []struct {
			ArtifactID  string `xml:"artifactId"`
			Version     string `xml:"version"`
			Description string `xml:"description"`
		} `xml:"archetypes>archetype"`
	}
	if err := xml.Unmarshal(body, &c); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	var out []string
	for _, a := range c.Archetypes {
		out = append(out, strings.TrimSpace(a.ArtifactID+" "+a.Version+" "+a.Description))
	}
	return out
}
