package proxy

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
)

// presetsAt is a catalog of one format, presets, whose one preset is url and names hosts.
func presetsAt(url string, hosts ...catalog.PresetHost) *catalog.Registry {
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "presets", Classes: []catalog.Class{catalog.Remote}, Layout: "plain", ProtocolBasePath: "/api/presets/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, UpstreamPresets: []catalog.UpstreamPreset{{ID: "hub", DisplayName: "Hub", URL: url, ExtraHosts: hosts, Default: true}},
	}})
	return cat
}

// TestR_STOR_016_AFetchedAddressIsPublicWhereTheUpstreamWasAPreset: what a fetch records with the address the bytes came from
// (remote-curation.md Q-CUR-93310): public where the upstream the request was sent to is a preset of the repository's format, also when a
// redirect ended on another host, and the address asked is on its host or on one the preset names; not for a path of its own on the
// preset's host, for a host only the repository's extraHosts name, for a format without that preset, nor where the remote asked with an
// account of its own. The settings the request was sent
// with decide, not those the repository has by now. Unit, milliseconds, no request.
func TestR_STOR_016_AFetchedAddressIsPublicWhereTheUpstreamWasAPreset(t *testing.T) {
	const preset, private = "https://hub.example/", "https://hub.example/acme-internal/"
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	clients, err := upstream.New(upstream.Options{Factory: outbound.New(allowLoopbackOutbound()), Caches: reg, Proxy: hsProxyConfig(t), SafetyTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{o: Options{Catalog: presetsAt(preset, catalog.PresetHost{Pattern: "files.hub.example"}, catalog.PresetHost{Pattern: "*.hub-cdn.example"})}}
	for _, c := range []struct {
		name, format, asked, now, final string
		public                          bool
		target                          string // where the request was sent, "" for a.bin below asked
		account                         bool
	}{
		{"a preset", "presets", preset, preset, preset + "a.bin", true, "", false},
		{"a preset whose answer came from another host", "presets", preset, preset, "https://cdn.example/a.bin", true, "", false},
		{"a path on the preset's host", "presets", private, private, private + "a.bin", false, "", false},
		{"another format", "other", preset, preset, preset + "a.bin", false, "", false},
		{"asked before the upstream became the preset", "presets", private, preset, private + "a.bin", false, "", false},
		{"asked before the upstream was no preset any more", "presets", preset, private, preset + "a.bin", true, "", false},
		{"a document's address on a host the preset names", "presets", preset, preset, "https://files.hub.example/a.bin", true, "https://files.hub.example/a.bin", false},
		{"and on one its pattern matches, redirected", "presets", preset, preset, "https://cdn.example/a.bin", true, "https://eu.hub-cdn.example/a.bin", false},
		{"a document's address on a host only the repository names", "presets", preset, preset, "https://files.corp.example/a.bin", false, "https://files.corp.example/a.bin", false},
		{"and on another port of the upstream's host", "presets", preset, preset, "https://hub.example:8443/a.bin", false, "https://hub.example:8443/a.bin", false},
		{"a preset asked with the repository's account", "presets", preset, preset, preset + "acme/private/a.bin", false, preset + "acme/private/a.bin", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := repository.RemoteSettings{
				URL: c.asked, AuthMode: repository.AuthNone, OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDirect},
				ConnectTimeoutMs: 1000, ReadTimeoutMs: 1000, Limits: repository.RemoteLimits{MaxConcurrentFetches: 1},
			}
			var password *observability.Secret
			if c.account {
				secret := observability.Secret("token")
				s.AuthMode, password = repository.AuthBearer, &secret
			}
			cl, err := clients.Ephemeral("r", s, password)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cl.Close)
			s.URL = c.now
			final, err := url.Parse(c.final)
			if err != nil {
				t.Fatal(err)
			}
			if c.target == "" {
				c.target = c.asked + "a.bin"
			}
			target, err := url.Parse(c.target)
			if err != nil {
				t.Fatal(err)
			}
			f := &fetcher{e: e, cl: cl, target: target, rq: Request{Remote: Remote{Repo: repository.Repository{Format: c.format}, Settings: s}}}
			if got, want := f.fetchedFrom(&http.Response{Request: &http.Request{URL: final}}), (items.UpstreamAddress{URL: c.final, Public: c.public}); got != want {
				t.Errorf("%+v, want %+v", got, want)
			}
		})
	}
}
