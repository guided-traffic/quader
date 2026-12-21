//go:build integration

package vsxvirtual

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Integration, area vsxvirtual: what each member decides of what an editor reads through the virtual repository (R-VSX-033): a block in one
// remote and in both, the release age of the hub beside a remote without one, the wiki level of the member a version comes from, and the
// control manifest with a claim the local member holds by hand. Two rule sets seeded before the replica starts; .vsix files of a few
// hundred bytes.
func TestR_VSX_033_EachMemberKeepsItsRulesInTheVirtual(t *testing.T) {
	e := newEnv(t, func(e *env) {
		for _, key := range []string{hub, second} {
			for _, r := range []string{"badpub.*", "acme.*", "claimedpub.*"} {
				e.st.DeliveryRule(key, testenv.SectionRule(r, "block"))
			}
			e.st.DeliveryRule(key, testenv.PackageRule("evil.tool", "block"))
			e.st.DeliveryRule(key, testenv.PackageRule("claimed.tool", "block"))
		}
		e.st.DeliveryRule(hub, testenv.PackageRule("half.tool", "block"))
		for _, claim := range []string{"claimed.tool", "claimedpub.*"} {
			e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $2, 'manual', 'members' FROM repositories WHERE key = $1`, own, claim)
		}
	})
	young := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	aged, newest := spec("pub.aged", "1.0.0"), spec("pub.aged", "1.1.0")
	held := spec("pub.held", "1.0.0")
	half := spec("half.tool", "1.0.0")
	e.stub.Add("hub", released(published, aged, half)...)
	e.stub.Add("hub", released(young, newest, held)...)
	e.stub.Add("second", released(published, half, spec("evil.tool", "1.0.0"))...)
	e.stub.Add("second", released(young, newest)...)

	t.Run("a block and a release age hold back their member's versions alone", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct{ id, want, from string }{
			{"half.tool", "1.0.0", second}, {"pub.aged", "1.1.0", second}, {"pub.held", "", ""}, {"evil.tool", "", ""},
		} {
			got, _, _ := e.query(e.dev, installBody, c.id)
			if c.want == "" {
				if len(got) != 0 {
					t.Errorf("%s is named: %v", c.id, got)
				}
				continue
			}
			if !slices.Equal(got, []string{c.id + " " + c.want}) {
				t.Errorf("%s: %v, want %s", c.id, got, c.want)
			}
			if a := e.get(all, spec(c.id, c.want).VSIXPath(), e.dev); a.Status != http.StatusOK || from(a) != c.from {
				t.Errorf("the .vsix of %s: %d from %q, want %s", c.id, a.Status, from(a), c.from)
			}
		}
		if a := e.get(all, held.VSIXPath(), e.dev); a.Status != http.StatusNotFound || e.asked("pub.held-1.0.0.vsix") != 0 {
			t.Errorf("the held back .vsix: %d, fetched %d times", a.Status, e.asked("pub.held-1.0.0.vsix"))
		}
		e.refused(e.get(all, spec("evil.tool", "1.0.0").VSIXPath(), e.dev), http.StatusForbidden, "not_allowed_in_repository", "")
		e.refused(e.get(all, "api/evil/tool", e.dev), http.StatusForbidden, "not_allowed_in_repository", "")
	})

	t.Run("a readme is read by the wiki level of the member the version comes from", func(t *testing.T) {
		e := e.at(t)
		const details = "Microsoft.VisualStudio.Services.Content.Details"
		local, remote := spec("our.docs", "1.0.0"), spec("their.docs", "1.0.0")
		local.Readme = "# Ours\n"
		if a := e.post(all, "api/-/publish", e.lead, vsxtest.VSIX(local)); a.Status != http.StatusCreated {
			t.Fatalf("the publish: %d %s", a.Status, a.Body)
		}
		v := released(published, remote)[0]
		v.Readme = "# Theirs\n"
		e.stub.Add("hub", v)
		for _, c := range []struct {
			id, token string
			reads     bool
		}{{"our.docs", e.dave, true}, {"their.docs", e.dave, false}, {"their.docs", e.lead, true}} {
			want := http.StatusNotFound
			if c.reads {
				want = http.StatusOK
			}
			if a := e.get(all, "vscode/asset/"+strings.Replace(c.id, ".", "/", 1)+"/1.0.0/"+details, c.token); a.Status != want {
				t.Errorf("the readme of %s: %d, want %d", c.id, a.Status, want)
			}
			if _, _, assets := e.query(c.token, installBody, c.id); slices.Contains(assets, details) != c.reads || len(assets) == 0 {
				t.Errorf("the gallery lists %v of %s", assets, c.id)
			}
		}
	})

	t.Run("the control manifest names what no member serves", func(t *testing.T) {
		e := e.at(t)
		if a := e.post(all, "api/-/publish", e.lead, vsxtest.VSIX(spec("acme.hello", "1.0.0"))); a.Status != http.StatusCreated {
			t.Fatalf("the publish: %d %s", a.Status, a.Body)
		}
		a := e.get(all, "vscode/control", e.dev)
		var m struct {
			Malicious      []string
			LearnMoreLinks map[string]string
		}
		// acme is the local's too, half.tool is the second remote's, and the claimed names are asked of no remote.
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &m) != nil || !slices.Equal(m.Malicious, []string{"badpub", "evil.tool"}) ||
			!strings.HasSuffix(m.LearnMoreLinks["evil.tool"], "/repositories/"+hub+"/upstream?name=evil.tool") {
			t.Errorf("the manifest: %d %s", a.Status, a.Body)
		}
	})
}
