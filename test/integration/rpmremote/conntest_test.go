//go:build integration

package rpmremote

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rpmstub"
)

// stage is a stage of a connection test's result.
type stage struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	Facts  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"facts"`
	Exchange *struct {
		URL    string `json:"url"`
		Status int    `json:"status"`
	} `json:"exchange"`
}

// fact is the value of a fact of the stage, "" without it.
func (s stage) fact(name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// signatureOf reads the stage Signature of a connection test's stream, whose event done carries the whole result (R-UI-288).
func signatureOf(t *testing.T, a testenv.Answer) stage {
	t.Helper()
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		t.Fatalf("the connection test: %d %s", a.Status, a.Body)
	}
	for _, s := range res.Stages {
		if s.Name == "signature" {
			return s
		}
	}
	t.Fatalf("no stage signature: %s", a.Body)
	return stage{}
}

// connectionTest is R-RPM-018's case of the stub: the unsaved test of a remote of the stub's root reads its repomd.xml and
// repomd.xml.asc and verifies them with the key a, names that key, and refuses the key b with the signature's request as the stage's
// last request (Q-ARCH-1339). Three tests, each two requests to the stub of about 2 KB together.
func connectionTest(e *env) {
	t := e.t
	unsaved := func(keys ...string) stage {
		var text strings.Builder
		for _, k := range keys {
			text.WriteString(e.stub.KeyArmored(k))
		}
		return signatureOf(t, e.api(http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", map[string]any{
			"format": "rpm", "remote": map[string]any{"url": e.srv.URL + "/" + rpmstub.Root + "/"},
			"settings": map[string]any{"upstreamKeys": text.String()},
		}))
	}
	if s := unsaved("b", "a"); s.State != "passed" || s.fact("signedBy") != rpmstub.UserID("a") ||
		s.fact("upstreamKeys") != "2" || s.fact("request") != "GET "+e.srv.URL+"/"+repoMD+".asc" {
		t.Errorf("the right key: %+v", s)
	}
	if s := unsaved("b"); s.State != "failed" || s.Reason != "rpm_upstream_signature_invalid" || s.Exchange == nil ||
		!strings.HasSuffix(s.Exchange.URL, "/repomd.xml.asc") {
		t.Errorf("another key: %+v", s)
	}
	if s := unsaved(); s.State != "passed" || s.fact("upstreamKeys") != "none" {
		t.Errorf("no keys: %+v", s)
	}
}
