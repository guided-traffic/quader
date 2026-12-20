package ollama

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_OLL_016_ARunAndAPushSendNoRequestToOllamaCom: ollama.com's tags page is read at a person's lookup alone (Q-OLL-75). A planner's
// call of the catalogue, a download's or a sync's run, asks the registry and the store and sends no request to ollama.com: before any
// lookup it lists the held tags and latest and says Unlisted, after one the tags the lookup kept, and after a lookup whose page answered
// 404 none again. A first push's shadowing check asks the registry for the pushed tag and latest and nothing else. The recorded page of
// 6 KB, models of a few bytes; milliseconds.
func TestR_OLL_016_ARunAndAPushSendNoRequestToOllamaCom(t *testing.T) {
	cfg, layers := model("1b")
	latest := manifestOf(cfg, layers)
	page := &discover.Response{Status: http.StatusOK, Body: readTestdata(t, "ollama-com-llama3.2-tags.html")}
	docs := map[string][]byte{TagPath("library/llama3.2", "latest"): latest, TagPath("library/llama3.2", "1b"): latest}
	f := New()
	tw := newTwin()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
	sum, _ := ParseDigest(digest(latest))
	tw.holdTag("library/llama3.2", rows.HeldTag{Tag: "mine", Digest: sum, ContentSize: 84})
	cat := f.Remote().(formats.Catalogue)
	call := func(t *testing.T, lookup bool, pages map[string]*discover.Response) (discover.PackageInfo, []string) {
		t.Helper()
		var asked []string
		u := siteUpstream{base: ollamaBase, pages: pages, docs: docs, asked: &asked}
		p, err := cat.Package(context.Background(), u, "llama3.2", discover.VersionsRequest{Limit: 1000, Lookup: lookup})
		if err != nil {
			t.Fatal(err)
		}
		return p, asked
	}
	tags := func(p discover.PackageInfo) (out []string) {
		for _, v := range p.Versions {
			out = append(out, v.Version)
		}
		slices.Sort(out)
		return out
	}
	onSite := func(asked []string) bool {
		return slices.ContainsFunc(asked, func(a string) bool { return strings.Contains(a, "://"+libraryHost+"/") })
	}
	pages := map[string]*discover.Response{llamaPage: page}

	p, asked := call(t, false, pages)
	if onSite(asked) || !p.Unlisted || !slices.Equal(tags(p), []string{"latest", "mine"}) {
		t.Errorf("a run before any lookup: %v, unlisted %v, asked %v; want the held tag and latest, unlisted, nothing of ollama.com", tags(p), p.Unlisted, asked)
	}
	if p, asked = call(t, true, pages); !onSite(asked) || p.Unlisted || len(p.Versions) != 5 {
		t.Errorf("a lookup: %v, asked %v; want the page read and its four tags with the held one", tags(p), asked)
	}
	if p, asked = call(t, false, nil); onSite(asked) || p.Unlisted || len(p.Versions) != 5 {
		t.Errorf("a run after the lookup: %v, unlisted %v, asked %v; want the kept tags and nothing of ollama.com", tags(p), p.Unlisted, asked)
	}
	if _, asked = call(t, true, map[string]*discover.Response{}); !onSite(asked) {
		t.Errorf("a lookup of a model ollama.com does not list asked %v", asked)
	}
	if p, asked = call(t, false, nil); onSite(asked) || !p.Unlisted {
		t.Errorf("a run after a 404: unlisted %v, asked %v; want the kept tags forgotten", p.Unlisted, asked)
	}

	rs := &probingResolver{}
	o := hostOptions()
	o.Resolver = rs
	h := formattest.NewHost(New(), o)
	bind(h)
	if code := pushOf(t, h, "team/fresh", "v1"); code != http.StatusCreated {
		t.Fatalf("push: %d", code)
	}
	for _, a := range rs.asked {
		if u, err := url.Parse(a); err != nil || u.Host != "registry.ollama.ai" {
			t.Errorf("the push's check asked %s; want the registry alone", a)
		}
	}
	if len(rs.asked) != 2 {
		t.Errorf("the push's check asked %v; want the pushed tag and latest", rs.asked)
	}
}
