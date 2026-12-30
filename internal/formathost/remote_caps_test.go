package formathost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
)

// capsRemote is a remote adapter with the two optional interfaces; its upstream requests are built below the
// base the discovery document named.
type capsRemote struct {
	formats.RemoteAdapter
	refuse bool
	seen   *formats.RemoteContext // what InspectFill was given last, nil for a test that does not ask
}

func (capsRemote) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	u := "https://up.example/" + p.Path
	if base, ok := rc.Discovery.(string); ok {
		u = base + p.Path
	}
	return http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
}

func (capsRemote) DiscoveryDocument() (formats.Path, string, bool) {
	return formats.Path{Path: "svc/index.json"}, "v", true
}

func (capsRemote) ParseDiscovery(_ context.Context, _ formats.RemoteContext, doc []byte) (any, error) {
	if len(doc) == 0 {
		return nil, errors.New("empty")
	}
	return string(doc), nil
}

func (capsRemote) InspectsFill(p formats.Path) bool { return p.Path == "a.pkg" }

func (c capsRemote) InspectFill(_ context.Context, rc formats.RemoteContext, _ formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	if c.refuse {
		return nil, errors.New("refused")
	}
	if c.seen != nil {
		*c.seen = rc
	}
	b, err := io.ReadAll(mustOpen(sp))
	if err != nil {
		return nil, err
	}
	data, _ := rc.Data.(string)
	version, _ := rc.Discovery.(string)
	return &formats.Inspection{Package: string(b), Version: version, Properties: map[string]string{"data": data}}, nil
}

func mustOpen(sp formats.Spooled) io.Reader {
	r, err := sp.Open()
	if err != nil {
		panic(err)
	}
	return r
}

func capsAdapter(ra capsRemote) *adapter {
	return &adapter{ra: ra, repo: &repository.Repository{}, caps: formats.RemoteCaps{Discovery: ra, Fill: ra}}
}

// TestR_NUGET_014_AdapterBindsTheParsedDiscoveryDocument: the engine's adapter answers the names of the discovery
// document from the format's Discoverer, and the adapter Discover returns hands the parsed data to every call as
// RemoteContext.Discovery (WP3.0b).
func TestR_NUGET_014_AdapterBindsTheParsedDiscoveryDocument(t *testing.T) {
	a := capsAdapter(capsRemote{})
	if p, v, ok := a.DiscoveryDocument(); !ok || p != "svc/index.json" || v != "v" {
		t.Fatalf("DiscoveryDocument = %q %q %v", p, v, ok)
	}
	base := proxy.UpstreamBase{URL: &url.URL{Scheme: "https", Host: "up.example"}}
	before, err := a.UpstreamRequest(context.Background(), base, "x", "")
	if err != nil || before.URL.String() != "https://up.example/x" {
		t.Fatalf("before discovery: %v %v", before, err)
	}
	bound, err := a.Discover(context.Background(), []byte("https://addr.example/"))
	if err != nil {
		t.Fatal(err)
	}
	after, err := bound.UpstreamRequest(context.Background(), base, "x", "")
	if err != nil || after.URL.String() != "https://addr.example/x" {
		t.Fatalf("after discovery: %v %v", after, err)
	}
	if again, _ := a.UpstreamRequest(context.Background(), base, "x", ""); again.URL.String() != "https://up.example/x" {
		t.Fatal("Discover changed the adapter it was called on; requests share it")
	}
	if _, err := a.Discover(context.Background(), nil); err == nil {
		t.Fatal("a document the format cannot parse was accepted")
	}
}

// TestR_NUGET_015_AdapterRunsTheFillHook: InspectsFill follows the format's declaration per path, InspectFill hands the
// spooled artifact to the format and the Inspection travels to OnCommit as the payload of the commit; a refusal is an
// error (WP3.0a).
func TestR_NUGET_015_AdapterRunsTheFillHook(t *testing.T) {
	a := capsAdapter(capsRemote{})
	if !a.InspectsFill("a.pkg") || a.InspectsFill("a.nuspec") {
		t.Fatal("InspectsFill does not follow the format's declaration")
	}
	bound, err := a.Discover(context.Background(), []byte("1.0"))
	if err != nil {
		t.Fatal(err)
	}
	sp := spoolOf(t, "demo")
	got, err := bound.InspectFill(context.Background(), "a.pkg", sp)
	if err != nil {
		t.Fatal(err)
	}
	cp, ok := got.(*commitPayload)
	if !ok || cp.inspection == nil || cp.inspection.Package != "demo" || cp.inspection.Version != "1.0" {
		t.Fatalf("payload = %#v; the inspection must carry the body and the discovery data", got)
	}
	if _, err := capsAdapter(capsRemote{refuse: true}).InspectFill(context.Background(), "a.pkg", sp); err == nil {
		t.Fatal("a refusal was swallowed")
	}
}

// TestR_REPO_044_AnInspectionIsToldThatNothingIsStored: the format's inspection of a file learns whether the remote passes it through.
func TestR_REPO_044_AnInspectionIsToldThatNothingIsStored(t *testing.T) {
	for _, stores := range []bool{true, false} {
		var got formats.RemoteContext
		repo, err := repository.Build(7, 1, qr("npm-remote"), repository.Remote, "npm",
			fmt.Appendf(nil, `{"remote":{"url":"https://up.example/","cache":{"storeArtifacts":%t}}}`, stores), nil)
		if err != nil {
			t.Fatal(err)
		}
		a := capsAdapter(capsRemote{seen: &got})
		a.repo = &repo
		if _, err := a.InspectFill(context.Background(), "a.pkg", spoolOf(t, "demo")); err != nil {
			t.Fatal(err)
		}
		if got.PassesThrough == stores {
			t.Errorf("a remote that stores its artifacts: %v, the inspection was told that it passes through: %v", stores, got.PassesThrough)
		}
	}
}

// TestR_NUGET_015_AdapterWithoutCapabilitiesHasNoHook: a format without the optional interfaces has no discovery
// document and no hook.
func TestR_NUGET_015_AdapterWithoutCapabilitiesHasNoHook(t *testing.T) {
	a := &adapter{ra: capsRemote{}, repo: &repository.Repository{}}
	if _, _, ok := a.DiscoveryDocument(); ok {
		t.Fatal("a discovery document without a Discoverer")
	}
	if a.InspectsFill("a.pkg") {
		t.Fatal("a hook without a FillInspector")
	}
	if got, err := a.InspectFill(context.Background(), "a.pkg", spoolOf(t, "x")); got != nil || err != nil {
		t.Fatalf("InspectFill = %v, %v", got, err)
	}
	if same, err := a.Discover(context.Background(), []byte("x")); err != nil || same != proxy.Adapter(a) {
		t.Fatalf("Discover = %v, %v", same, err)
	}
}

func spoolOf(t *testing.T, body string) *items.Spooled {
	t.Helper()
	spool, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 64 << 20, MemoryThreshold: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	sp, err := spool.Ingest(context.Background(), strings.NewReader(body), blob.IngestOptions{ContentLength: int64(len(body))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sp.Close() })
	return sp
}

// capsFormat is a format whose remote adapter is a capsRemote.
type capsFormat struct{ formats.Format }

func (capsFormat) Descriptor() formats.Descriptor { return formats.Descriptor{ID: "caps"} }
func (capsFormat) Remote() formats.RemoteAdapter  { return capsRemote{} }

// TestR_NUGET_015_TheFillHookGetsTheReplicasDataPort (ADR-326): the remote context of a fill hook carries the format's data port
// bound for the replica, as the storage hooks get it, so a hook reads what that replica configured (NuGet's archive limits).
func TestR_NUGET_015_TheFillHookGetsTheReplicasDataPort(t *testing.T) {
	b := NewBindings()
	if err := b.Bind("caps", "the port of this replica"); err != nil {
		t.Fatal(err)
	}
	a := newAdapter(capsFormat{}, &repository.Repository{}, formats.RepoRef{}, Deps{Bindings: b})
	a.caps = formats.RemoteCaps{Discovery: capsRemote{}, Fill: capsRemote{}}
	a.disc = "1.0"
	got, err := a.InspectFill(context.Background(), "a.pkg", spoolOf(t, "demo"))
	if err != nil {
		t.Fatal(err)
	}
	if cp, ok := got.(*commitPayload); !ok || cp.inspection.Properties["data"] != "the port of this replica" {
		t.Fatalf("payload = %#v, want the inspection made with the replica's data port", got)
	}
}
