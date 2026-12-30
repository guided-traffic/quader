package index

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/membertag"
)

// TestR_DEB_025_TheCachedOnlyIndexListsOfARemoteMemberOnlyTheFilesItHolds: one pass over the members writes the index every caller reads
// and the cached-only one (Q-DEB-148). The cached-only index lists a local member's paragraphs, and of a remote member those whose file it
// holds with the paragraph's SHA-256; a version a remote member lists without holding it comes from a later member that holds it. The
// main index is the same as without the variant. Data: five paragraphs of a few hundred bytes.
func TestR_DEB_025_TheCachedOnlyIndexListsOfARemoteMemberOnlyTheFilesItHolds(t *testing.T) {
	local := para("app", "1.0", "amd64", "pool/a/app_1.0_amd64.deb")
	debian := para("app", "1.0", "amd64", "pool/main/a/app_1.0_amd64.deb") + "\n" +
		para("held", "1.0", "amd64", "pool/main/h/held_1.0_amd64.deb") + "\n" +
		para("tool", "2.0", "amd64", "pool/main/t/tool_2.0_amd64.deb")
	mirror := para("tool", "2.0", "amd64", "pool/main/t/tool_2.0_amd64.deb")
	holding := func(paths ...string) func([]rows.HeldFile) ([]bool, error) {
		return func(files []rows.HeldFile) ([]bool, error) {
			out := make([]bool, len(files))
			for i, f := range files {
				for _, p := range paths {
					out[i] = out[i] || f.Path == p && f.SHA256 == strings.Repeat("a", 64)
				}
			}
			return out, nil
		}
	}
	tagMirror := membertag.Of(3)
	var main, cached Plain
	seen, cachedSeen := NewSeen(0), NewSeen(0)
	for _, m := range []struct {
		tag, doc string
		holds    func([]rows.HeldFile) ([]bool, error)
	}{
		{tagLocal, local, nil},
		{tagRemote, debian, holding("pool/main/h/held_1.0_amd64.deb")},
		{tagMirror, mirror, holding("pool/main/t/tool_2.0_amd64.deb")},
	} {
		v := &Variant{W: &cached, Seen: cachedSeen, Holds: m.holds}
		if _, err := MergeMember(context.Background(), &main, seen, m.tag, strings.NewReader(m.doc), keepAll, v); err != nil {
			t.Fatal(err)
		}
	}
	sources := func(b []byte) map[string]string {
		out := map[string]string{}
		for _, p := range paragraphs(t, b) {
			out[p.Value("Package")] = strings.Split(p.Value("Filename"), "/")[1]
		}
		return out
	}
	if got, want := sources(main.Bytes()), map[string]string{"app": tagLocal, "held": tagRemote, "tool": tagRemote}; !maps.Equal(got, want) {
		t.Errorf("the index every caller reads: %v, want %v", got, want)
	}
	if got, want := sources(cached.Bytes()), map[string]string{"app": tagLocal, "held": tagRemote, "tool": tagMirror}; !maps.Equal(got, want) {
		t.Errorf("the cached-only index: %v, want %v", got, want)
	}
}
