package vsx

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
)

// ovsxHeaderRelease is ovsx 1.5.0's MIN_TOKEN_HEADER_REGISTRY_VERSION: a registry whose api/version names this release or a later one
// gets the token in the Authorization header alone, every other one also as ?token= [V-doc] registry.ts tokenQuery.
const ovsxHeaderRelease = "1.3.0"

// TestR_VSX_027_TheVersionIsOneConstantAnswerThatTakesTheTokenInTheHeader: api/version is a constant answer (Q-VSX-110), so the
// dispatcher gives it before the repository is looked up and the authentication stage reads no credential of it (ADR-907); it names a
// release ovsx sends its token to in the header alone, and nothing else: a local with the CI exchange and a remote get the same bytes.
func TestR_VSX_027_TheVersionIsOneConstantAnswerThatTakesTheTokenInTheHeader(t *testing.T) {
	f := New()
	route, _, err := f.Match(http.MethodGet, pathVersion)
	if err != nil || route.Name != routeVersion || route.Constant == nil || route.Handler != nil {
		t.Fatalf("api/version matches %+v (%v), want the constant route %s", route, err, routeVersion)
	}
	if route.Constant.ContentType != mediaJSON {
		t.Errorf("the content type %q", route.Constant.ContentType)
	}
	var answer map[string]any
	if err := json.Unmarshal([]byte(route.Constant.Body), &answer); err != nil || len(answer) != 1 {
		t.Fatalf("the body %s (%v), want one member, the version", route.Constant.Body, err)
	}
	got, err := version.Parse(answer["version"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if version.Compare(got, mustVersion(t, ovsxHeaderRelease)) < 0 {
		t.Errorf("api/version names %s, below %s: ovsx would add its token to the query", got, ovsxHeaderRelease)
	}
	if err := formats.Validate(f); err != nil {
		t.Errorf("Register refuses the format: %v", err)
	}
	local := localOptions()
	local.TrustedPublishing = &fakeTrusted{}
	for name, o := range map[string]formattest.HostOptions{"local": local, "remote": remoteOptions()} {
		resp, err := formattest.NewHost(f, o).Serve(context.Background(), http.MethodGet, pathVersion, nil, false)
		if err != nil || resp.Code != http.StatusOK || resp.Body.String() != route.Constant.Body {
			t.Errorf("%s: %v %v, want the constant %s", name, resp, err, route.Constant.Body)
		}
	}
	if q := f.Descriptor().QueryCredential; q != "token" {
		t.Errorf("the query credential %q, want ovsx's token (Q-VSX-112)", q)
	}
}

func mustVersion(t *testing.T, s string) version.Version {
	t.Helper()
	v, err := version.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
