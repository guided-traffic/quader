package apk

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_APK_017_AMirrorStoresANameFromItsOwnDirectories: the plan of a name holds its file of each directory the mirror keeps whole, of
// the tree's directories in effect where it keeps none whole, and of no other directory the remote stored an index of, once where two
// indexes of a directory list it. The pass asks for every index of those directories, read before or not, and for no other; names are
// listed for a mirror that keeps directories whole alone. Milliseconds, rows in memory.
func TestR_APK_017_AMirrorStoresANameFromItsOwnDirectories(t *testing.T) {
	const a, b, outside, unread = "v3.25/main/x86_64", "v3.25/main/aarch64", "edge/main/x86_64", "v3.25/community/x86_64"
	member := func(tree, kept []string) json.RawMessage {
		raw, err := json.Marshal(map[string]any{"directories": tree, "mirror": map[string]any{"directories": kept}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for _, c := range []struct {
		name     string
		settings json.RawMessage
		stored   []string
		want     []string // the directories of the plan's files
		asked    []string // the directories whose indexes the pass asks for
		lists    bool
	}{
		{"the mirror's list alone", json.RawMessage(`{"mirror":{"directories":["` + a + `"]}}`), []string{a, b}, []string{a}, []string{a}, true},
		{"one of the two named directories", member([]string{a, b}, []string{a}), []string{a, b}, []string{a}, []string{a}, true},
		{"no list of its own", member([]string{a, b}, nil), []string{a, b, outside}, []string{b, a}, []string{a, b}, false},
		{"a named directory not read before", member([]string{a, unread}, nil), []string{a}, []string{a}, []string{a, unread}, false},
		{"no directory named", json.RawMessage(`{}`), append(alpineDirectories(), outside), alpineDirectories(), alpineDirectories(), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, tw := New(), newTwin()
			f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
			for _, d := range c.stored {
				for _, file := range []string{IndexV2, IndexV3} {
					if err := tw.PutRemoteIndex(t.Context(), nil, 1, rows.RemoteIndex{Path: d + "/" + file, Dir: d},
						[]rows.RemoteEntry{{IndexPath: d + "/" + file, Dir: d, Name: "libfoo", Version: "1.0-r0"}}); err != nil {
						t.Fatal(err)
					}
				}
			}
			u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://apk.upstream.test/", Settings: c.settings})
			if err != nil {
				t.Fatal(err)
			}
			pass := f.Remote().(discover.Lister)
			plan, err := pass.MirrorPlan(t.Context(), u, "libfoo")
			var got, want []string
			for _, i := range plan.Items {
				got = append(got, i.Path)
			}
			for _, d := range c.want {
				want = append(want, d+"/libfoo-1.0-r0.apk")
			}
			slices.Sort(got)
			slices.Sort(want)
			if err != nil || !slices.Equal(got, want) || reads() != 3*len(c.asked) {
				t.Errorf("the plan is %v, %v after %d reads; want %v after the three indexes of %v", got, err, reads(), want, c.asked)
			}
			methods, err := pass.MirrorMethods(t.Context(), u)
			if err != nil || slices.Contains(methods, discover.MethodListing) != c.lists {
				t.Errorf("the methods are %v, %v; want a listing %v", methods, err, c.lists)
			}
			if _, err := pass.MirrorNames(t.Context(), u, discover.PageRequest{Method: discover.MethodListing}); errors.Is(err, discover.ErrMethodUnavailable) == c.lists {
				t.Errorf("a listing answers %v, want one %v", err, c.lists)
			}
		})
	}
}

// alpineDirectories are the directories in effect for a remote that names none, at an address of no preset.
func alpineDirectories() []string {
	return []string{"latest-stable/main/x86_64", "latest-stable/community/x86_64"}
}
