//go:build integration

package mavenlocal

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// theArchetypeCatalogue: a repository without an archetype has no archetype-catalog.xml; an archetype's JAR deployed after its POM is
// listed with the POM's description, a snapshot version of two builds once; the catalogue has the checksum files and the ETag of its
// bytes; a reader of one package is shown its archetypes alone, a caller without credentials is challenged; a client's own catalogue is
// refused with 400 invalid_path; a deleted JAR leaves the list (R-MVN-4900). About fifteen requests of files below 400 bytes.
func theArchetypeCatalogue(t *testing.T, e *env) {
	const catalogue = "archetype-catalog.xml"
	status(t, e.get(e.tokC, catalogue), http.StatusNotFound, "not_found")

	var jar bytes.Buffer
	z := zip.NewWriter(&jar)
	if _, err := z.Create("META-INF/maven/archetype-metadata.xml"); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	described := strings.Replace(string(pomOf("service", "1.0", "jar")), "</project>", "  <description>A service\n    of Acme</description>\n</project>", 1)
	const service, tool = "org/acme/service/1.0/service-1.0", "org/acme/starter/2.0-SNAPSHOT/starter-2.0-"
	for _, f := range []struct {
		path string
		body []byte
	}{
		{service + ".pom", []byte(described)},
		{service + ".jar", jar.Bytes()},
		{tool + "20261212.090000-1.jar", jar.Bytes()},
		{tool + "20261213.101500-2.jar", jar.Bytes()},
	} {
		status(t, e.put(e.tokA, f.path, f.body), http.StatusCreated, "")
	}
	e.read(t, catalogue) // its checksum files and the 304
	entries := func(token string) []string {
		t.Helper()
		var c struct {
			Archetypes []struct {
				GroupID     string `xml:"groupId"`
				ArtifactID  string `xml:"artifactId"`
				Version     string `xml:"version"`
				Description string `xml:"description"`
			} `xml:"archetypes>archetype"`
		}
		if err := xml.Unmarshal(e.get(token, catalogue).Body, &c); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, a := range c.Archetypes {
			out = append(out, strings.Join([]string{a.GroupID, a.ArtifactID, a.Version, a.Description}, "|"))
		}
		return out
	}
	if got, want := entries(e.tokC), []string{"org.acme|service|1.0|A service of Acme", "org.acme|starter|2.0-SNAPSHOT|"}; !slices.Equal(got, want) {
		t.Fatalf("the catalogue lists %q, want %q", got, want)
	}
	if got, want := entries(e.tokOne), []string{"org.acme|service|1.0|A service of Acme"}; !slices.Equal(got, want) {
		t.Fatalf("for a reader of org.acme:service the catalogue lists %q, want %q", got, want)
	}
	if a := e.get("", catalogue); a.Status != http.StatusUnauthorized || a.Header.Get("WWW-Authenticate") == "" {
		t.Fatalf("without credentials: %d %v, want the challenge", a.Status, a.Header)
	}
	status(t, e.put(e.tokA, catalogue, []byte("<archetype-catalog/>")), http.StatusBadRequest, "invalid_path")
	if a := e.send(http.MethodDelete, files+service+".jar", e.tokA, nil); a.Status != http.StatusNoContent {
		t.Fatalf("delete the JAR: %d %s", a.Status, a.Body)
	}
	if got, want := entries(e.tokC), []string{"org.acme|starter|2.0-SNAPSHOT|"}; !slices.Equal(got, want) {
		t.Fatalf("after the delete the catalogue lists %q, want %q", got, want)
	}
}
