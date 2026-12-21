package manual

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	docs "github.com/guided-traffic/quader/docs/manual"
)

const flow = "flowchart LR\n  accTitle: Which rule decides\n  accDescr: The version's rule first.\n  A --> B\n"

// drawing is the SVG the script would write for a block.
func drawing(code string) []byte {
	h := DiagramHash([]byte(code))
	return []byte(`<svg id="d-` + h + `" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" width="10" height="10" role="img" aria-labelledby="d-` + h +
		`-title"><title id="d-` + h + `-title">Which rule &amp; why</title><style>#d-` + h + `{fill:var(--docs-diagram-text, #3a383f)}</style><g/></svg>` + "\n")
}

// webp is a lossless picture of w×h pixels whose file has size bytes: the header the site reads, then padding.
func webp(w, h, size int) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WEBPVP8L\x00\x00\x00\x00\x2f")
	b = binary.LittleEndian.AppendUint32(b, uint32(w-1)|uint32(h-1)<<14)
	return append(b, bytes.Repeat([]byte{0}, max(0, size-len(b)))...)
}

// illustrated is the small manual with a page that shows a diagram and a screenshot.
func illustrated() fstest.MapFS {
	f := small()
	h := DiagramHash([]byte(flow))
	f["use/start.md"] = page("Start", "## Decide\n\n```mermaid\n"+flow+"```\n\n![The tab with a package opened](../shots/tab-package.light.webp)\n\nText.\n")
	f[DiagramDir+"/"+h+".svg"] = &fstest.MapFile{Data: drawing(flow)}
	f[ManifestFile] = &fstest.MapFile{Data: []byte(`{"mermaid":"12.3.0","diagrams":{"` + h + `":"use/start.md"}}`)}
	f["shots/tab-package.light.webp"] = &fstest.MapFile{Data: webp(760, 500, 2000)}
	f["shots/tab-package.dark.webp"] = &fstest.MapFile{Data: webp(760, 500, 2100)}
	f["shots/tab-package.aria"] = &fstest.MapFile{Data: []byte("- tabpanel\n")}
	return f
}

// TestR_UI_276_IllustrationsAreShown: a Mermaid block is its drawing, inlined with the nonce slot on its style element and a zoom
// button named after its title; a screenshot is both pictures under their hashed names with their size, in a button that
// enlarges it; the site serves the pictures under those names, and the shared asset store publishes them (R-HA-020).
func TestR_UI_276_IllustrationsAreShown(t *testing.T) {
	f := illustrated()
	m, err := Load(f, "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := m.Page("use/start")
	h := DiagramHash([]byte(flow))
	light := ShotName("tab-package", SchemeLight, f["shots/tab-package.light.webp"].Data)
	dark := ShotName("tab-package", SchemeDark, f["shots/tab-package.dark.webp"].Data)
	for _, want := range []string{
		`<figure class="diagram">` + "\n" + `<div class="diagram-frame"><svg id="d-` + h + `"`,
		`<style nonce="` + NonceSlot + `">#d-` + h,
		`<button class="zoom" type="button" aria-label="Enlarge: Which rule &amp; why">`,
		`<button class="zoom shot-open" type="button" aria-label="Enlarge: The tab with a package opened">`,
		`<img class="shot-light" src="/docs/_/` + light + `" alt="The tab with a package opened" width="760" height="500" loading="lazy" decoding="async">`,
		`<img class="shot-dark" src="/docs/_/` + dark + `"`,
	} {
		if !strings.Contains(p.HTML, want) {
			t.Errorf("missing %s in\n%s", want, p.HTML)
		}
	}
	if strings.Contains(p.HTML, "<pre>") || strings.Contains(p.HTML, "accTitle") {
		t.Error("the Mermaid block's source is shown")
	}
	s, err := NewSite(m, Assets{})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Document("use/start")
	if n := bytes.Count(d.Body, []byte(NonceSlot)); n != 2 {
		t.Errorf("%d nonce slots, want the meta element's and the diagram's", n)
	}
	tree, err := SiteAssets(fstest.MapFS{"docs-ABCDEFGH.css": {Data: []byte("x")}}, f)
	if err != nil {
		t.Fatal(err)
	}
	got, err := fs.ReadFile(tree, light)
	if err != nil || !bytes.Equal(got, f["shots/tab-package.light.webp"].Data) {
		t.Fatalf("the light picture under %s: %v", light, err)
	}
	// The tree walks as the shared asset store's publish walks it (docserver.HashedFiles): the build's files and the pictures.
	var names []string
	err = fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			info, ierr := d.Info()
			if ierr != nil || info.Size() == 0 {
				t.Errorf("%s: %v, %v", p, info, ierr)
			}
			names = append(names, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"docs-ABCDEFGH.css", dark, light}; strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("the tree holds %v, want %v", names, want)
	}
}

// TestR_UI_276_IllustrationDefectsAreRefused: a drawing that is missing, foreign, without a title or of a nested block, a drawing
// or a screenshot no page shows, an image that is no screenshot, a screenshot without its dark picture, its fingerprint or its
// alternative text, one that shares its paragraph, exceeds its bound or is no lossless WebP, a PNG in the folder or on a page, and a page that writes a slot of the server's each stop Load.
func TestR_UI_276_IllustrationDefectsAreRefused(t *testing.T) {
	h := DiagramHash([]byte(flow))
	cases := map[string]struct {
		change func(fstest.MapFS)
		want   string
	}{
		"a block without its drawing": {func(f fstest.MapFS) { delete(f, DiagramDir+"/"+h+".svg") }, "has no drawing"},
		"a drawing of another block": {func(f fstest.MapFS) {
			f[DiagramDir+"/"+h+".svg"] = &fstest.MapFile{Data: drawing("flowchart TD\n  A --> B\n")}
		}, "is not the drawing of its block"},
		"a drawing without a title": {func(f fstest.MapFS) {
			f[DiagramDir+"/"+h+".svg"] = &fstest.MapFile{Data: bytes.Replace(drawing(flow), []byte("<title"), []byte("<desc"), 1)}
		}, "has no title"},
		"a drawing with a style attribute": {func(f fstest.MapFS) {
			f[DiagramDir+"/"+h+".svg"] = &fstest.MapFile{Data: bytes.Replace(drawing(flow), []byte("<g/>"), []byte(`<g style="fill:red"/>`), 1)}
		}, "a style attribute"},
		"a drawing no page shows": {func(f fstest.MapFS) { f[DiagramDir+"/0123456789ab.svg"] = &fstest.MapFile{Data: drawing("x")} }, "no page has its block"},
		"a manifest behind the pages": {func(f fstest.MapFS) {
			f[ManifestFile] = &fstest.MapFile{Data: []byte(`{"mermaid":"12.3.0","diagrams":{}}`)}
		}, "names 0 diagrams"},
		"a nested block": {func(f fstest.MapFS) {
			f["use/tokens.md"] = page("Tokens", "## Create a token\n\n- A list\n\n  ```mermaid\n  flowchart LR\n  ```\n")
		}, "inside a list"},
		"an image that is no screenshot": {func(f fstest.MapFS) {
			f["use/tokens.md"] = page("Tokens", "## Create a token\n\n![logo](logo.png)\n")
		}, "a page shows screenshots only"},
		"a screenshot inside a sentence": {func(f fstest.MapFS) {
			f["use/start.md"] = page("Start", "## Decide\n\n```mermaid\n"+flow+"```\n\nSee ![the tab](../shots/tab-package.light.webp) here.\n")
		}, "not a paragraph of its own"},
		"a screenshot without text": {func(f fstest.MapFS) {
			f["use/start.md"] = page("Start", "## Decide\n\n```mermaid\n"+flow+"```\n\n![](../shots/tab-package.light.webp)\n")
		}, "no alternative text"},
		"a screenshot without its dark picture": {func(f fstest.MapFS) { delete(f, "shots/tab-package.dark.webp") }, "no dark picture"},
		"a screenshot without its fingerprint":  {func(f fstest.MapFS) { delete(f, "shots/tab-package.aria") }, "no fingerprint"},
		"pictures of two sizes": {func(f fstest.MapFS) {
			f["shots/tab-package.dark.webp"] = &fstest.MapFile{Data: webp(760, 501, 2000)}
		}, "differ in size"},
		"a picture over its bound": {func(f fstest.MapFS) {
			f["shots/tab-package.dark.webp"] = &fstest.MapFile{Data: webp(760, 500, maxShotBytes+1)}
		}, "exceeds 64 KiB"},
		"a lossy picture": {func(f fstest.MapFS) {
			f["shots/tab-package.dark.webp"] = &fstest.MapFile{Data: bytes.Replace(webp(760, 500, 2000), []byte("VP8L"), []byte("VP8 "), 1)}
		}, "is no lossless WebP"},
		"a PNG in the folder": {func(f fstest.MapFS) {
			f["shots/tab-package.light.png"] = &fstest.MapFile{Data: []byte("\x89PNG\r\n\x1a\n")}
		}, "tab-package.light.png: not a screenshot's picture"},
		"a page that shows a PNG": {func(f fstest.MapFS) {
			f["use/tokens.md"] = page("Tokens", "## Create a token\n\n![The tab](../shots/tab-package.light.png)\n")
		}, "a page shows screenshots only, as ../shots/<id>.light.webp"},
		"a screenshot no page shows": {func(f fstest.MapFS) {
			f["shots/other.light.webp"] = &fstest.MapFile{Data: webp(1, 1, 100)}
		}, "no page shows the screenshot other"},
		"a stray file": {func(f fstest.MapFS) { f["shots/notes.txt"] = &fstest.MapFile{Data: []byte("x")} }, "not a screenshot's picture"},
		"a slot of the server's": {func(f fstest.MapFS) {
			f["use/tokens.md"] = page("Tokens", "## Create a token\n\nThe nonce QUADER_CSP_NONCE.\n")
		}, "a slot of the server's"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := illustrated()
			c.change(f)
			_, err := Load(f, "/docs/")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// TestR_UI_276_TheShotsTogetherStayWithinTheirBound: all screenshots together are at most 6 MiB.
func TestR_UI_276_TheShotsTogetherStayWithinTheirBound(t *testing.T) {
	f := illustrated()
	body := "## Decide\n\n```mermaid\n" + flow + "```\n\n"
	for i := range 60 {
		id := "s" + string(rune('a'+i/26)) + string(rune('a'+i%26))
		body += "![Shot](../shots/" + id + ".light.webp)\n\n"
		for _, s := range []string{".light.webp", ".dark.webp"} {
			f["shots/"+id+s] = &fstest.MapFile{Data: webp(10, 10, 60<<10)}
		}
		f["shots/"+id+".aria"] = &fstest.MapFile{Data: []byte("x")}
	}
	f["use/tokens.md"] = page("Tokens", "## Create a token\n\n"+body[len("## Decide\n\n```mermaid\n"+flow+"```\n\n"):])
	if _, err := Load(f, "/docs/"); err == nil || !strings.Contains(err.Error(), "more than 6 MiB") {
		t.Fatalf("got %v", err)
	}
}

// TestR_UI_276_AFormatsSetupShotIsOutsideTheBound: the setup shot of a format's page is not counted in the 6 MiB of all, so that
// every format has room for one; a format's page shows one.
func TestR_UI_276_AFormatsSetupShotIsOutsideTheBound(t *testing.T) {
	shots := func(f fstest.MapFS, ids ...string) string {
		body := ""
		for _, id := range ids {
			body += "![Shot](../shots/" + id + ".light.webp)\n\n"
			for _, s := range []string{".light.webp", ".dark.webp"} {
				f["shots/"+id+s] = &fstest.MapFile{Data: webp(10, 10, 60<<10)}
			}
			f["shots/"+id+".aria"] = &fstest.MapFile{Data: []byte("x")}
		}
		return body
	}
	build := func(setups ...string) fstest.MapFS {
		f := illustrated()
		f["nav.yaml"] = &fstest.MapFile{Data: []byte(smallNav + "  - id: formats\n    title: Formats\n    icon: inventory_2\n    summary: The formats.\n    pages:\n      - { id: npm, kind: task }\n")}
		var ids []string
		for i := range 51 {
			ids = append(ids, "s"+string(rune('a'+i/26))+string(rune('a'+i%26)))
		}
		f["use/tokens.md"] = page("Tokens", "## Create a token\n\n"+shots(f, ids...))
		f["formats/npm.md"] = page("npm", "## Set up\n\n"+shots(f, setups...))
		return f
	}
	// The 51 shared shots take 6,124 KiB with the tab's, the setup shot 120 KiB more: over 6 MiB if it counted.
	if _, err := Load(build("setup-npm"), "/docs/"); err != nil {
		t.Fatalf("a format's setup shot counted: %v", err)
	}
	if _, err := Load(build("setup-npm", "setup-other"), "/docs/"); err == nil || !strings.Contains(err.Error(), "shows one setup shot") {
		t.Fatalf("got %v, want a format's page with two setup shots refused", err)
	}
}

// TestR_UI_276_TheManualsDrawingsAreCurrent: the drawings of the embedded documentation were made with the mermaid that
// web/package.json pins, and name exactly the blocks of the pages (Load holds the blocks to their drawings).
func TestR_UI_276_TheManualsDrawingsAreCurrent(t *testing.T) {
	mf, err := ReadManifest(docs.Files)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "web", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		t.Fatal(err)
	}
	if pin := pkg.DevDependencies["mermaid"]; pin != mf.Mermaid {
		t.Errorf("the drawings were made with mermaid %s, web/package.json pins %q: run make docs-diagrams", mf.Mermaid, pin)
	}
	for hash, page := range mf.Diagrams {
		if _, err := fs.Stat(docs.Files, DiagramDir+"/"+hash+".svg"); err != nil {
			t.Errorf("%s: the manifest names %s.svg, which is missing", page, hash)
		}
	}
}
