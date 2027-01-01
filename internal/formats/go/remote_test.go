package gomod

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/mod/sumdb/dirhash"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/gomodfile"
	"github.com/guided-traffic/quader/internal/formats/go/modzip"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// remoteHost is a host of a remote repository over the fake upstream.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// inspectFill runs the remote's fill hook over the bytes as the engine runs it on a spooled file.
func inspectFill(h *formattest.Host, p string, data []byte) (*formats.Inspection, error) {
	base, _ := url.Parse(kitUpstream)
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}
	return h.Format().Remote().(formats.FillInspector).InspectFill(context.Background(), rc, formats.Path{Path: p}, formattest.Spool(data))
}

// sizedSpool is a spool that says it holds size bytes, for a bound that is decided by the size alone.
type sizedSpool struct {
	formats.Spooled
	size int64
}

func (s sizedSpool) Size() int64 { return s.size }

// slowSpool is a spool whose every read takes longer than a reader has for the whole file.
type slowSpool struct{ formats.Spooled }

func (s slowSpool) ReaderAt() (io.ReaderAt, error) {
	ra, err := s.Spooled.ReaderAt()
	return slowReader{ra}, err
}

type slowReader struct{ io.ReaderAt }

func (r slowReader) ReadAt(p []byte, off int64) (int, error) {
	time.Sleep(untrusted.DefaultLimits().Deadline + time.Second)
	return r.ReaderAt.ReadAt(p, off)
}

// TestR_ARCH_028_AZipThatIsNotReadInTimeIsRefusedAtTheBound: a remote's module zip that the reader does not get through in its time is a 502
// that names the reader's bound; a request that ended is its own end. The time passes in a bubble; a zip of a few hundred bytes.
func TestR_ARCH_028_AZipThatIsNotReadInTimeIsRefusedAtTheBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := remoteHost(kitRemote(kitKept, kitRefused))
		base, _ := url.Parse(kitUpstream)
		rc := formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}
		p := formats.Path{Path: kitModule + "/@v/v1.0.0.zip"}
		sp := slowSpool{formattest.Spool(moduleZip(kitModule, "v1.0.0", "a", nil))}
		fill := h.Format().Remote().(formats.FillInspector)
		_, err := fill.InspectFill(t.Context(), rc, p, sp)
		if b, _ := errs.BoundOf(err); errs.KindOf(err) != errs.UpstreamFailed || b.Key != errs.BoundReadSeconds {
			t.Errorf("%v, want a 502 with the bound %s", err, errs.BoundReadSeconds)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := fill.InspectFill(ctx, rc, p, sp); err != context.DeadlineExceeded { //nolint:errorlint // the request's own end, unwrapped
			t.Errorf("%v, want the end of the request", err)
		}
	})
}

// TestR_REPO_065_WhatAProbeOfGoIs: a HEAD of a module zip tells the host of a probe of its version with the version's .mod and zip; a GET
// of the zip, a HEAD of its .mod, the list and a HEAD of a zip the upstream does not have do not (R-GO-013). Milliseconds; zips of a few
// hundred bytes.
func TestR_REPO_065_WhatAProbeOfGoIs(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	h := remoteHost(up)
	ctx := context.Background()
	serve := func(method, path string) int {
		t.Helper()
		resp, err := h.Serve(ctx, method, path, nil, false)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp.Code
	}
	seen := func() []formats.Probe { p := up.ProbesSeen(); up.Probes = nil; return p }

	if code := serve(http.MethodHead, kitPath(kindZip, kitKept)); code != http.StatusOK {
		t.Fatalf("HEAD: %d", code)
	}
	got := seen()
	want := []formats.Path{{Path: kitPath(kindMod, kitKept)}, {Path: kitPath(kindZip, kitKept)}}
	if len(got) != 1 || got[0].Name != kitModule || got[0].Version != kitKept || !reflect.DeepEqual(got[0].Files, want) {
		t.Fatalf("probes %+v, want one of %s %s with %v", got, kitModule, kitKept, want)
	}
	for _, c := range []struct {
		method, path string
		code         int
	}{
		{http.MethodGet, kitPath(kindZip, kitKept), http.StatusOK},
		{http.MethodHead, kitPath(kindMod, kitKept), http.StatusOK},
		{http.MethodGet, kitPath(kindList, ""), http.StatusOK},
		{http.MethodHead, kitPath(kindZip, "v3.0.0"), http.StatusNotFound},
	} {
		if code := serve(c.method, c.path); code != c.code {
			t.Errorf("%s %s: %d, want %d", c.method, c.path, code, c.code)
		}
		if got := seen(); len(got) != 0 {
			t.Errorf("%s %s told %d probes, want none", c.method, c.path, len(got))
		}
	}
}

// TestR_GO_010_AFillIsStoredAsTheUpstreamSentItOrNotAtAll: a remote's zip that the go command refuses (a go.mod below the root, a zip of
// another module) is refused with 502 and nothing to store, so is a .mod that is none; a zip with what a publish leaves out (a vendored
// package, a folder entry) is taken under the h1: hash of the bytes as they came, and a fork's .mod and zip, whose module line names
// another module, are. A .mod stored first gives the version its row; the zip after it becomes the version's lead and gives it
// both hashes. The zip streams to the client that leads its fetch, the engine withholding its last 64 KiB until the hook accepted it
// (Q-GO-46); the .mod is held until the hook took it. Milliseconds; zips of a few hundred bytes.
func TestR_GO_010_AFillIsStoredAsTheUpstreamSentItOrNotAtAll(t *testing.T) {
	h := remoteHost(kitRemote())
	v := "v1.0.0"
	zip, mod := kitPath(kindZip, v), kitPath(kindMod, v)
	caps := formats.CapabilitiesOf(h.Format()).Remote
	if caps.Fill == nil || caps.FillStreams == nil {
		t.Fatalf("the remote adapter's fill hook = %v, streams %v: want a hook that streams", caps.Fill, caps.FillStreams)
	}
	for p, want := range map[string]bool{zip: true, mod: false} {
		if !caps.Fill.InspectsFill(formats.Path{Path: p}) || caps.FillStreams.StreamsFill(formats.Path{Path: p}) != want {
			t.Errorf("%s: inspected %v, streams %v; want inspected, streams %v", p, caps.Fill.InspectsFill(formats.Path{Path: p}),
				caps.FillStreams.StreamsFill(formats.Path{Path: p}), want)
		}
	}
	at := time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)
	refused := map[string]struct {
		path string
		data []byte
	}{
		"a zip with a go.mod below the root": {zip, moduleZip(kitModule, v, "x", map[string]string{"tools/go.mod": "module " + kitModule + "/tools\n"})},
		"a zip of another module":            {zip, moduleZip("git.example.com/acme/other", v, "x", nil)},
		"a .mod that is no go.mod at all":    {mod, []byte("<html>not found</html>\n")},
	}
	for name, c := range refused {
		_, err := inspectFill(h, c.path, c.data)
		if errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("%s: %v, want 502 upstream_error", name, err)
		}
	}
	const forked = "module git.example.com/acme/original\n"
	for name, c := range map[string]struct {
		path string
		data []byte
	}{
		"a zip with a vendored package and a folder entry": {zip, zipOf(
			zipEntry{name: kitModule + "@" + v + "/", modified: at},
			zipEntry{name: kitModule + "@" + v + "/go.mod", body: "module " + kitModule + "\n", modified: at},
			zipEntry{name: kitModule + "@" + v + "/src/vendor/example.org/dep/dep.go", body: "package dep\n", modified: at},
		)},
		"a fork's zip":  {zip, moduleZip(kitModule, v, "x", map[string]string{"go.mod": forked})},
		"a fork's .mod": {mod, []byte(forked)},
	} {
		ins, err := inspectFill(h, c.path, c.data)
		if err != nil {
			t.Errorf("%s: %v, want it taken", name, err)
			continue
		}
		var fx rows.Facts
		want, _ := gomodfile.Hash(c.data)
		if c.path == zip {
			file := filepath.Join(t.TempDir(), "m.zip")
			if err := os.WriteFile(file, c.data, 0o600); err != nil {
				t.Fatal(err)
			}
			if want, err = dirhash.HashZip(file, dirhash.Hash1); err != nil {
				t.Fatal(err)
			}
		}
		if err := json.Unmarshal(ins.Payload.(*fillFile).facts, &fx); err != nil || (fx.ZipHash != want && fx.ModHash != want) || fx.Module != kitModule {
			t.Errorf("%s: %+v (%v), want %s of %s", name, fx, err, want, kitModule)
		}
	}
	// R-CUR-034: a file over Quader's bound of its size carries the bound through the fill's wrappers, so a download names it as Quader's
	// and does not retry it. The spool only says its size; nothing of it is held.
	base, _ := url.Parse(kitUpstream)
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}
	for p, want := range map[string]errs.Bound{
		mod: {Key: errs.BoundGoModBytes, Limit: gomodfile.MaxBytes, Value: gomodfile.MaxBytes + 1},
		zip: {Key: errs.BoundModuleZipBytes, Limit: modzip.MaxZipBytes, Value: modzip.MaxZipBytes + 1},
	} {
		_, err := caps.Fill.InspectFill(context.Background(), rc, formats.Path{Path: p}, sizedSpool{formattest.Spool(nil), want.Value})
		if b, ok := errs.BoundOf(err); errs.KindOf(err) != errs.UpstreamFailed || !ok || b != want {
			t.Errorf("%s of %d bytes: %v with the bound %+v (%t), want 502 with %+v", p, want.Value, err, b, ok, want)
		}
	}

	ctx := context.Background()
	modBytes := []byte("module " + kitModule + "\n\ngo 1.24\n")
	ins, err := inspectFill(h, mod, modBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: mod}, mediaMod, modBytes, ins); err != nil {
		t.Fatal(err)
	}
	vs, _, err := h.Packages().Versions(ctx, h.Ref(), kitModule)
	if err != nil || len(vs) != 1 || vs[0].Version != v {
		t.Fatalf("after the .mod: %+v %v, want the version's row", vs, err)
	}
	if _, found, _ := twinOf(h).Version(ctx, nil, 1, kitModule, v); found {
		t.Error("the .mod alone wrote the version's row of both hashes, which only the zip knows")
	}
	zipBytes := moduleZip(kitModule, v, "a", nil)
	if ins, err = inspectFill(h, zip, zipBytes); err != nil {
		t.Fatal(err)
	}
	c, err := h.Fill(ctx, formats.Path{Path: zip}, mediaZip, zipBytes, ins)
	if err != nil {
		t.Fatal(err)
	}
	vs, _, _ = h.Packages().Versions(ctx, h.Ref(), kitModule)
	var fx rows.Facts
	if len(vs) != 1 || vs[0].LeadItem != c.Item.ID || json.Unmarshal(vs[0].Attributes, &fx) != nil || fx.ZipHash == "" || fx.ModHash == "" {
		t.Errorf("after the zip: %+v, want one version led by the zip with both hashes in its facts", vs)
	}
	row, found, _ := twinOf(h).Version(ctx, nil, 1, kitModule, v)
	if !found || row.ZipHash != fx.ZipHash || row.ModHash != fx.ModHash {
		t.Errorf("the version's row %+v, want the zip's hashes %s %s", row, fx.ZipHash, fx.ModHash)
	}
}

// TestR_API_086_ARemotesFillWritesTheRowsOfWhoItDependsOn: the .mod or zip a remote stores gives the version the modules its go.mod
// requires, handed to the port's PutVersionFacts in the fill's commit as a publish's are (R-GO-020), the .mod's when it creates the
// version and the zip's when it joins it; so "Used by" and the filter dependsOn read a remote's module at once rather than after the task
// describe's next run. Unit, a go.mod of a few lines and a zip of a few hundred bytes.
func TestR_API_086_ARemotesFillWritesTheRowsOfWhoItDependsOn(t *testing.T) {
	h := remoteHost(kitRemote())
	ctx := context.Background()
	v := "v1.0.0"
	gomod := "module " + kitModule + "\n\ngo 1.24\n\nrequire (\n\tgit.example.com/acme/dep v1.2.0\n\tgit.example.com/acme/far v0.3.0 // indirect\n)\n"
	requires := func(step string) {
		t.Helper()
		vs, _, err := h.Packages().Versions(ctx, h.Ref(), kitModule)
		if err != nil || len(vs) != 1 {
			t.Fatalf("after the %s: %+v %v, want the version's row", step, vs, err)
		}
		tw := twinOf(h)
		tw.mu.Lock()
		fx, ok := tw.facts[int64(vs[0].ID)]
		tw.mu.Unlock()
		want := []rows.Require{{Path: "git.example.com/acme/dep", Version: "v1.2.0"}, {Path: "git.example.com/acme/far", Version: "v0.3.0", Indirect: true}}
		if !ok || !reflect.DeepEqual(fx.Requires, want) {
			t.Errorf("after the %s PutVersionFacts got %+v (handed: %v), want the go.mod's requirements %+v", step, fx.Requires, ok, want)
		}
	}
	mod := kitPath(kindMod, v)
	ins, err := inspectFill(h, mod, []byte(gomod))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: mod}, mediaMod, []byte(gomod), ins); err != nil {
		t.Fatal(err)
	}
	requires(".mod")
	twinOf(h).mu.Lock()
	clear(twinOf(h).facts)
	twinOf(h).mu.Unlock()
	zip := kitPath(kindZip, v)
	zipBytes := moduleZip(kitModule, v, "a", map[string]string{"go.mod": gomod})
	if ins, err = inspectFill(h, zip, zipBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: zip}, mediaZip, zipBytes, ins); err != nil {
		t.Fatal(err)
	}
	requires("zip")
}

// TestR_GO_011_AnUpstreamsListHasEachVersionOnce: a version the upstream's list repeats, and a held one it names too, stands once, in the
// list's order with the held ones after it. Unit, bytes.
func TestR_GO_011_AnUpstreamsListHasEachVersionOnce(t *testing.T) {
	vs := listed([]byte("v1.2.0\nv1.0.0 2024-01-01T00:00:00Z\n\nv1.2.0\nnot one\nv1.0.0\nv1.1.0"), "example.com/a")
	if want := []string{"v1.2.0", "v1.0.0", "v1.1.0"}; !slices.Equal(vs, want) {
		t.Fatalf("the list reads %v, want %v", vs, want)
	}
	if got, want := withHeld(vs, []string{"v1.0.0", "v0.9.0"}), []string{"v1.2.0", "v1.0.0", "v1.1.0", "v0.9.0"}; !slices.Equal(got, want) {
		t.Errorf("with the held versions %v, want %v", got, want)
	}
}

// TestR_GO_010_AVersionLeavesTheListsWithItsLastCachedFile: a version whose zip left the cache stays listed by its .mod and leaves with it,
// while the row of its two hashes stays, which the next fetch is held to (R-GO-007). Unit, a go.mod of a line and a zip of a few hundred
// bytes.
func TestR_GO_010_AVersionLeavesTheListsWithItsLastCachedFile(t *testing.T) {
	const v = "v1.0.0"
	ctx, h := t.Context(), remoteHost(kitRemote())
	mod, zip := kitPath(kindMod, v), kitPath(kindZip, v)
	for p, b := range map[string][]byte{mod: []byte("module " + kitModule + "\n\ngo 1.24\n"), zip: moduleZip(kitModule, v, "a", nil)} {
		ins, err := inspectFill(h, p, b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.Fill(ctx, formats.Path{Path: p}, "", b, ins); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Remove(ctx, nil, "delete", zip); err != nil {
		t.Fatal(err)
	}
	if left := h.StoredVersions(); len(left) != 1 || left[0].LeadPath != mod {
		t.Fatalf("with its .mod cached the remote lists %+v, want the version led by %s", left, mod)
	}
	if err := h.Remove(ctx, nil, "delete", mod); err != nil {
		t.Fatal(err)
	}
	if left := h.StoredVersions(); len(left) != 0 {
		t.Errorf("without a cached file the remote lists %+v", left)
	}
	if row, found, err := twinOf(h).Version(ctx, nil, h.Ref().ID, kitModule, v); err != nil || !found || row.ZipHash == "" || row.ModHash == "" {
		t.Errorf("the row of the two hashes: %+v %t %v, want it kept", row, found, err)
	}
}
