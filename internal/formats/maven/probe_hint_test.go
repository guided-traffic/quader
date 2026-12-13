package maven

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_MVN_015_TheHintTellsAWebSiteFromAMavenRepository: a web site's page answered with success gives the hint that a Maven
// repository's URL is its root folder, an absence (Maven Central's own 404 is a page) the hint that the address is not that folder or the
// repository mirrors nothing of Maven Central; a document, a refusal and a server's failure give none (R-MVN-015, ADR-329). Microseconds;
// bodies of a few dozen bytes.
func TestR_MVN_015_TheHintTellsAWebSiteFromAMavenRepository(t *testing.T) {
	const probe = "https://example.com/org/apache/maven/apache-maven/maven-metadata.xml"
	page := []byte("<!DOCTYPE html><html><body>Our company</body></html>")
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"a web site", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/html; charset=utf-8", Body: page}, HintRepositoryExpected},
		{"a page without a media type", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, Body: page}, HintRepositoryExpected},
		{"an absence as Maven Central answers it", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintProbeAbsent},
		{"a 410", formats.ProbeAnswer{Address: probe, Status: http.StatusGone, ContentType: "text/plain", Body: []byte("gone")}, HintProbeAbsent},
		{"the document", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/xml", Body: []byte("<metadata><versioning/></metadata>")}, ""},
		{"a refusal", formats.ProbeAnswer{Address: probe, Status: http.StatusUnauthorized, ContentType: "text/html", Body: page}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: probe, Status: http.StatusBadGateway, ContentType: "text/html", Body: page}, ""},
	}
	for _, c := range cases {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		switch {
		case c.code == "" && ok:
			t.Errorf("%s: hint %+v, want none", c.name, h)
		case c.code != "" && (!ok || h.Code != c.code || !strings.HasPrefix(h.Message, probe+" ") || len(h.Message) <= len(probe)+1):
			t.Errorf("%s: hint %+v %v, want %s with a sentence that names the address", c.name, h, ok, c.code)
		}
	}
}
