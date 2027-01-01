//go:build integration

package rpmremote

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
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
	Offer *struct {
		Setting string `json:"setting"`
		Value   string `json:"value"`
		Facts   []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"facts"`
	} `json:"offer"`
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

// signatureOf reads the stage Signature of a connection test's stream.
func signatureOf(t *testing.T, a testenv.Answer) stage {
	t.Helper()
	return stageOf(t, a, "signature")
}

// stageOf reads the stage name of a connection test's stream, whose event done carries the whole result (R-UI-288).
func stageOf(t *testing.T, a testenv.Answer, name string) stage {
	t.Helper()
	_, done, ok := strings.Cut(string(a.Body), "event: done\ndata: ")
	var res struct{ Stages []stage }
	if a.Status != http.StatusOK || !ok || json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res) != nil {
		t.Fatalf("the connection test: %d %s", a.Status, a.Body)
	}
	for _, s := range res.Stages {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no stage %s: %s", name, a.Body)
	return stage{}
}

// connectionTest is R-RPM-018's case of the stub: the unsaved test of a remote of the stub's root reads its repomd.xml and
// repomd.xml.asc and verifies them with the key a, names that key, and refuses the key b with the signature's request as the stage's
// last request (Q-ARCH-1339); without keys it fails with rpm_upstream_keys_missing and offers the key a of repomd.xml.key for
// rpm.upstreamKeys (Q-RPM-94, Q-RPM-95). A form whose only key has expired is tested, not refused: the stage names the key (Q-RPM-1873).
// The test of a tree's top asks repomd.xml, and the package list it names (Q-RPM-99680), in the folder its path names, and refuses a path that names another file (Q-RPM-27630).
// Six tests, one refused before a request, each two or three requests to the stub of about 3 KB together.
func connectionTest(e *env) {
	t := e.t
	withText := func(text string) stage {
		return signatureOf(t, e.api(http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", map[string]any{
			"format": "rpm", "remote": map[string]any{"url": e.srv.URL + "/" + rpmstub.Root + "/"},
			"settings": map[string]any{"upstreamKeys": text},
		}))
	}
	unsaved := func(keys ...string) stage {
		var text strings.Builder
		for _, k := range keys {
			text.WriteString(e.stub.KeyArmored(k))
		}
		return withText(text.String())
	}
	if s := unsaved("b", "a"); s.State != "passed" || s.fact("signedBy") != rpmstub.UserID("a") ||
		s.fact("upstreamKeys") != "2" || s.fact("request") != "GET "+e.srv.URL+"/"+repoMD+".asc" {
		t.Errorf("the right key: %+v", s)
	}
	if s := unsaved("b"); s.State != "failed" || s.Reason != "rpm_upstream_signature_invalid" || s.Exchange == nil ||
		!strings.HasSuffix(s.Exchange.URL, "/repomd.xml.asc") {
		t.Errorf("another key: %+v", s)
	}
	expired := openpgptest.PublicOf(t, "Vendor 2022", "keys@example.com", time.Now().Add(-1000*24*time.Hour), 365*24*time.Hour)
	if s := withText(expired); s.State != "failed" || s.Reason != "upstream_keys_expired" || s.fact("expiredKey") != "Vendor 2022 <keys@example.com>" {
		t.Errorf("a key that has expired: %+v", s)
	}
	s := unsaved()
	if s.State != "failed" || s.Reason != "rpm_upstream_keys_missing" || s.fact("upstreamKeys") != "none" || s.Offer == nil ||
		s.Offer.Setting != "/rpm/upstreamKeys" || !strings.Contains(s.Offer.Value, "BEGIN PGP PUBLIC KEY BLOCK") {
		t.Fatalf("no keys: %+v", s)
	}
	offered := map[string]string{}
	for _, f := range s.Offer.Facts {
		offered[f.Name] = f.Value
	}
	if offered["offeredKey"] != rpmstub.UserID("a") || !strings.EqualFold(offered["fingerprint"], e.stub.Fingerprint("a")) {
		t.Errorf("the offered key: %v", offered)
	}
	top := func(path string) testenv.Answer {
		return e.api(http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", map[string]any{
			"format": "rpm", "remote": map[string]any{"url": e.srv.URL + "/"}, "path": path,
			"settings": map[string]any{"upstreamKeys": e.stub.KeyArmored("a")},
		})
	}
	below := top(repoMD)
	if s := signatureOf(t, below); s.State != "passed" || s.fact("request") != "GET "+e.srv.URL+"/"+repoMD+".asc" {
		t.Errorf("a folder below the tree's top: %+v", s)
	}
	if s := stageOf(t, below, "packageList"); s.State != "passed" || s.fact("size") == "" || s.fact("checkedAgainst") != "" ||
		!strings.HasPrefix(s.fact("request"), "GET "+e.srv.URL+"/"+rpmstub.Root+"/repodata/") {
		t.Errorf("the package list of a folder below the tree's top: %+v", s)
	}
	if a := top(rpmstub.Root); a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), `"pointer":"/path"`) {
		t.Errorf("a path without repodata/repomd.xml: %d %s, want 422 at /path", a.Status, a.Body)
	}
}
