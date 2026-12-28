package cargo

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// shadowContext is a remote of crates.io's index whose config.json is doc.
func shadowContext(t *testing.T, doc string) formats.RemoteContext {
	t.Helper()
	c, err := parseConfig([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return formats.RemoteContext{Upstream: &url.URL{Scheme: "https", Host: "index.crates.io", Path: "/"}, Discovery: c}
}

const (
	withAPI    = `{"dl":"https://static.crates.io/crates","api":"https://crates.io/"}`
	withoutAPI = `{"dl":"https://dl.example.com/crates"}`
)

// TestR_REPO_048_ANameWithTwoSeparatorsIsAlsoAskedOfTheAPI: a name with two _ can mix - and _, which no spelling of its index file shows,
// so the shadowing check's last document is the crate at the api of the upstream's config.json; a name with one _ has two spellings and
// asks no api. An upstream without an api has no address for it, which the engine reads as not served (R-CARGO-018, R-REPO-048).
// Microseconds, no data.
func TestR_REPO_048_ANameWithTwoSeparatorsIsAlsoAskedOfTheAPI(t *testing.T) {
	ra := remoteAdapter{}
	lookup := formats.Path{Path: "api/v1/crates/acme_core_util"}
	want := []formats.Path{{Path: "ac/me/acme-core-util"}, lookup}
	if got := ra.DocumentSpellings(formats.Path{Path: "ac/me/acme_core_util"}); !reflect.DeepEqual(got, want) {
		t.Errorf("the documents besides the index file: %v, want %v", got, want)
	}
	rc := shadowContext(t, withAPI)
	if p, n, ok := ra.ShadowProbe(rc, lookup); !ok || p != lookup || n <= 0 {
		t.Errorf("the probe of the crate: %v, %d bytes, %v; want its own answer read", p, n, ok)
	}
	req, err := ra.UpstreamRequest(context.Background(), rc, lookup, "")
	if err != nil || req.URL.String() != "https://crates.io/api/v1/crates/acme_core_util" || req.Method != http.MethodGet {
		t.Errorf("the request: %+v, %v", req, err)
	}
	if _, _, ok := ra.ShadowProbe(rc, formats.Path{Path: "ac/me/acme_core_util"}); ok {
		t.Error("an index file's status decides, its body was asked for")
	}
	none := shadowContext(t, withoutAPI)
	if _, _, ok := ra.ShadowProbe(none, lookup); ok {
		t.Error("an upstream without an api has no answer to read")
	}
	if _, err := ra.UpstreamRequest(context.Background(), none, lookup, ""); errs.KindOf(err) != errs.NotFound {
		t.Errorf("the request to an upstream without an api: %v, want not found", err)
	}
}

// TestR_REPO_048_TheAPIsAnswerNamesTheCrate: the api's answer is served when it holds the crate, in whatever spelling and case it was
// published, not served for a 404, a 410 and an api without the route, and undetermined for every answer that says neither (R-CARGO-018,
// R-REPO-048). Microseconds, answers of some bytes.
func TestR_REPO_048_TheAPIsAnswerNamesTheCrate(t *testing.T) {
	const served, not, open = formats.ShadowServed, formats.ShadowNotServed, formats.ShadowUndetermined
	rc, probe := shadowContext(t, withAPI), formats.Path{Path: "api/v1/crates/acme_core_util"}
	crate := `{"categories":[{"id":"x"}],"crate":{"id":"Acme-core_util","name":"Acme-core_util","max_version":"1.0.0"},"versions":[`
	for name, c := range map[string]struct {
		status int
		body   string
		cut    bool
		want   formats.ShadowVerdict
	}{
		"the crate under its own spelling":        {200, crate + `]}`, false, served},
		"the crate before a cut list of versions": {200, crate + `{"num":"1.0`, true, served},
		"no such crate":                           {404, `{"errors":[]}`, false, not},
		"a crate that is gone":                    {410, ``, false, not},
		"an api without the route":                {405, ``, false, not},
		"an api that does not implement it":       {501, ``, false, not},
		"another crate":                           {200, `{"crate":{"id":"acme","name":"acme"}}`, false, open},
		"an answer that names no crate":           {200, `{"crates":[]}`, false, open},
		"a crate past the bound":                  {200, `{"versions":["` + strings.Repeat("x", 40), true, open},
		"a page":                                  {200, `<html>`, false, open},
		"nothing":                                 {200, ``, false, open},
		"a refused credential":                    {403, `{}`, false, open},
		"a failure":                               {503, ``, false, open},
		"another success, whatever its body says": {204, crate + `]}`, false, open},
	} {
		if got := (remoteAdapter{}).ReadShadowProbe(rc, probe, c.status, []byte(c.body), c.cut); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := (remoteAdapter{}).ReadShadowProbe(rc, formats.Path{Path: "ac/me/acme_core_util"}, 404, nil, false); got != open {
		t.Errorf("an answer to another path: %v, want undetermined", got)
	}
}
