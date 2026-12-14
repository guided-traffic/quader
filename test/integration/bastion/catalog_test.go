//go:build integration

package bastion

import (
	"bytes"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_099_TheAnonymousCatalogComesFromThePublicCatalogue: with the web interface on, the anonymous /v2/_catalog through a
// Bastion lists the public images of the public catalogue byte for byte as the main installation answers an anonymous caller at the
// Bastion's host, and costs the main installation no request (R-BAS-099 row 14, Q-BAS-565). Integration, two images of 1 KiB layers,
// one run of the catalogue's builder and a poll of 1 s: about 8.5 s, of which the builder's run and the Bastion's poll are about 5 s.
func TestR_BAS_099_TheAnonymousCatalogComesFromThePublicCatalogue(t *testing.T) {
	w := ociWorld(t, worldOptions{
		Role:     "all",
		Switches: func(string) iface.Switches { return iface.Switches{GUI: true} },
	})
	w.mustAPI("PUT", "/api/v1/projects/"+testenv.DefaultProject+"/visibility", http.StatusOK, map[string]any{"level": "public"}, "If-Match", "*")
	w.mustAPI("PATCH", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+ociLocal[len(testenv.DefaultProject)+1:], http.StatusOK, map[string]any{"visibility": map[string]any{"artifacts": "public"}},
		"If-Match", "*", "Content-Type", "application/merge-patch+json")
	w.pushImage("app", newOCIImage("app"), "1")
	w.pushImage("tools/cli", newOCIImage("cli"), "1")
	// The Bastion starts before the builder's run, so its first poll after the run brings the catalogue.
	b := w.newBastion(t, bastionOptions{Settings: "  gui:\n    poll_interval: 1s\n"}).wait()
	w.runBuilder()
	r := b.reps[0]
	want := []string{ociLocal + "/app", ociLocal + "/tools/cli"}
	testenv.WaitFor(t, "the images in the Bastion's catalogue", 30*time.Second, func() bool {
		names, err := r.srv.Catalogue().RegistryNames("oci")
		return err == nil && slices.Equal(names, want)
	})

	main := w.atBastionHost("/v2/_catalog", "")
	m := w.front.Mark()
	got := r.do(t, "GET", "/v2/_catalog", callOpts{addr: "203.0.113.20"})
	if got.Status != http.StatusOK || main.Status != http.StatusOK || !bytes.Equal(got.Body, main.Body) {
		t.Fatalf("the anonymous catalog: the Bastion %d %s, the main installation %d %s", got.Status, got.Body, main.Status, main.Body)
	}
	page := r.do(t, "GET", "/v2/_catalog?n=1", callOpts{addr: "203.0.113.20"})
	if page.Header.Get("Link") != `</v2/_catalog?last=`+ociLocal+`/app&n=1>; rel="next"` {
		t.Fatalf("the first page's Link: %q", page.Header.Get("Link"))
	}
	if fw := w.front.Forwards(m, "/v2/_catalog"); len(fw) != 0 {
		t.Fatalf("the anonymous catalog cost the main installation %d requests", len(fw))
	}
}
