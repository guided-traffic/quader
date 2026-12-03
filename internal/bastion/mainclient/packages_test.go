package mainclient_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_087_TheClientAndTheFakeSpeakTheVersionWithPackages: at the interface version of this build the client reads a
// forwarded response's package from its marking and strips both headers (R-BAS-082).
func TestR_BAS_087_TheClientAndTheFakeSpeakTheVersionWithPackages(t *testing.T) {
	r := newRig(t, nil)
	r.main.SetForward(func(w http.ResponseWriter, _ *http.Request) {
		r.main.Mark(w, iface.Marking{
			Class: iface.ClassArtifact, Repository: "web/deb", Read: iface.ReadPartial, Subject: iface.Subject{Kind: iface.SubjectAnonymous},
			Package: "g++", PackageRead: iface.ReadFull,
		})
		_, _ = w.Write([]byte("deb"))
	})
	resp, err := r.c.Do(context.Background(), forward(http.MethodGet, "/api/deb/web/deb/pool/main/g/g++/g++_1_all.deb"))
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Marked || resp.Marking.Interface != iface.InterfaceVersion || resp.Marking.Package != "g++" || resp.Marking.PackageRead != iface.ReadFull ||
		resp.Header.Get(iface.HeaderPackage) != "" || resp.Header.Get(iface.HeaderPackageRead) != "" || closeBody(t, resp) != "deb" {
		t.Fatalf("marking = %+v marked %v, header %v", resp.Marking, resp.Marked, resp.Header)
	}
}
