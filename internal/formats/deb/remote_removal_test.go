package deb

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// TestR_DEB_037_AVersionLeavesTheListWithItsCachedFileWhateverTheFileIsCalled: a remote lists what it holds. The version of a cached
// package file goes with the file when the name does not say the package, or says another than the file's control data, and the package
// that only the name says gets no row (R-DEB-036, R-DEB-037, Q-DEB-17230).
func TestR_DEB_037_AVersionLeavesTheListWithItsCachedFileWhateverTheFileIsCalled(t *testing.T) {
	for _, tc := range []struct{ name, path, pkg string }{
		{"the name says the package", "pool/main/t/tool/tool_1.0_amd64.deb", "tool"},
		{"the name does not say the package", "pool/tool-1.0-amd64.deb", "tool"},
		{"the name says nothing", "download/latest.deb", "tool"},
		{"the name says another package", "pool/main/o/other/other_1.0_amd64.deb", "tool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			d, err := debgen.Build(debgen.Hello(tc.pkg, "1:1.0", "amd64"))
			if err != nil {
				t.Fatal(err)
			}
			tw := newTwin()
			f, p := New(), formats.Path{Path: tc.path}
			h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: twinPort{twinStore: tw}, Resolver: noShadow{}})
			ins, err := remoteAdapter{f: f}.InspectFill(ctx, formats.RemoteContext{}, p, formattest.Spool(d.Bytes))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := h.Fill(ctx, p, MediaType, d.Bytes, ins); err != nil {
				t.Fatal(err)
			}
			_, v, ok := h.VersionRows(tc.pkg, "1:1.0")
			if !ok {
				t.Fatalf("the remote lists %+v, want %s 1:1.0", h.StoredVersions(), tc.pkg)
			}
			tw.packages[int64(v.ID)] = tc.pkg
			before := h.RevSeq(tc.pkg)
			if err := h.Remove(ctx, nil, "delete", tc.path); err != nil {
				t.Fatal(err)
			}
			if left := h.StoredVersions(); len(left) != 0 {
				t.Errorf("the remote lists %+v after its only file left the cache", left)
			}
			if h.RevSeq(tc.pkg) <= before {
				t.Errorf("the revision of %s stayed %d", tc.pkg, before)
			}
			if h.RevSeq("other") != 0 {
				t.Error("the removal wrote a row for the package only the file's name says")
			}
		})
	}
}
