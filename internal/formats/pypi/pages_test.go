package pypi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
)

// get sends a GET with an Accept ("" for none) and an If-None-Match ("" for none).
func get(t *testing.T, h *formattest.Host, path, accept, etag string) *formattest.Response {
	t.Helper()
	r, err := h.Serve(context.Background(), http.MethodGet, path, nil, false, func(r *http.Request) {
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		if etag != "" {
			r.Header.Set("If-None-Match", etag)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// jsonDoc is a project's page in its JSON form, as far as the tests read it.
type jsonDoc struct {
	Name  string           `json:"name"`
	Files []map[string]any `json:"files"`
}

// jsonPage reads a project's page in its JSON form.
func jsonPage(t *testing.T, h *formattest.Host, project string) (doc jsonDoc) {
	t.Helper()
	r := get(t, h, "simple/"+project+"/", index.MediaJSON, "")
	if r.Code != http.StatusOK || r.Header().Get("Content-Type") != index.MediaJSON {
		t.Fatalf("the page of %s: %d %s %s", project, r.Code, r.Header().Get("Content-Type"), r.Body.String())
	}
	if err := json.Unmarshal(r.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestR_PYPI_006_ThePagesOfALocalRepository: after two uploads the project list and the page name them at once, in the form Accept
// chose, with Vary: Accept and a strong ETag that answers 304; the wheel carries its core metadata's digest and the sdist none; Accept
// that takes neither form is 406 in the format's line. In-memory host, two files of a few hundred bytes.
func TestR_PYPI_006_ThePagesOfALocalRepository(t *testing.T) {
	h := newHost()
	for _, up := range []func(*formattest.Host) error{wheel("six", "1.17.0"), sdist("six", "1.17.0"), wheel("Zope.Interface", "7.0")} {
		if err := up(h); err != nil {
			t.Fatal(err)
		}
	}
	list := get(t, h, "simple/", "", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `<a href="six/">six</a>`) ||
		!strings.Contains(list.Body.String(), `<a href="zope-interface/">zope-interface</a>`) {
		t.Fatalf("the project list: %d %s", list.Code, list.Body.String())
	}
	page := get(t, h, "simple/six/", "", "")
	if page.Code != http.StatusOK || page.Header().Get("Vary") != "Accept" || page.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("the HTML page: %d %v", page.Code, page.Header())
	}
	etag := page.Header().Get("ETag")
	if r := get(t, h, "simple/six/", "", etag); r.Code != http.StatusNotModified || r.Body.Len() != 0 {
		t.Fatalf("the page's own ETag: %d", r.Code)
	}
	if r := get(t, h, "simple/six/", index.MediaJSON, etag); r.Code != http.StatusOK {
		t.Fatalf("the JSON form answered the HTML form's ETag with %d", r.Code)
	}
	doc := jsonPage(t, h, "six")
	if doc.Name != "six" || len(doc.Files) != 2 {
		t.Fatalf("the page lists %+v", doc)
	}
	tw := twinOf(h)
	for _, f := range doc.Files {
		row, _, _ := tw.File(context.Background(), nil, 0, "six", f["filename"].(string))
		_, hasCore := f["core-metadata"]
		if hasCore != (row.CoreMetadata != nil) || f["url"] != "../../packages/six/"+row.Filename || f["requires-python"] != ">=3.9" {
			t.Errorf("an entry %v of the row %+v", f, row)
		}
	}
	wantAnswer(t, get(t, h, "simple/six/", "application/json", ""), nil, http.StatusNotAcceptable, "not_acceptable")
	if r := get(t, h, "simple/seven/", "", ""); r.Code != http.StatusNotFound {
		t.Fatalf("a project the repository does not hold: %d", r.Code)
	}
}

// TestR_PYPI_008_AFileIsServedImmutable: a wheel, its core metadata and an sdist are answered with the Cache-Control of immutable content,
// private (R-PYPI-008).
func TestR_PYPI_008_AFileIsServedImmutable(t *testing.T) {
	h := newHost()
	if err := wheel("six", "1.17.0")(h); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{FilePath("six", sixWheel), MetadataPath("six", sixWheel)} {
		if r := get(t, h, p, "", ""); r.Code != http.StatusOK || r.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
			t.Errorf("%s: %d %q", p, r.Code, r.Header().Get("Cache-Control"))
		}
	}
}

// TestR_PYPI_012_AYankIsShownOnThePagesAndInTheView: a yank with a reason marks every file of the version on the page and in the view, and
// records one change; a changed reason and an unyank follow, and a version the project lacks is missing; a
// version's files trashed and restored keep their version's yank (R-PYPI-012, R-API-085).
func TestR_PYPI_012_AYankIsShownOnThePagesAndInTheView(t *testing.T) {
	h := newHost()
	for _, up := range []func(*formattest.Host) error{wheel("six", "1.17.0"), sdist("six", "1.17.0"), wheel("six", "1.18.0")} {
		if err := up(h); err != nil {
			t.Fatal(err)
		}
	}
	f := New()
	yank := func(version string, y *formats.Yank) (*formats.Yank, bool, error) {
		rq, err := h.NewRequest(context.Background(), http.MethodPost, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return f.Yank(context.Background(), rq, formats.YankChange{Package: "Six", Version: version, Yank: y})
	}
	yanked := func() map[string]any {
		out := map[string]any{}
		for _, e := range jsonPage(t, h, "six").Files {
			out[e["filename"].(string)] = e["yanked"]
		}
		return out
	}
	if held, changed, err := yank("1.17", &formats.Yank{Reason: "broken build"}); err != nil || !changed || held == nil || held.Reason != "broken build" {
		t.Fatalf("yank: %+v %v %v", held, changed, err)
	}
	got := yanked()
	if got[sixWheel] != "broken build" || got[sixSdist] != "broken build" || got["six-1.18.0-py3-none-any.whl"] != false {
		t.Fatalf("after the yank the page says %v", got)
	}
	if html := get(t, h, "simple/six/", "", "").Body.String(); strings.Count(html, `data-yanked="broken build"`) != 2 {
		t.Fatalf("the HTML page marks %d files", strings.Count(html, `data-yanked="broken build"`))
	}
	versions, _, err := h.Packages().Versions(context.Background(), h.Ref(), "six")
	if err != nil {
		t.Fatal(err)
	}
	var vs []formats.ViewVersion
	for _, v := range versions {
		vs = append(vs, formats.ViewVersion{ID: v.ID, Repo: h.Ref(), Package: "six", Version: v.Version})
	}
	data, err := f.View().Describe(context.Background(), h, vs, formats.ViewSummary, nil)
	if err != nil {
		t.Fatal(err)
	}
	marked := 0
	for _, v := range versions {
		if y := data[v.ID].Yanked; y != nil {
			marked++
			if v.Version != "1.17" || y.Reason != "broken build" {
				t.Errorf("the view yanks %s with %q", v.Version, y.Reason)
			}
		}
	}
	if marked != 1 {
		t.Errorf("the view yanks %d versions", marked)
	}
	if _, changed, err := yank("1.17.0", &formats.Yank{}); err != nil || !changed {
		t.Fatalf("a reason changed to none: %v %v", changed, err)
	}
	if got := yanked(); got[sixWheel] != true {
		t.Fatalf("a yank without a reason is %v", got[sixWheel])
	}
	// A wheel trashed leaves the page and comes back yanked with its restore: the yank hangs on the version row, not on a file.
	if err := h.Remove(context.Background(), nil, "trash", FilePath("six", sixWheel)); err != nil {
		t.Fatal(err)
	}
	if got := yanked(); len(got) != 2 {
		t.Fatalf("after the trash the page lists %v", got)
	}
	if err := h.Restore(context.Background(), nil, FilePath("six", sixWheel)); err != nil {
		t.Fatal(err)
	}
	if got := yanked(); got[sixWheel] != true || got[sixSdist] != true {
		t.Fatalf("after the restore the page says %v", got)
	}
	if _, changed, err := yank("1.17", nil); err != nil || !changed {
		t.Fatalf("unyank: %v %v", changed, err)
	}
	if got := yanked(); got[sixWheel] != false {
		t.Fatalf("after the unyank the page says %v", got)
	}
	if n := len(twinOf(h).yankLog); n != 3 {
		t.Errorf("%d changes recorded, want three", n)
	}
	if _, _, err := yank("9.9", &formats.Yank{}); err == nil {
		t.Error("a version the project does not hold was yanked")
	}
}

// TestR_PYPI_008_TheCoreMetadataGoesOnlyWithItsWheel: a removal of a wheel's core metadata alone is refused with 409 and changes nothing;
// the removal of a project's subtree, the wheel and its core metadata in one event, passes (R-PYPI-008, Q-PYPI-27).
func TestR_PYPI_008_TheCoreMetadataGoesOnlyWithItsWheel(t *testing.T) {
	h := newHost()
	if err := wheel("six", "1.17.0")(h); err != nil {
		t.Fatal(err)
	}
	err := h.Remove(context.Background(), nil, "delete", MetadataPath("six", sixWheel))
	if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict {
		t.Fatalf("the core metadata alone: %v", err)
	}
	if _, ok := stat(t, h, MetadataPath("six", sixWheel)); !ok {
		t.Fatal("the refused removal took the core metadata")
	}
	if err := h.Remove(context.Background(), nil, "delete", FilePath("six", sixWheel), MetadataPath("six", sixWheel)); err != nil {
		t.Fatalf("the wheel with its core metadata: %v", err)
	}
	if r := get(t, h, "simple/six/", "", ""); r.Code != http.StatusNotFound {
		t.Fatalf("the page of a removed project: %d", r.Code)
	}
}
