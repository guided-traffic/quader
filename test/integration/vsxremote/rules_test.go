//go:build integration

package vsxremote

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// manifest is the control manifest's JSON (R-VSX-023).
type manifest struct {
	Malicious      []string          `json:"malicious"`
	LearnMoreLinks map[string]string `json:"learnMoreLinks"`
}

// control is the control manifest of a repository as alice reads it.
func (e *env) control(repo string) (manifest, testenv.Answer) {
	e.t.Helper()
	a := e.get(repo, "vscode/control", e.alice)
	var m manifest
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &m) != nil {
		e.t.Fatalf("the control manifest of %s answered %d %.400s", repo, a.Status, a.Body)
	}
	return m, a
}

// vsixAsset is the gallery's address of a version's .vsix below a repository.
func vsixAsset(s vsxtest.Spec) string {
	return "vscode/asset/" + s.Namespace + "/" + s.Name + "/" + s.Version + "/Microsoft.VisualStudio.Services.VSIXPackage"
}

// Integration, area vsxremote: the remote's delivery rules and its minimum release age in what an editor asks (R-VSX-021 to R-VSX-023).
// Two rules seeded before the replica starts, a third written through the management API; five extensions of one version or two, each
// file a few hundred bytes. What each answer leaves out is the kit's (check 23) and the unit tests'; this test shows it through the
// stack, with the snapshot's rules.
func TestR_VSX_021_To_R_VSX_023_TheRemotesRulesAndReleaseAgeDecideWhatAnEditorGets(t *testing.T) {
	e := newEnvWith(t, options{seed: func(e *env) {
		e.st.DeliveryRule(remote, testenv.SectionRule("badpub.*", "block"))
		e.st.DeliveryRule(remote, testenv.PackageRule("acme.member", "block"))
	}})
	young := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	good := vsxtest.Spec{Namespace: "good", Name: "tool", Version: "1.0.0"}
	bad := vsxtest.Spec{Namespace: "badpub", Name: "tool", Version: "1.0.0"}
	member := vsxtest.Spec{Namespace: "acme", Name: "member", Version: "1.0.0"}
	pack := vsxtest.Spec{Namespace: "acme", Name: "pack", Version: "1.0.0", Pack: []string{"acme.member", "good.tool"}}
	aged := vsxtest.Spec{Namespace: "acme", Name: "aged", Version: "1.0.0"}
	newest := vsxtest.Spec{Namespace: "acme", Name: "aged", Version: "1.1.0"}
	e.stub.Add("hub",
		vsxstub.Version{Spec: good, Published: published}, vsxstub.Version{Spec: bad, Published: published},
		vsxstub.Version{Spec: member, Published: published}, vsxstub.Version{Spec: pack, Published: published},
		vsxstub.Version{Spec: aged, Published: published}, vsxstub.Version{Spec: newest, Published: young},
	)

	t.Run("a blocked publisher is left out of a query and its .vsix is refused before the upstream is asked", func(t *testing.T) {
		e := e.at(t)
		if got, _ := e.query(fmtBody(installBody, "badpub.tool")); len(got.named()) != 0 {
			t.Errorf("the query names %v", got.named())
		}
		if got, _ := e.query(fmtBody(installBody, "good.tool")); !slices.Equal(got.named(), []string{"good.tool 1.0.0@universal"}) {
			t.Errorf("the query of a delivered extension names %v", got.named())
		}
		e.refused(e.get(remote, vsixAsset(bad), e.alice), "the blocked publisher's .vsix", http.StatusForbidden, "not_allowed_in_repository")
		if n := e.asked("api/badpub/tool") + e.asked(bad.VSIXPath()); n != 0 {
			t.Errorf("the upstream was asked %d times for the blocked publisher's extension", n)
		}
	})

	t.Run("a pack is delivered and names its blocked member, whose install is refused", func(t *testing.T) {
		e := e.at(t)
		got, a := e.query(fmtBody(installBody, "acme.pack"))
		if !slices.Equal(got.named(), []string{"acme.pack 1.0.0@universal"}) || !strings.Contains(string(a.Body), "acme.member,good.tool") {
			t.Errorf("the pack's query names %v: %.600s", got.named(), a.Body)
		}
		if got, _ := e.query(fmtBody(installBody, "acme.member")); len(got.named()) != 0 {
			t.Errorf("the blocked member is named: %v", got.named())
		}
		e.refused(e.get(remote, vsixAsset(member), e.alice), "the blocked member's .vsix", http.StatusForbidden, "not_allowed_in_repository")
		if a := e.get(remote, vsixAsset(pack), e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(pack)) {
			t.Errorf("the pack's .vsix answered %d", a.Status)
		}
	})

	t.Run("a version younger than the minimum release age is not offered, and is with the setting 0", func(t *testing.T) {
		e := e.at(t)
		if got, _ := e.query(fmtBody(installBody, "acme.aged")); !slices.Equal(got.named(), []string{"acme.aged 1.0.0@universal"}) {
			t.Errorf("the default of 7 days names %v", got.named())
		}
		var doc struct{ Version string }
		if a := e.rest(remote, "api/acme/aged", &doc); a.Status != http.StatusOK || doc.Version != "1.0.0" {
			t.Errorf("the extension's document names %q", doc.Version)
		}
		if a := e.get(remote, vsixAsset(newest), e.alice); a.Status != http.StatusNotFound {
			t.Errorf("the young .vsix answered %d %.200s", a.Status, a.Body)
		}
		if n := e.asked(newest.VSIXPath()); n != 0 {
			t.Errorf("the young .vsix was fetched %d times", n)
		}
		if got, _ := e.queryIn(fresh, fmtBody(installBody, "acme.aged")); !slices.Equal(got.named(), []string{"acme.aged 1.1.0@universal"}) {
			t.Errorf("the setting 0 names %v", got.named())
		}
	})

	t.Run("the control manifest names the blocked publisher and extension, and a block written later", func(t *testing.T) {
		e := e.at(t)
		m, a := e.control(remote)
		if !slices.Equal(m.Malicious, []string{"acme.member", "badpub"}) ||
			!strings.HasSuffix(m.LearnMoreLinks["acme.member"], "/projects/"+project+"/repositories/"+remote+"/upstream?name=acme.member") ||
			!strings.HasSuffix(m.LearnMoreLinks["badpub"], "/repositories/"+remote+"/upstream?q=badpub") {
			t.Errorf("the manifest is %+v", m)
		}
		if cc := a.Header.Get("Cache-Control"); cc != "private, max-age=300" {
			t.Errorf("Cache-Control %q", cc)
		}
		e.st.MustPutDeliveryRule(e.r, e.lead, remote, testenv.PackageRule("good.tool", "block"))
		e.st.WaitDelivered(t, e.r, e.lead, remote, "good.tool", "", false)
		if m, _ := e.control(remote); !slices.Equal(m.Malicious, []string{"acme.member", "badpub", "good.tool"}) {
			t.Errorf("after a block the manifest names %v", m.Malicious)
		}
		if m, _ := e.control(fresh); len(m.Malicious) != 0 {
			t.Errorf("a remote without rules names %v", m.Malicious)
		}
	})
}
