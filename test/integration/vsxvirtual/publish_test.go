//go:build integration

package vsxvirtual

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Integration, area vsxvirtual: ovsx's requests through a virtual repository (R-VSX-032). They act on its deploy target, answer with the
// virtual's address and need the action in the target; without a target each write is 405 with the sentence ovsx prints; a first publish
// of a name a remote member serves needs manage. .vsix files of a few hundred bytes.
func TestR_VSX_032_APublishThroughAVirtualGoesToItsDeployTarget(t *testing.T) {
	e := newEnv(t, nil)
	hello, theme := spec("acme.hello", "1.0.0"), spec("pub.theme", "5.0.0")
	e.stub.Add("hub", released(published, spec("pub.theme", "1.0.0"))...)

	t.Run("the publish lands in the target and is listed at once", func(t *testing.T) {
		e := e.at(t)
		if got, _, _ := e.query(e.dev, installBody, "acme.hello"); len(got) != 0 {
			t.Fatalf("before the publish: %v", got)
		}
		a := e.post(all, "api/-/publish", e.dev, vsxtest.VSIX(hello))
		if a.Status != http.StatusCreated || !strings.HasSuffix(a.Header.Get("Location"), at(all, "api/acme/hello/1.0.0")) || strings.Contains(string(a.Body), at(own, "")) {
			t.Fatalf("the publish: %d, Location %q, %.600s", a.Status, a.Header.Get("Location"), a.Body)
		}
		if got, _, _ := e.query(e.dev, installBody, "acme.hello"); !slices.Equal(got, []string{"acme.hello 1.0.0"}) {
			t.Errorf("after the publish: %v", got)
		}
		if a := e.get(own, "api/acme/hello/1.0.0", e.dev); a.Status != http.StatusOK {
			t.Errorf("the target: %d", a.Status)
		}
		if a := e.post(all, "api/-/publish", e.dave, vsxtest.VSIX(spec("acme.hello", "1.1.0"))); a.Status != http.StatusForbidden {
			t.Errorf("a publish without deploy in the target: %d %s", a.Status, a.Body)
		}
	})

	t.Run("the version and the size limit answer for the target", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(all, "api/version", e.dev); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"maxExtensionSize"`) {
			t.Errorf("api/version: %d %s", a.Status, a.Body)
		}
		if a := e.get(all, "api/-/size-limit?namespace=acme&extension=hello", e.dev); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"maxSize"`) {
			t.Errorf("the size limit: %d %s", a.Status, a.Body)
		}
		if a := e.post(all, "api/-/namespace/create", e.dev, []byte(`{"name":"acme"}`)); a.Status != http.StatusCreated {
			t.Errorf("the namespace: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a first publish of a public name needs manage", func(t *testing.T) {
		e := e.at(t)
		e.refused(e.post(all, "api/-/publish", e.dev, vsxtest.VSIX(theme)), http.StatusForbidden, "shadows_remote_package", "")
		if a := e.post(all, "api/-/publish", e.lead, vsxtest.VSIX(theme)); a.Status != http.StatusCreated {
			t.Fatalf("the publish of a manager: %d %s", a.Status, a.Body)
		}
	})

	t.Run("an unpublish through the virtual removes it from the target", func(t *testing.T) {
		e := e.at(t)
		if a := e.post(all, "api/acme/hello/delete", e.dev, []byte(`[{"version":"1.0.0"}]`)); a.Status != http.StatusForbidden {
			t.Errorf("an unpublish without delete in the target: %d %s", a.Status, a.Body)
		}
		if a := e.post(all, "api/acme/hello/delete", e.lead, []byte(`[{"version":"1.0.0"}]`)); a.Status != http.StatusOK {
			t.Fatalf("the unpublish: %d %s", a.Status, a.Body)
		}
		if got, _, _ := e.query(e.dev, installBody, "acme.hello"); len(got) != 0 {
			t.Errorf("after the unpublish: %v", got)
		}
	})

	t.Run("without a deploy target every write is refused with its sentence", func(t *testing.T) {
		e := e.at(t)
		const sentence = project + "/" + bare + " has no deploy target; publish to a local repository."
		for _, a := range []testenv.Answer{
			e.post(bare, "api/-/publish", e.lead, vsxtest.VSIX(hello)), e.post(bare, "api/acme/hello/delete", e.lead, []byte(`[]`)),
			e.post(bare, "api/-/namespace/create", e.lead, []byte(`{"name":"acme"}`)), e.get(bare, "api/-/size-limit", e.lead),
		} {
			e.refused(a, http.StatusMethodNotAllowed, "no_deploy_target", sentence)
			if allow := a.Header.Get("Allow"); allow != "GET, HEAD" {
				t.Errorf("Allow %q", allow)
			}
		}
		if a := e.get(bare, "api/version", e.dev); a.Status != http.StatusOK || strings.Contains(string(a.Body), "maxExtensionSize") {
			t.Errorf("api/version: %d %s", a.Status, a.Body)
		}
	})
}

// refused checks a refusal in Open VSX's shape: its status, its code and its whole text, "" for any.
func (e *env) refused(a testenv.Answer, status int, code, text string) {
	e.t.Helper()
	var body struct{ Error, Code string }
	if a.Status != status || json.Unmarshal(a.Body, &body) != nil || body.Code != code || body.Error == "" || text != "" && body.Error != text {
		e.t.Errorf("%d %.400s, want %d with the code %s and %q", a.Status, a.Body, status, code, text)
	}
}
