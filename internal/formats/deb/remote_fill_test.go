package deb

import (
	"context"
	"crypto/sha256"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// TestR_DEB_036_AStoredPackageFileHasTheVersionItsOwnControlDataDeclares: the fill of a binary package file reads the file's control data
// (the hook streams, so the leader of a large package gets its bytes while they arrive) and lists the file under the version it declares,
// with its epoch, in the fill's transaction: a stored file never waits for a parse of its index to have the version the delivery rules
// hold it to, and one no parsed index lists has it too. An index row that lists the file's digest under another version is a signed
// index that does not describe the file: 502 upstream_package_mismatch and no row. A row of the path with another digest describes
// other bytes, so the file's own version stands; a file whose control data Quader refuses is listed by its index row as before and marked
// with the code its upload is refused with, listed or not, which keeps it out of a local repository (deb.unread, Q-DEB-1170).
func TestR_DEB_036_AStoredPackageFileHasTheVersionItsOwnControlDataDeclares(t *testing.T) {
	const path = "pool/main/h/hello/hello_2.0-1_amd64.deb"
	d, err := debgen.Build(debgen.Hello("hello", "1:2.0-1", "amd64"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(d.Bytes)
	f := New()
	caps := formats.CapabilitiesOf(f).Remote
	if caps.Fill == nil || caps.FillStreams == nil || !caps.FillStreams.StreamsFill(formats.Path{Path: path}) {
		t.Fatalf("the remote adapter's fill hook = %v, streams %v: want a hook that streams", caps.Fill, caps.FillStreams)
	}
	for p, want := range map[string]bool{
		path: true, "pool/main/h/hello/hello_2.0-1_all.udeb": true, "pool/main/h/hello/hello_2.0-1.dsc": false,
		"pool/main/h/hello/hello_2.0.orig.tar.gz": false, "dists/stable/main/binary-amd64/Packages.gz": false,
	} {
		if got := caps.Fill.InspectsFill(formats.Path{Path: p}); got != want {
			t.Errorf("InspectsFill(%s) = %v, want %v", p, got, want)
		}
	}
	ctx := context.Background()
	inspect := func(body []byte) *formats.Inspection {
		t.Helper()
		ins, err := caps.Fill.InspectFill(ctx, formats.RemoteContext{}, formats.Path{Path: path}, formattest.Spool(body))
		if err != nil {
			t.Fatalf("InspectFill: %v", err)
		}
		return ins
	}
	if ins := inspect(d.Bytes); ins == nil || ins.Package != "hello" || ins.Version != "1:2.0-1" {
		t.Fatalf("the inspection of the package = %+v, want hello 1:2.0-1", ins)
	}
	if ins := inspect([]byte("no package")); ins == nil || ins.Package != "" || ins.Version != "" {
		t.Fatalf("the inspection of a file Quader cannot read = %+v, want one that names no package: the file is stored as it came", ins)
	}

	// fill commits the file with the inspection of body under the index rows given, and returns the versions of hello and the code the
	// file is marked with (deb.unread, "" for none).
	unread := ""
	fill := func(body []byte, entries map[string]rows.Entry) ([]string, error) {
		t.Helper()
		port := entryPort{twinPort: twinPort{twinStore: newTwin()}, entries: entries}
		h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: port, Resolver: noShadow{}, Remote: &formattest.MemRemote{}})
		it := h.PutItem(path, MediaType, body)
		bsum := sha256.Sum256(body)
		err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return f.OnCommit(ctx, tx, formats.CommitEvent{
				Origin: formats.OriginFill, Repo: h.Ref(), Item: it, Path: formats.Path{Path: path}, Digests: formats.Digests{SHA256: bsum[:]},
				Inspection: inspect(body), Packages: w, Data: port,
			})
		})
		unread = h.ItemProperties(it.ID)["deb.unread"]
		vs, _, _ := h.Packages().Versions(ctx, h.Ref(), "hello")
		out := make([]string, 0, len(vs))
		for _, v := range vs {
			out = append(out, v.Version)
		}
		return out, err
	}
	listed := func(version string, digest [32]byte) map[string]rows.Entry {
		return map[string]rows.Entry{path: {Package: "hello", Version: version, Architecture: "amd64", Path: path, SHA256: digest}}
	}
	odd, err := debgen.Build(debgen.Hello("Hello_World", "1:2.0-1", "amd64"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		body    []byte
		entries map[string]rows.Entry
		want    string
		unread  string
	}{
		{"no parsed index lists it", d.Bytes, nil, "1:2.0-1", ""},
		{"its index lists it", d.Bytes, listed("1:2.0-1", sum), "1:2.0-1", ""},
		{"the newest index lists other bytes at the path", d.Bytes, listed("2.0-1", [32]byte{1}), "1:2.0-1", ""},
		{"Quader cannot read it and its index lists it", []byte("no package"), listed("1:2.0-1", sha256.Sum256([]byte("no package"))), "1:2.0-1", errs.CodeDebInvalidArchive},
		{"its name is outside the grammar and its index lists it", odd.Bytes, listed("1:2.0-1", sha256.Sum256(odd.Bytes)), "1:2.0-1", errs.CodeDebInvalidControl},
	} {
		if vs, err := fill(c.body, c.entries); err != nil || len(vs) != 1 || vs[0] != c.want || unread != c.unread {
			t.Errorf("%s: versions %v, marked %q, %v; want %s, marked %q", c.name, vs, unread, err, c.want, c.unread)
		}
	}
	for name, entries := range map[string]map[string]rows.Entry{"no index lists": nil, "an index lists with other bytes": listed("1:2.0-1", sum)} {
		if vs, err := fill([]byte("no package"), entries); err != nil || len(vs) != 0 || unread == "" {
			t.Errorf("a file Quader cannot read and %s: versions %v, marked %q, %v; want none and the mark", name, vs, unread, err)
		}
	}
	vs, err := fill(d.Bytes, listed("2.0-1", sum))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamPackageMismatch || len(vs) != 0 {
		t.Errorf("a file its index lists under another version: versions %v, %v; want 502 upstream_package_mismatch and none", vs, err)
	}
}
