package bastionmain

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
)

// The families the default endpoint serves on an api and on a packages replica, as httpserver.Endpoint.ServesRequest answers them
// (TestR_ARCH_001_ServesRequestFollowsTheEffectiveSurface): api holds the management API, packages the package families.
func servesOnAPI(p string) bool {
	return !strings.HasPrefix(p, "/files/") && !strings.HasPrefix(p, "/v2") &&
		(!strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/api/v1/"))
}

func servesOnPackages(p string) bool { return !strings.HasPrefix(p, "/api/v1/") }

// TestR_BAS_008_TheRecognitionAsksWhetherTheEndpointServesTheFamily: an interface call is recognized only where the management API
// is served, and a forward passes the backstop only where its package family is served; elsewhere the request answers as a path
// without a route does, so the answers tell no replica's role (R-ARCH-005).
func TestR_BAS_008_TheRecognitionAsksWhetherTheEndpointServesTheFamily(t *testing.T) {
	interfaceCall := func() *http.Request {
		return forwarded(iface.PathPrefix+"check", "Authorization", "Bearer "+tokValid, iface.HeaderInterface, version())
	}
	forward := func() *http.Request {
		return forwarded("/files/web/files-local/a.zip", iface.HeaderAuthorization, "Bearer "+tokValid, iface.HeaderInterface, version())
	}
	t.Run("R-BAS-008 an interface call on packages stays an ordinary request with its credential", func(t *testing.T) {
		tokens := &fakeTokens{}
		w, seen := run(t, RecognizeOptions{Tokens: tokens, Serves: servesOnPackages}, interfaceCall())
		if seen == nil {
			t.Fatalf("refused: %d %s", w.Code, w.Body)
		}
		if _, ok := RecognitionFrom(seen.Context()); ok || tokens.calls != 0 || seen.Header.Get("Authorization") != "Bearer "+tokValid {
			t.Errorf("recognized %v, lookups %d, Authorization %q", ok, tokens.calls, seen.Header.Get("Authorization"))
		}
		if w.Header().Get(iface.HeaderInterface) != "" {
			t.Error("an ordinary request was answered with Quader-Bastion-Interface")
		}
	})
	t.Run("R-BAS-008 an interface call on api is recognized", func(t *testing.T) {
		_, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}, Serves: servesOnAPI}, interfaceCall())
		if seen == nil {
			t.Fatal("the interface call was refused")
		}
		if rec, ok := RecognitionFrom(seen.Context()); !ok || !rec.Route {
			t.Fatal("the interface call was not recognized")
		}
	})
	t.Run("R-BAS-014 a forward of a package family on api answers the backstop's 404", func(t *testing.T) {
		w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}, Serves: servesOnAPI}, forward())
		if seen != nil || w.Code != http.StatusNotFound || problem(t, w)["code"] != errs.CodeNotFound {
			t.Fatalf("%d %s, reached the stages behind: %v", w.Code, w.Body, seen != nil)
		}
	})
	t.Run("R-BAS-014 a forward of a package family on packages passes", func(t *testing.T) {
		w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}, Serves: servesOnPackages}, forward())
		if seen == nil {
			t.Fatalf("refused: %d %s", w.Code, w.Body)
		}
	})
}
