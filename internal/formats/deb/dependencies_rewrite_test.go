package deb

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// TestR_API_086_AnArchitecturesFileThatGoesTakesItsRelationsAlong: when one architecture's file of a version goes to the trash while
// another stays, the version's dependency rows are written again from the files left, and again when the file comes back; the files of
// every architecture removed together take the version along once (R-DEB-013: a cleanup rule removes a whole version in one removal, and
// a second removal of the version refused the whole removal). Unit over the kit's host and the twin, which counts the files left as the
// SQL does (only live items), milliseconds, two generated packages of a few hundred bytes.
func TestR_API_086_AnArchitecturesFileThatGoesTakesItsRelationsAlong(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Data: twinPort{twinStore: tw}, Resolver: noShadow{}})
	tw.live = func(p string) bool { _, ok := h.LiveItems(p)[p]; return ok }
	for _, arch := range []string{"amd64", "arm64"} {
		d, err := debgen.Build(debgen.Hello("hello", "1.0-1", arch))
		if err != nil {
			t.Fatal(err)
		}
		q := url.Values{"distribution": {"stable"}, "component": {"main"}}
		r, err := h.Serve(context.Background(), http.MethodPut, "upload/hello_1.0-1_"+arch+".deb", bytes.NewReader(d.Bytes), false,
			func(r *http.Request) { r.URL.RawQuery = q.Encode() })
		if err != nil || r.Code != http.StatusCreated {
			t.Fatalf("upload %s: %v %d %s", arch, err, r.Code, r.Body.String())
		}
	}
	arm := "pool/h/hello/hello_1.0-1_arm64.deb"
	if err := h.Remove(context.Background(), nil, "trash", arm); err != nil {
		t.Fatal(err)
	}
	if len(tw.rewritten) != 1 || tw.rewritten[0] == 0 {
		t.Fatalf("after the trash: rewritten %v", tw.rewritten)
	}
	if err := h.Restore(context.Background(), nil, arm); err != nil {
		t.Fatal(err)
	}
	if len(tw.rewritten) != 2 || tw.rewritten[1] != tw.rewritten[0] {
		t.Fatalf("after the restore: rewritten %v", tw.rewritten)
	}
	// Both files go in one removal: neither has a file of the version left, the first takes the version along, the second finds it gone,
	// and nothing is written again.
	if err := h.Remove(context.Background(), nil, "delete", arm, poolPath("1.0-1")); err != nil {
		t.Fatal(err)
	}
	if len(tw.rewritten) != 2 {
		t.Errorf("after both went: rewritten %v", tw.rewritten)
	}
	if vs := h.StoredVersions(); len(vs) != 0 {
		t.Errorf("after both went the versions %v stay", vs)
	}
}

// TestR_STOR_023_ARestoreFromTheTrashIsJournaled: the trash journals a package file's deletion, so its restore journals
// deb.package.restored, whose replay after a backup restore lifts the mark the deletion's replay writes (storage.md Q-STOR-777). Unit over
// the kit's host and the twin, milliseconds, one generated package of a few hundred bytes.
func TestR_STOR_023_ARestoreFromTheTrashIsJournaled(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Data: twinPort{twinStore: tw}, Resolver: noShadow{}})
	tw.live = func(p string) bool { _, ok := h.LiveItems(p)[p]; return ok }
	d, err := debgen.Build(debgen.Hello("hello", "1.0-1", "amd64"))
	if err != nil {
		t.Fatal(err)
	}
	q := url.Values{"distribution": {"stable"}, "component": {"main"}}
	r, err := h.Serve(context.Background(), http.MethodPut, "upload/hello_1.0-1_amd64.deb", bytes.NewReader(d.Bytes), false,
		func(r *http.Request) { r.URL.RawQuery = q.Encode() })
	if err != nil || r.Code != http.StatusCreated {
		t.Fatalf("upload: %v %d %s", err, r.Code, r.Body.String())
	}
	p := poolPath("1.0-1")
	if err := h.Remove(context.Background(), nil, "trash", p); err != nil {
		t.Fatal(err)
	}
	if err := h.Restore(context.Background(), nil, p); err != nil {
		t.Fatal(err)
	}
	if want := []string{"deb.package.deleted " + p, "deb.package.restored " + p}; !slices.Equal(tw.Events, want) {
		t.Fatalf("events %v, want %v", tw.Events, want)
	}
}
