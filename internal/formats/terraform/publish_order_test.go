package terraform

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// deploys are the paths a request was allowed to deploy to, in the order they were decided.
func deploys(h *formattest.Host) []string {
	var out []string
	for _, d := range h.Decisions() {
		if d.Via == "Authorize" && d.Allowed {
			out = append(out, d.Path)
		}
	}
	return out
}

// allowOnly allows the paths and refuses every other target.
func allowOnly(paths ...string) func(formats.Target) error {
	return func(t formats.Target) error {
		if slices.Contains(paths, t.Path) {
			return nil
		}
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The caller may not deploy here.")
	}
}

// TestR_TF_004_APublishIsDecidedBeforeItsBodyIsKept: the first bytes name the archive's stored path, so a caller without deploy on it is
// refused before a byte is spooled, a body of neither type too, and a permitted publish is decided once, on that path. Milliseconds,
// archives of a few hundred bytes.
func TestR_TF_004_APublishIsDecidedBeforeItsBodyIsKept(t *testing.T) {
	path := ArchivePath("acme/network/aws", "1.0.0", ArchiveTarGz)
	for _, c := range []struct {
		name    string
		allow   func(formats.Target) error
		body    []byte
		code    int
		spooled bool
		deploys []string
	}{
		{"no deploy on the module", allowOnly(), fixture("module.tar.gz"), http.StatusForbidden, false, nil},
		{"deploy on the other type's path", allowOnly(path), fixture("module.zip"), http.StatusForbidden, false, nil},
		{"neither type", nil, []byte("text"), http.StatusUnprocessableEntity, false, nil},
		{"shorter than a type", nil, []byte("P"), http.StatusUnprocessableEntity, false, nil},
		{"deploy on the archive's path", allowOnly(path), fixture("module.tar.gz"), http.StatusCreated, true, []string{path}},
	} {
		o := hostOptions()
		o.Allow = c.allow
		h := formattest.NewHost(Format{}, o)
		r, err := put(h, "upload/modules/acme/network/aws/1.0.0", c.body)
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != c.code || h.SpooledBytes() > 0 != c.spooled || !slices.Equal(deploys(h), c.deploys) {
			t.Errorf("%s: %d %s, %d bytes spooled, decided %q", c.name, r.Code, r.Body.String(), h.SpooledBytes(), deploys(h))
		}
	}
}

// TestR_TF_006_AProviderPublishIsDecidedBeforeItsFilesAreKept: a caller without deploy on the version is refused before a part is read,
// one without deploy on a platform's file or on the documentation before that part is spooled, and a permitted publish decides each stored
// path once. Milliseconds, the module's own fixtures of a few hundred bytes a part.
func TestR_TF_006_AProviderPublishIsDecidedBeforeItsFilesAreKept(t *testing.T) {
	up := providerUpload{ver: "0.3.0", publisher: true, docs: docsArchive(nil)}
	rel := providerRelease{Type: "inventory", Version: "0.3.0"}
	file := func(name string) string { return ProviderFilePath("acme/inventory", "0.3.0", name) }
	sums := []string{file(rel.SumsName()), file(rel.SumsSigName())}
	zips := []string{file(rel.ZipName("darwin", "arm64")), file(rel.ZipName("linux", "amd64"))}
	publisher := []string{
		file(dirPublisher + "/" + rel.DocsName()), file(dirPublisher + "/" + rel.ManifestName()), file(dirPublisher + "/" + rel.SumsName()),
		file(dirPublisher + "/" + rel.SumsSigName()),
	}
	send := func(allow func(formats.Target) error) (*formattest.Host, int) {
		t.Helper()
		o := hostOptions()
		o.Allow = allow
		h := formattest.NewHost(Format{}, o)
		r, err := up.send(h)
		if err != nil {
			t.Fatal(err)
		}
		return h, r.Code
	}
	for name, allow := range map[string]func(formats.Target) error{"nothing": allowOnly(), "Quader's own files alone": allowOnly(sums...)} {
		if h, code := send(allow); code != http.StatusForbidden || h.SpooledBytes() != 0 {
			t.Errorf("deploy on %s: %d, %d bytes spooled", name, code, h.SpooledBytes())
		}
	}
	h, code := send(nil)
	want := slices.Concat(sums, zips, publisher)
	got := deploys(h)
	if slices.Sort(got); code != http.StatusCreated || !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Errorf("a permitted publish: %d, decided\n%s\nwant\n%s", code, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, p := range want {
		h, code := send(func(t formats.Target) error {
			if t.Path == p {
				return allowOnly()(t)
			}
			return nil
		})
		if live := h.LiveItems(""); code != http.StatusForbidden || len(live) != 0 {
			t.Errorf("without deploy on %s: %d, %d files stored", p, code, len(live))
		}
	}
}
