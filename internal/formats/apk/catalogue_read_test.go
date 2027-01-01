package apk

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_AnApkLookupReadsApkAddAndThePackagesPage: what pkgs.alpinelinux.org and a Dockerfile show to copy reads as the package
// and the version name=version pins; a text of no package's name is the shape error.
func TestR_CUR_029_AnApkLookupReadsApkAddAndThePackagesPage(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"curl", "curl", ""},
		{"curl=8.11.1-r0", "curl", "8.11.1-r0"},
		{"curl>8", "curl", ""},
		{"RUN apk add --no-cache curl ca-certificates", "", ""},
		{"apk add --no-cache curl ca-certificates", "curl", ""},
		{"apk add -X https://dl-cdn.alpinelinux.org/alpine/edge/testing htop", "htop", ""},
		{"https://pkgs.alpinelinux.org/package/v3.21/main/x86_64/curl", "curl", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if c.name == "" {
			if err == nil {
				t.Errorf("ReadLookup(%q) = %+v; want the shape error", c.in, got)
			}
			continue
		}
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
}

// TestR_CUR_007_AnApkLookupBeforeAnyIndexIsReadSaysSo: a tree looks no name up, so before a client read an index through the remote the
// lookup answers from no index, and says so instead of calling the package absent from the upstream; it names the directory a first read
// of the index takes (Q-CUR-297, Q-CUR-298): the first of apk.directories, else the directory the connection test probes, the
// preset's (OpenWrt's release) or the format's (Alpine's newest stable main for x86_64). Unit, milliseconds, no document.
func TestR_CUR_007_AnApkLookupBeforeAnyIndexIsReadSaysSo(t *testing.T) {
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: newTwin()}), nil, nil)
	for _, c := range []struct {
		base, settings string
		want           []string
	}{
		{"https://apk.upstream.test/", "", []string{"latest-stable", "main", "x86_64"}},
		{"https://cdn.alpinelinux.org/", "", []string{"latest-stable", "main", "x86_64"}},
		{"https://downloads.openwrt.org/", "", []string{"releases", "25.12.6", "packages", "x86_64", "base"}},
		{"https://cdn.alpinelinux.org/", `{"directories":["v3.21/community/aarch64"]}`, []string{"v3.21", "community", "aarch64"}},
		{"https://apk.upstream.test/v3.25/main/", `{"directories":["x86_64"]}`, []string{"x86_64"}},
	} {
		var settings json.RawMessage
		if c.settings != "" {
			settings = json.RawMessage(c.settings)
		}
		u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: c.base, Settings: settings})
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.Remote().(formats.Catalogue).Package(context.Background(), u, "curl", discover.VersionsRequest{})
		// A remote that names its directories asks the upstream for their indexes, which a catalogue's upstream does not store (Q-APK-43).
		if err != nil || p.Found || !p.Indexed || p.IndexesRead || len(p.UnreadIndexes) == 0 || !slices.Equal(p.UnreadIndexes[0], c.want) || (reads() != 0) == (c.settings == "") {
			t.Errorf("Package(curl) of %s %s = %+v, %v after %d reads; want not found, indexed, no index read, %v the first unread",
				c.base, c.settings, p, err, reads(), c.want)
		}
	}
}

// TestR_CUR_007_AReadOfAnApkIndexNamesOneDirectory: the level of a read of the index is an architecture directory of the tree, one to
// seven directory names, the last the architecture's (Q-APK-8260), as parts or as one part with slashes, as the tab lists a directory
// (Q-UI-2394); the subject is the directory's path; a level of eight names, or of a part that is no directory's name, is no level
// (Q-CUR-297). Unit, microseconds, no data.
func TestR_CUR_007_AReadOfAnApkIndexNamesOneDirectory(t *testing.T) {
	for _, path := range [][]string{
		{"latest-stable", "main", "x86_64"}, {"releases", "25.12.6", "packages", "x86_64", "base"}, {"v3.21/main", "x86_64"}, {"x86_64"},
	} {
		if s, ok := (remoteAdapter{}).IndexLevel(path); !ok || s != strings.Join(path, "/") {
			t.Errorf("IndexLevel(%q) = %q, %v; want the directory", path, s, ok)
		}
	}
	for _, path := range [][]string{
		nil, {"a", "b", "c", "d", "e", "f", "g", "x86_64"}, {"..", "x86_64"}, {"-", "keys"}, {"main", ""}, {"main//x86_64"},
	} {
		if s, ok := (remoteAdapter{}).IndexLevel(path); ok {
			t.Errorf("IndexLevel(%q) = %q; want no level", path, s)
		}
	}
}

// TestR_APK_017_TheSettingsSchemaTakesTheDirectoriesTheLevelTakes: the patterns of apk.directories and apk.mirror.directories and
// indexDir take the same strings. It is one rule for the mirror, which reads the setting as written, and for the lookup and the comparison
// of a name's first publish, which hold each entry to the level's (Q-APK-8260). Unit, microseconds, no data.
func TestR_APK_017_TheSettingsSchemaTakesTheDirectoriesTheLevelTakes(t *testing.T) {
	type list struct {
		Items struct {
			MaxLength int    `json:"maxLength"`
			Pattern   string `json:"pattern"`
		} `json:"items"`
	}
	var schema struct {
		Properties struct {
			Directories list `json:"directories"`
			Mirror      struct {
				Properties struct {
					Directories list `json:"directories"`
				} `json:"properties"`
			} `json:"mirror"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(settingsSchema, &schema); err != nil {
		t.Fatal(err)
	}
	items := schema.Properties.Directories.Items
	if items != schema.Properties.Mirror.Properties.Directories.Items {
		t.Errorf("the tree's directories are bounded by %+v, a mirror's by %+v; want one rule", items, schema.Properties.Mirror.Properties.Directories.Items)
	}
	if items.Pattern == "" || items.MaxLength == 0 {
		t.Fatalf("the schema bounds no entry: %+v", items)
	}
	pattern := regexp.MustCompile(items.Pattern)
	long := strings.Repeat("a", 64)
	for d, want := range map[string]bool{
		"x86_64": true, "v3.25/main/x86_64": true, "a/b/c/d/e/f/x86_64": true, "a/b/c/d/e/f/g/x86_64": false,
		"": false, ".": false, "..": false, "a/..": false, "a//b": false, "a/": false, "/a": false, "-/keys": false, "a/-": false,
		"a b": false, "a%2Fb": false, "_a": false, long: true, long + "a": false,
	} {
		schemaTakes, levelTakes := len(d) <= items.MaxLength && pattern.MatchString(d), indexDir(d)
		if schemaTakes != want || levelTakes != want {
			t.Errorf("%q: the schema takes it %v, the level %v; want %v of both", d, schemaTakes, levelTakes, want)
		}
	}
}

// storedIndex gives the twin a stored index of a directory that lists each name once.
func storedIndex(tw *twin, dir string, names ...string) {
	es := make([]rows.RemoteEntry, 0, len(names))
	for _, n := range names {
		es = append(es, rows.RemoteEntry{IndexPath: dir + "/" + IndexV2, Dir: dir, Name: n, Version: "1.0-r0", Size: 2048})
	}
	if err := tw.PutRemoteIndex(context.Background(), nil, 1, rows.RemoteIndex{Path: dir + "/" + IndexV2, Dir: dir}, es); err != nil {
		panic(err)
	}
}

// TestR_CUR_007_AnApkMissNamesTheNextDirectoryNotRead: a lookup that finds nothing names the next directory the remote names whose index
// is not stored, in the preset's order (Q-CUR-301): on Alpine, after main, community, which lists neovim; once both are stored the miss
// names none. The top of the catalogue lists the named directories and one a client read, the unread marked, and a directory lists the
// names of its index (Q-UI-2394). Unit, milliseconds, a twin of a few rows, no request.
func TestR_CUR_007_AnApkMissNamesTheNextDirectoryNotRead(t *testing.T) {
	tw := newTwin()
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
	cat := f.Remote().(formats.Catalogue)
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://cdn.alpinelinux.org/"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const mainDir, community, edge = "latest-stable/main/x86_64", "latest-stable/community/x86_64", "edge/testing/x86_64"
	storedIndex(tw, mainDir, "curl", "musl")
	storedIndex(tw, edge, "hx")
	if p, err := cat.Package(ctx, u, "neovim", discover.VersionsRequest{}); err != nil || p.Found || !p.IndexesRead ||
		len(p.UnreadIndexes) != 1 || !slices.Equal(p.UnreadIndexes[0], strings.Split(community, "/")) {
		t.Errorf("Package(neovim) after main = %+v, %v; want not found, an index read and community unread", p, err)
	}
	top, err := cat.Children(ctx, u, discover.LevelRequest{})
	if err != nil || !slices.Equal(top.Levels, []string{mainDir, community, edge}) || !slices.Equal(top.Unread, []string{community}) {
		t.Errorf("Children(top) = %+v, %v; want main, community and edge/testing with community unread", top, err)
	}
	storedIndex(tw, community, "neovim", "ripgrep")
	if p, err := cat.Package(ctx, u, "neovim", discover.VersionsRequest{}); err != nil || !p.Found {
		t.Errorf("Package(neovim) after community = %+v, %v; want found", p, err)
	}
	if p, err := cat.Package(ctx, u, "htop", discover.VersionsRequest{}); err != nil || p.Found || !p.IndexesRead || p.UnreadIndexes != nil {
		t.Errorf("Package(htop) after every directory = %+v, %v; want not found, indexes read and none unread", p, err)
	}
	d, err := cat.Children(ctx, u, discover.LevelRequest{Level: discover.LevelRef{Path: []string{community}}})
	if err != nil || len(d.Packages) != 2 || d.Packages[0].Name != "neovim" || d.Packages[1].Name != "ripgrep" {
		t.Errorf("Children(community) = %+v, %v; want neovim and ripgrep", d, err)
	}
	if reads() != 0 {
		t.Errorf("the calls read the upstream %d times; want none", reads())
	}
}
