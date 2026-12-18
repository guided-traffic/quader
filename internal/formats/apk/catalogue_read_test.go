package apk

import (
	"context"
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

// TestR_CUR_007_AnApkLookupBeforeAnyIndexIsReadSaysSo: a repository looks no name up, so before a client read an APKINDEX through the
// remote the lookup answers from no index, and says so instead of calling the package absent from the upstream.
func TestR_CUR_007_AnApkLookupBeforeAnyIndexIsReadSaysSo(t *testing.T) {
	f := New()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: newTwin()}), nil, nil)
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: "https://apk.upstream.test/"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.Remote().(formats.Catalogue).Package(context.Background(), u, "curl", discover.VersionsRequest{})
	if err != nil || p.Found || !p.Indexed || p.IndexesRead || reads() != 0 {
		t.Fatalf("Package(curl) = %+v, %v after %d reads; want not found, indexed, no index read, no read", p, err, reads())
	}
}
