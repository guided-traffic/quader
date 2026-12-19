package apk

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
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
// of the index takes (Q-CUR-297, Q-CUR-298): the first of apk.mirror.directories, else the directory the connection test probes, the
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
		{"https://cdn.alpinelinux.org/", `{"mirror":{"directories":["v3.21/community/aarch64"]}}`, []string{"v3.21", "community", "aarch64"}},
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
		// A remote with mirror directories asks the upstream for their indexes, which a catalogue's upstream does not store (Q-APK-43).
		if err != nil || p.Found || !p.Indexed || p.IndexesRead || !slices.Equal(p.FirstIndex, c.want) || (reads() != 0) == (c.settings == "") {
			t.Errorf("Package(curl) of %s %s = %+v, %v after %d reads; want not found, indexed, no index read, the first index %v",
				c.base, c.settings, p, err, reads(), c.want)
		}
	}
}

// TestR_CUR_007_AReadOfAnApkIndexNamesOneDirectory: the level of a read of the index is an architecture directory of the tree, at least
// its path and its architecture; the subject is the directory's path; a level of one part, or of a part that is no directory's name, is
// no level (Q-CUR-297). Unit, microseconds, no data.
func TestR_CUR_007_AReadOfAnApkIndexNamesOneDirectory(t *testing.T) {
	for _, path := range [][]string{{"latest-stable", "main", "x86_64"}, {"releases", "25.12.6", "packages", "x86_64", "base"}} {
		if s, ok := (remoteAdapter{}).IndexLevel(path); !ok || s != strings.Join(path, "/") {
			t.Errorf("IndexLevel(%q) = %q, %v; want the directory", path, s, ok)
		}
	}
	for _, path := range [][]string{nil, {"x86_64"}, {"v3.21/main", "x86_64"}, {"..", "x86_64"}, {"-", "keys"}, {"main", ""}} {
		if s, ok := (remoteAdapter{}).IndexLevel(path); ok {
			t.Errorf("IndexLevel(%q) = %q; want no level", path, s)
		}
	}
}
