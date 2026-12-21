package vsx

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// The control manifest (R-VSX-023): unit, in memory, a rule set of a few rules and one remote.

func vsxRules(t *testing.T, mode rc.Mode, list ...rules.Rule) *rules.Set {
	t.Helper()
	s, err := rules.Compile(mode, 1, list, repository.CompileSection, rules.Canon{Name: vsxNames{}.Normalize})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func blockPackage(n string) rules.Rule {
	return rules.Rule{Kind: rc.KindPackage, Name: n, Effect: rc.Block}
}

func blockSection(p string) rules.Rule {
	return rules.Rule{Kind: rc.KindSection, Pattern: p, Effect: rc.Block}
}

// TestR_VSX_023_TheManifestOfThreeRules: a publisher's block and an extension's block are named, a version's block is not (Q-VSX-20); a
// publisher under which an allow delivers an extension, an extension a version's allow delivers and a section of another shape are not
// named (Q-VSX-60); each named entry links to the repository's Upstream tab. Unit, microseconds.
func TestR_VSX_023_TheManifestOfThreeRules(t *testing.T) {
	link := func(entry string, publisher bool) string {
		if publisher {
			return "upstream?q=" + entry
		}
		return "upstream?name=" + entry
	}
	three := vsxRules(t, rc.AllExceptBlocked,
		blockSection("badpub.*"), blockPackage("evil.tool"), rules.Rule{Kind: rc.KindVersion, Name: "acme.hello", Version: "1.0.0", Effect: rc.Block})
	m := manifestOf(three, link)
	if !slices.Equal(m.Malicious, []string{"badpub", "evil.tool"}) || m.LearnMoreLinks["badpub"] != "upstream?q=badpub" ||
		m.LearnMoreLinks["evil.tool"] != "upstream?name=evil.tool" || len(m.LearnMoreLinks) != 2 {
		t.Errorf("the manifest of three rules: %+v", m)
	}
	kept := vsxRules(t, rc.OnlyAllowed,
		blockSection("shady.*"), rules.Rule{Kind: rc.KindPackage, Name: "shady.fine", Effect: rc.Allow},
		blockPackage("mixed.ext"), rules.Rule{Kind: rc.KindVersion, Name: "mixed.ext", Version: "2.0.0", Effect: rc.Allow},
		blockSection("acme.legacy-*"), blockSection("*"))
	if m := manifestOf(kept, link); len(m.Malicious) != 0 {
		t.Errorf("a manifest names what the repository still delivers or what is no publisher: %v", m.Malicious)
	}
	none := manifestOf(nil, link)
	body, err := json.Marshal(none)
	if err != nil || string(body) != `{"malicious":[],"learnMoreLinks":{},"deprecated":{},"search":[]}` {
		t.Errorf("the manifest without rules: %s", body)
	}
}

// TestR_VSX_023_TheControlRouteAnswersTheManifestOfTheRemotesRules: GET vscode/control of a remote with a publisher's and an extension's
// block names both, with Quader's pages, kept five minutes privately.
func TestR_VSX_023_TheControlRouteAnswersTheManifestOfTheRemotesRules(t *testing.T) {
	o := remoteOptions()
	o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{blockSection("badpub.*"), blockPackage("evil.tool")}}
	h := formattest.NewHost(New(), o)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "vscode/control", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp := h.ServeRequest(rq, false)
	var m controlManifest
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &m) != nil || !slices.Equal(m.Malicious, []string{"badpub", "evil.tool"}) {
		t.Fatalf("control: %d %s", resp.Code, resp.Body)
	}
	if l := m.LearnMoreLinks["evil.tool"]; l == "" || !strings.HasSuffix(l, "/repositories/"+h.Ref().Name.Key+"/upstream?name=evil.tool") {
		t.Errorf("the link of an extension is %q", l)
	}
	if cc := resp.Header().Get("Cache-Control"); cc != controlCacheControl {
		t.Errorf("Cache-Control %q", cc)
	}
}
