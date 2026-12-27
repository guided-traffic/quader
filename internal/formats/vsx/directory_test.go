package vsx

import (
	"context"
	"io"
	"math/rand/v2"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// rangedHost counts the ranged reads of stored items a request makes.
type rangedHost struct {
	formats.Host
	reads *atomic.Int64
}

func (h rangedHost) Items() formats.ItemStore {
	return rangedItems{ItemStore: h.Host.Items(), reads: h.reads}
}

type rangedItems struct {
	formats.ItemStore
	reads *atomic.Int64
}

func (s rangedItems) OpenRange(ctx context.Context, it formats.Item, off, n int64) (io.ReadCloser, error) {
	s.reads.Add(1)
	return s.ItemStore.OpenRange(ctx, it, off, n)
}

// largeVSIX is the spec's .vsix with a script of n bytes that do not compress, so that the archive spans several of a read's blocks.
func largeVSIX(s vsxtest.Spec, n int) []byte {
	script := make([]byte, n)
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a fixed content of a test
	for i := range script {
		script[i] = byte(r.Uint32())
	}
	return vsxtest.VSIXWith(s, script)
}

// TestR_VSX_008_AStoredVSIXsDirectoryIsReadOnce: the first member asked of a stored .vsix reads the archive's directory, the next ones of
// any kind (a web resource, a document) only the blocks they lie in; another .vsix has a directory of its own. Unit: archives of 600 KiB in
// memory, the ranged reads counted.
func TestR_VSX_008_AStoredVSIXsDirectoryIsReadOnce(t *testing.T) {
	h := testHost(kitRemote(kitKept, kitRefused))
	if err := storedUpstream(kitRemote(kitKept, kitRefused))(h); err != nil {
		t.Fatal(err)
	}
	universal, linux := kitSpec(kitKept, ""), kitSpec(kitKept, "linux-x64")
	for _, s := range []vsxtest.Spec{universal, linux} {
		l, _ := parseStored(s.VSIXPath())
		ins := &formats.Inspection{
			Package: l.ext.id(), Version: l.version, Properties: map[string]string{propPlatform: string(l.platform)},
			Payload: &filled{signature: rows.SignatureNotSigned},
		}
		if _, err := h.Fill(context.Background(), formats.Path{Path: l.stored()}, mediaVSIX, largeVSIX(s, 600<<10), ins); err != nil {
			t.Fatal(err)
		}
	}
	var reads atomic.Int64
	get := func(p, want string) int64 {
		t.Helper()
		reads.Store(0)
		rq, err := h.NewRequest(context.Background(), http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.Host = rangedHost{Host: rq.Host, reads: &reads}
		if resp := h.ServeRequest(rq, false); resp.Code != http.StatusOK || resp.Body.String() != want {
			t.Fatalf("%s: %d %.80q", p, resp.Code, resp.Body)
		}
		return reads.Load()
	}
	pkg := "vscode/unpkg/kit/core/" + kitKept + "/extension/package.json"
	if n := get(pkg, string(vsxtest.PackageJSON(universal))); n < 2 {
		t.Fatalf("the first member read %d ranges, want the directory's and its own", n)
	}
	for range 3 {
		if n := get(pkg, string(vsxtest.PackageJSON(universal))); n != 1 {
			t.Errorf("a member of a .vsix read before took %d ranged reads, want its own 1", n)
		}
	}
	if n := get(pkg+"?targetPlatform=linux-x64", string(vsxtest.PackageJSON(linux))); n < 2 {
		t.Errorf("a member of another platform's .vsix took %d ranged reads, want its directory read", n)
	}
}
