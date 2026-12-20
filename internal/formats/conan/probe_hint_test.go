package conan

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_CONAN_020_TheHintNamesAWebPageAndARemoteWithoutRevisions: a web page at the ping, a success or a 404, and any answer of conan.io
// give the hint that ConanCenter's remote is another address; a 200 without X-Conan-Server-Capabilities that it is no Conan remote;
// capabilities without revisions that it may be a Conan 1 server; ConanCenter's own answer, a refusal, a plain 404 and a server's failure
// give none, and ConanCenter's answer names its capabilities as the stage's fact (R-CONAN-020, Q-CONAN-24). Unit, microseconds; bodies of
// a few dozen bytes.
func TestR_CONAN_020_TheHintNamesAWebPageAndARemoteWithoutRevisions(t *testing.T) {
	const ping = "https://conan.example.com/v1/ping"
	page := []byte("<!DOCTYPE html><html><body>ConanCenter</body></html>")
	// ConanCenter's ping [V-live 2026-12-20]: 200, no body, its capabilities in one header.
	center := http.Header{"X-Conan-Server-Capabilities": {"complex_search,checksum_deploy,revisions,matrix_params"}}
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"a site's page", formats.ProbeAnswer{Address: ping, Status: http.StatusOK, ContentType: "text/html; charset=utf-8", Body: page}, HintWebPage},
		{"a site's 404 page", formats.ProbeAnswer{Address: ping, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintWebPage},
		{"ConanCenter's site", formats.ProbeAnswer{Address: "https://conan.io/center/v1/ping", Status: http.StatusNotFound}, HintWebPage},
		{"a 200 without capabilities", formats.ProbeAnswer{Address: ping, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{}`)}, HintNoCapabilities},
		{"capabilities without revisions", formats.ProbeAnswer{Address: ping, Status: http.StatusOK, Header: http.Header{"X-Conan-Server-Capabilities": {"complex_search, checksum_deploy"}}}, HintNoRevisions},
		{"an empty capabilities header", formats.ProbeAnswer{Address: ping, Status: http.StatusOK, Header: http.Header{"X-Conan-Server-Capabilities": {""}}}, HintNoRevisions},
		{"ConanCenter's remote", formats.ProbeAnswer{Address: "https://center2.conan.io/v1/ping", Status: http.StatusOK, Header: center}, ""},
		{"revisions in a second header", formats.ProbeAnswer{Address: ping, Status: http.StatusOK, Header: http.Header{"X-Conan-Server-Capabilities": {"checksum_deploy", " revisions "}}}, ""},
		{"a refusal", formats.ProbeAnswer{Address: ping, Status: http.StatusUnauthorized}, ""},
		{"a plain 404", formats.ProbeAnswer{Address: ping, Status: http.StatusNotFound, ContentType: "application/json", Body: []byte(`{"errors":[]}`)}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: ping, Status: http.StatusBadGateway, ContentType: "text/html", Body: page}, ""},
	}
	for _, c := range cases {
		hint, ok := (remoteAdapter{}).ProbeHint(c.a)
		if ok != (c.code != "") || hint.Code != c.code {
			t.Errorf("%s: %+v %v, want the code %q", c.name, hint, ok, c.code)
		}
		if ok && hint.Message == "" {
			t.Errorf("%s: a hint without words", c.name)
		}
	}
	facts := (remoteAdapter{}).ProbeFacts(formats.ProbeAnswer{Status: http.StatusOK, Header: center})
	if len(facts) != 1 || facts[0].Name != factCapabilities || facts[0].Value != "complex_search, checksum_deploy, revisions, matrix_params" {
		t.Errorf("ConanCenter's facts: %+v", facts)
	}
	if facts := (remoteAdapter{}).ProbeFacts(formats.ProbeAnswer{Status: http.StatusOK}); facts != nil {
		t.Errorf("an answer without capabilities names %+v", facts)
	}
}
