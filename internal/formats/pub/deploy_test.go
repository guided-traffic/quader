package pub

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_PUB_011_ADeployIsTakenAtTheArchivesOwnPathOnly: a deploy by path stores an archive at packages/<name>/versions/<version>.tar.gz
// of its pubspec, a repeat of the same bytes is no change, and an archive at any other path (another version's, a folder) is 422
// content_refused naming its own path in canonicalPath. The path of a version written with a leading zero is its canonical form's, and
// Inspect takes the same path (Q-PUB-61). Through the test host over the twin, milliseconds, archives of about 400 bytes.
func TestR_PUB_011_ADeployIsTakenAtTheArchivesOwnPathOnly(t *testing.T) {
	ctx := context.Background()
	f := New()
	h := formattest.NewHost(f, hostOptions())
	core := pubtest.Spec{Name: "acme_core", Version: "1.0.0"}
	calendar := pubtest.Spec{Name: "acme_core", Version: "2026.01.05"}
	data := pubtest.Archive(core)
	deployOf := func(data []byte, p string, folder bool) (formats.Deployed, error) {
		rq, err := h.NewRequest(ctx, http.MethodGet, p, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		rq.Path.Folder = folder
		return f.RawDeploy(ctx, rq, formats.Digests{})
	}
	deploy := func(p string, folder bool) (formats.Deployed, error) { return deployOf(data, p, folder) }
	for _, c := range []struct {
		name    string
		created bool
	}{{"a deploy", true}, {"the same bytes again", false}} {
		d, err := deploy(pubtest.Path(core), false)
		if err != nil || d.Path != pubtest.Path(core) || d.Created != c.created {
			t.Errorf("%s: %+v %v, want created %t", c.name, d, err, c.created)
		}
	}
	if code, body := readListing(t, h, "acme_core"); code != http.StatusOK || !bytes.Contains([]byte(body), []byte(`"version":"1.0.0"`)) {
		t.Errorf("the listing after a deploy: %d %s", code, body)
	}
	for _, c := range []struct {
		name   string
		path   string
		folder bool
	}{
		{"the path of another version", "packages/acme_core/versions/2.0.0.tar.gz", false},
		{"the path of another package", "packages/acme_other/versions/1.0.0.tar.gz", false},
		{"a folder", "packages/acme_core/versions/1.0.0.tar.gz", true},
	} {
		_, err := deploy(c.path, c.folder)
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.Unprocessable || e.Code != errs.CodeContentRefused || e.Extensions["canonicalPath"] != pubtest.Path(core) {
			t.Errorf("%s: %v, want 422 content_refused naming %s", c.name, err, pubtest.Path(core))
		}
	}
	const canonical = "packages/acme_core/versions/2026.1.5.tar.gz"
	inspect := func(p string) (*formats.Inspection, error) {
		return f.Inspect(ctx, formats.InspectInput{
			Path: formats.Path{Path: p}, Body: formattest.Spool(pubtest.Archive(calendar)), Limits: untrusted.DefaultLimits(),
		})
	}
	_, err := deployOf(pubtest.Archive(calendar), pubtest.Path(calendar), false)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeContentRefused || e.Extensions["canonicalPath"] != canonical {
		t.Errorf("the path of the written spelling: %v, want 422 content_refused naming %s", err, canonical)
	}
	_, err = inspect(pubtest.Path(calendar))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeContentRefused {
		t.Errorf("Inspect at the path of the written spelling: %v, want 422 content_refused", err)
	}
	if d, err := deployOf(pubtest.Archive(calendar), canonical, false); err != nil || d.Path != canonical || !d.Created {
		t.Errorf("the canonical path: %+v %v", d, err)
	}
	if ins, err := inspect(canonical); err != nil || ins.Version != "2026.1.5" || ins.Properties["pub.version"] != "2026.1.5" {
		t.Errorf("Inspect at the canonical path: %+v %v", ins, err)
	}
	if f.Descriptor().NoCopy != "" {
		t.Error("the format declares NoCopy beside its copier")
	}
	if pkg, symbols := f.ScreenPublish(); pkg != "" || symbols != "" {
		t.Errorf("the screen's upload goes to %q %q, want the deploy by path", pkg, symbols)
	}
}
