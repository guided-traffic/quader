//go:build integration

package mavenlocal

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The endpoint with exposure rules of R-MVN-024: customers, with a listener and a host of its own, which accepts the tokens bound to
// it (R-EP-010).
const (
	customersHost     = "maven.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// comPOM is the POM of com.acme:<artifact> at version v with a packaging, a few hundred bytes.
func comPOM(artifact, v, packaging string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>com.acme</groupId>
  <artifactId>` + artifact + `</artifactId>
  <version>` + v + `</version>
  <packaging>` + packaging + `</packaging>
</project>
`)
}

// prefixJAR is a plugin's JAR of about 300 bytes whose descriptor names the goal prefix.
func prefixJAR(t *testing.T, prefix string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("META-INF/maven/plugin.xml")
	if err == nil {
		_, err = w.Write([]byte("<plugin><goalPrefix>" + prefix + "</goalPrefix></plugin>"))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// anEndpointServesOnlyWhatItsRuleAdmits: a rule on customers over the packages com.acme:*, without com.acme:*-internal and
// com.acme:secret-*, with the range [2.0,) and no pre-releases, lists 2.0 alone in com.acme:sdk's document (not 1.0, 2.1-rc1 or
// 3.0-SNAPSHOT) with the checksum of the filtered bytes; serves 2.0's JAR; answers a hidden file with the bytes of a missing one;
// answers 404 for the hidden snapshot version's document and base-version name and for an excluded artifact's document; and names the
// one admitted plugin in the group's document, whose folder's artifact com:acme the rule does not name (Q-MVN-53). The default endpoint lists everything (R-MVN-024, R-EP-013, R-EP-018). About thirty
// requests of files below 400 bytes.
func anEndpointServesOnlyWhatItsRuleAdmits(t *testing.T, e *env) {
	const sdk = "com/acme/sdk/"
	for p, body := range map[string][]byte{
		sdk + "1.0/sdk-1.0.pom":                                        comPOM("sdk", "1.0", "jar"),
		sdk + "1.0/sdk-1.0.jar":                                        []byte("PK\x03\x04 sdk 1.0"),
		sdk + "2.0/sdk-2.0.pom":                                        comPOM("sdk", "2.0", "jar"),
		sdk + "2.0/sdk-2.0.jar":                                        []byte("PK\x03\x04 sdk 2.0"),
		sdk + "2.1-rc1/sdk-2.1-rc1.pom":                                comPOM("sdk", "2.1-rc1", "jar"),
		sdk + "3.0-SNAPSHOT/sdk-3.0-20261213.101500-1.pom":             comPOM("sdk", "3.0-SNAPSHOT", "jar"),
		"com/acme/sdk-internal/2.0/sdk-internal-2.0.pom":               comPOM("sdk-internal", "2.0", "jar"),
		"com/acme/acme-maven-plugin/2.0/acme-maven-plugin-2.0.pom":     comPOM("acme-maven-plugin", "2.0", "maven-plugin"),
		"com/acme/acme-maven-plugin/2.0/acme-maven-plugin-2.0.jar":     prefixJAR(t, "acme"),
		"com/acme/secret-maven-plugin/2.0/secret-maven-plugin-2.0.pom": comPOM("secret-maven-plugin", "2.0", "maven-plugin"),
		"com/acme/secret-maven-plugin/2.0/secret-maven-plugin-2.0.jar": prefixJAR(t, "secret"),
	} {
		status(t, e.put(e.tokA, p, body), http.StatusCreated, "")
	}

	sa := e.st.ServiceAccount("customer-acme")
	e.st.Policy("maven-customer", []string{"read"}, []string{repo}, sa)
	tok := e.st.Token(sa, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
	rule := fmt.Sprintf(`{"name":"acme-2","repository":%q,"packages":{"include":["com.acme:*"],"exclude":["com.acme:*-internal","com.acme:secret-*"]},`+
		`"paths":{"include":[],"exclude":[]},"versions":{"include":[],"exclude":[],"range":"[2.0,)"},"prereleases":false}`,
		project+"/"+repo)
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.tokAdmin, rule)
	if a.Status != http.StatusCreated {
		t.Fatalf("create the rule: %d %s", a.Status, a.Body)
	}
	epoch := a.Header.Get("Quader-Authz-Epoch")
	customers := func(p string) testenv.Answer {
		t.Helper()
		return e.customers(tok, base+p, "Quader-Authz-Min-Epoch", epoch)
	}
	doc := func(a testenv.Answer) document {
		t.Helper()
		var d document
		if a.Status != http.StatusOK {
			t.Fatalf("a document: %d %q", a.Status, a.Body)
		}
		if err := xml.Unmarshal(a.Body, &d); err != nil {
			t.Fatalf("%v\n%s", err, a.Body)
		}
		return d
	}

	t.Run("the artifact's document lists the versions the rule admits", func(t *testing.T) {
		e := e.at(t)
		got := customers(sdk + "maven-metadata.xml")
		d := doc(got)
		if !slices.Equal(d.Versioning.Versions, []string{"2.0"}) || d.Versioning.Latest != "2.0" || d.Versioning.Release != "2.0" {
			t.Fatalf("on customers: %+v, want 2.0 alone", d.Versioning)
		}
		if s := customers(sdk + "maven-metadata.xml.sha1"); s.Status != http.StatusOK || !bytes.Equal(s.Body, sha1Hex(got.Body)) {
			t.Fatalf("its .sha1 on customers: %d %q, want the SHA-1 of the filtered bytes", s.Status, s.Body)
		}
		all := e.read(t, sdk+"maven-metadata.xml")
		if !slices.Equal(all.Versioning.Versions, []string{"1.0", "2.0", "2.1-rc1", "3.0-SNAPSHOT"}) {
			t.Fatalf("on the default endpoint: %v", all.Versioning.Versions)
		}
	})

	t.Run("a hidden file answers as a missing one", func(t *testing.T) {
		if a := customers(sdk + "2.0/sdk-2.0.jar"); a.Status != http.StatusOK || string(a.Body) != "PK\x03\x04 sdk 2.0" {
			t.Fatalf("2.0's JAR on customers: %d %q", a.Status, a.Body)
		}
		missing := customers(sdk + "9.9/sdk-9.9.jar")
		status(t, missing, http.StatusNotFound, "not_found")
		for _, p := range []string{
			sdk + "1.0/sdk-1.0.jar", sdk + "1.0/sdk-1.0.jar.sha1", sdk + "2.1-rc1/sdk-2.1-rc1.pom",
			sdk + "3.0-SNAPSHOT/sdk-3.0-20261213.101500-1.pom", sdk + "3.0-SNAPSHOT/sdk-3.0-SNAPSHOT.pom",
			sdk + "3.0-SNAPSHOT/maven-metadata.xml", "com/acme/sdk-internal/maven-metadata.xml",
		} {
			if a := customers(p); a.Status != http.StatusNotFound || !bytes.Equal(a.Body, missing.Body) {
				t.Errorf("%s on customers: %d %q, want the missing file's 404 %q", p, a.Status, a.Body, missing.Body)
			}
		}
	})

	t.Run("the group's document names the plugins the rule admits", func(t *testing.T) {
		e := e.at(t)
		prefixes := func(d document) []string {
			var out []string
			for _, p := range d.Plugins {
				out = append(out, p.Prefix)
			}
			return out
		}
		if got := prefixes(doc(customers("com/acme/maven-metadata.xml"))); !slices.Equal(got, []string{"acme"}) {
			t.Fatalf("the prefixes on customers: %v, want acme alone", got)
		}
		if got := prefixes(e.read(t, "com/acme/maven-metadata.xml")); !slices.Equal(got, []string{"acme", "secret"}) {
			t.Fatalf("the prefixes on the default endpoint: %v", got)
		}
	})
}

// customers sends a GET to the customers endpoint with a token as the password of a Basic header and the headers of kv in pairs.
func (e *env) customers(token, p string, kv ...string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+e.r.Addr("customers")+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.SetBasicAuth("deployer", token)
	for i := 0; i+1 < len(kv); i += 2 {
		req.Header.Set(kv[i], kv[i+1])
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}
