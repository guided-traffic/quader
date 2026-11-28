package deb

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// TestR_API_086_AnArchitecturesFileThatGoesTakesItsRelationsAlong: when one architecture's file of a version goes to the trash while
// another stays, the version's dependency rows are written again from the files left, and again when the file comes back; the last file
// of a version takes the version along instead. Unit over the kit's host and the twin, milliseconds, two generated packages of a few
// hundred bytes.
func TestR_API_086_AnArchitecturesFileThatGoesTakesItsRelationsAlong(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Data: twinPort{twinStore: tw}, Resolver: noShadow{}})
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
	// Both files go: the first leaves the other's relations, the last takes the version along and writes nothing.
	if err := h.Remove(context.Background(), nil, "delete", arm, poolPath("1.0-1")); err != nil {
		t.Fatal(err)
	}
	if len(tw.rewritten) != 3 {
		t.Errorf("after both went: rewritten %v", tw.rewritten)
	}
}
