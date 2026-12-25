//go:build integration

package vsxvirtual

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// Integration, area vsxvirtual: one gallery over a local and two remotes (R-VSX-031). The local holds acme.hello, which the hub lists in a
// newer version; both remotes list pub.theme, each a version the other lacks. The stub's counts show which member was asked. .vsix files
// of a few hundred bytes.
func TestR_VSX_031_AVirtualRepositoryIsOneGalleryOverItsMembers(t *testing.T) {
	e := newEnv(t, nil)
	hello, theme10, theme11, theme20 := spec("acme.hello", "1.0.0"), spec("pub.theme", "1.0.0"), spec("pub.theme", "1.1.0"), spec("pub.theme", "2.0.0")
	const uuid = "0b8d2c64-7b6c-4a41-9c3e-5a0f1e2d3c4b"
	e.stub.Add("hub", released(published, spec("acme.hello", "9.0.0"), theme10, theme11)...)
	e.stub.Add("second", released(published, theme10, theme20, spec("solo.theme", "0.1.0"))...)
	e.stub.UUID("second", "solo.theme", uuid)
	if a := e.post(own, "api/-/publish", e.lead, vsxtest.VSIX(hello)); a.Status != http.StatusCreated {
		t.Fatalf("the publish: %d %s", a.Status, a.Body)
	}

	t.Run("a lookup has the newest over the members, and a claimed name from the local alone", func(t *testing.T) {
		e := e.at(t)
		// The publish itself asked the remotes whether they serve the name (R-REPO-023).
		before := e.asked("acme/hello")
		for id, want := range map[string]string{"acme.hello": "acme.hello 1.0.0", "pub.theme": "pub.theme 2.0.0"} {
			if got, _, _ := e.query(e.dev, installBody, id); !slices.Equal(got, []string{want}) {
				t.Errorf("%s: %v, want %s", id, got, want)
			}
		}
		if n := e.asked("acme/hello") - before; n != 0 {
			t.Errorf("the stub was asked %d times for the name the local holds", n)
		}
		a := e.get(all, "api/pub/theme", e.dev)
		for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
			if !strings.Contains(string(a.Body), at(all, "api/pub/theme/"+v)) {
				t.Errorf("the document lacks version %s: %.900s", v, a.Body)
			}
		}
	})

	t.Run("a version's files come from the member that lists it", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			s    vsxtest.Spec
			from string
		}{{hello, own}, {theme10, hub}, {theme11, hub}, {theme20, second}} {
			if a := e.get(all, c.s.VSIXPath(), e.dev); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(c.s)) || from(a) != c.from {
				t.Errorf("the .vsix of %s %s: %d from %q, want %s", c.s.ID(), c.s.Version, a.Status, from(a), c.from)
			}
			if a := e.get(all, c.s.Dir()+c.s.FileName(".sha256"), e.dev); a.Status != http.StatusOK || from(a) != c.from ||
				!strings.HasPrefix(string(a.Body), strings.TrimSpace(string(vsxtest.SHA256(vsxtest.VSIX(c.s))))[:64]) {
				t.Errorf("the .sha256 of %s %s: %d from %q %s", c.s.ID(), c.s.Version, a.Status, from(a), a.Body)
			}
			if a := e.get(all, "vscode/unpkg/"+c.s.Namespace+"/"+c.s.Name+"/"+c.s.Version+"/extension/package.json", e.dev); a.Status != http.StatusOK || from(a) != c.from {
				t.Errorf("a member of the .vsix of %s %s: %d from %q", c.s.ID(), c.s.Version, a.Status, from(a))
			}
		}
		if a := e.get(all, spec("pub.theme", "9.9.9").VSIXPath(), e.dev); a.Status != http.StatusNotFound {
			t.Errorf("a version no member has: %d", a.Status)
		}
	})

	t.Run("a search has the local's hits first, each extension once", func(t *testing.T) {
		e := e.at(t)
		got, total, _ := e.query(e.dev, searchBody, "e")
		// The hub's acme.hello is claimed by the local, and pub.theme is found in both remotes: neither is counted again (Q-VSX-2800).
		if want := []string{"acme.hello 1.0.0", "pub.theme 2.0.0", "solo.theme 0.1.0"}; !slices.Equal(got, want) || total != 3 {
			t.Errorf("the search finds %v of %d, want %v of 3", got, total, want)
		}
	})

	t.Run("an upstream's UUID is resolved through the remote that knows it", func(t *testing.T) {
		e := e.at(t)
		if got, _, _ := e.query(e.dev, uuidBody, uuid); !slices.Equal(got, []string{"solo.theme 0.1.0"}) {
			t.Errorf("the UUID names %v", got)
		}
	})

	t.Run("a remote that fails leaves the others' answer, marked partial", func(t *testing.T) {
		e := e.at(t)
		e.stub.Add("hub", released(published, spec("late.theme", "1.0.0"))...)
		e.stub.Fail("second", http.StatusInternalServerError)
		a := e.get(all, "api/late/theme", e.dev)
		if a.Status != http.StatusOK || a.Header.Get("Cache-Status") != "quader; detail=partial" {
			t.Errorf("the document: %d, Cache-Status %q", a.Status, a.Header.Get("Cache-Status"))
		}
		if a := e.get(all, "api/no/where", e.dev); a.Status != http.StatusBadGateway {
			t.Errorf("an extension only the failed remote may hold: %d %s", a.Status, a.Body)
		}
	})
}
