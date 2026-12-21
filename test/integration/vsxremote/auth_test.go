//go:build integration

package vsxremote

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// Integration, area vsxremote: a read with a Bearer token, without one, with one that is not a token, and of a repository at the public
// level (R-VSX-006). A refused read is Open VSX's JSON with the platform's code and the challenge code-server answers; the upstream is not
// asked for it.
func TestR_VSX_006_AReadTakesABearerTokenOrThePublicLevel(t *testing.T) {
	e := newEnv(t)
	spec := vsxtest.Spec{Namespace: "acme", Name: "auth", Version: "1.0.0"}
	e.stub.Add("hub", vsxstub.Version{Spec: spec, Published: published})

	t.Run("without a token and with a wrong one a private remote answers 401 with the Bearer challenge", func(t *testing.T) {
		e := e.at(t)
		for token, code := range map[string]string{"": "unauthenticated", "not-a-token": "invalid_token"} {
			a := e.get(remote, spec.VSIXPath(), token)
			e.refused(a, "the token "+token, http.StatusUnauthorized, code)
			if a.Header.Get("WWW-Authenticate") == "" {
				t.Errorf("the token %q: no challenge", token)
			}
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("a refused read asked the upstream %d times", n)
		}
	})

	t.Run("a Bearer token with read reads, and the public level reads without one", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(remote, spec.VSIXPath(), e.alice); a.Status != http.StatusOK {
			t.Errorf("with the token: %d %.300s", a.Status, a.Body)
		}
		if a := e.get(public, spec.VSIXPath(), ""); a.Status != http.StatusOK {
			t.Errorf("the public remote without a token: %d %.300s", a.Status, a.Body)
		}
	})
}
