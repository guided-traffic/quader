package docserver

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/guided-traffic/quader/internal/manual"
)

// TestR_UI_276_TheDiagramsCarryTheResponsesNonce: every diagram's style element carries the nonce of the response's CSP, a fresh one
// per response, and a screenshot's picture is served under its hashed name as immutable from the site's assets, which the shared
// asset store publishes (R-HA-020).
func TestR_UI_276_TheDiagramsCarryTheResponsesNonce(t *testing.T) {
	code := "flowchart LR\n  accTitle: A\n  accDescr: B\n  A --> B\n"
	hash := manual.DiagramHash([]byte(code))
	svg := `<svg id="d-` + hash + `" role="img"><title id="d-` + hash + `-title">A</title><style>#d-` + hash + `{}</style></svg>`
	picture := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8L\x00\x00\x00\x00\x2f\x01\x40\x00\x00"), make([]byte, 40)...)
	sources := fstest.MapFS{
		"nav.yaml": {Data: []byte(nav)},
		"use/start.md": {Data: []byte("# Start\n\nWhat the page is for.\n\n## Install\n\n```mermaid\n" + code + "```\n\n" +
			"![The tab](../shots/tab.light.webp)\n")},
		manual.DiagramDir + "/" + hash + ".svg": {Data: []byte(svg)},
		manual.ManifestFile:                     {Data: []byte(`{"mermaid":"12.3.0","diagrams":{"` + hash + `":"use/start.md"}}`)},
		"shots/tab.light.webp":                  {Data: picture},
		"shots/tab.dark.webp":                   {Data: picture},
		"shots/tab.aria":                        {Data: []byte("- x\n")},
	}
	m, err := manual.Load(sources, MountPath)
	if err != nil {
		t.Fatal(err)
	}
	s, err := manual.NewSite(m, manual.Assets{})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := manual.SiteAssets(assets, sources)
	if err != nil {
		t.Fatal(err)
	}
	h := serve(t, Options{Load: func() (*manual.Site, error) { return s, nil }, Assets: tree}, signedIn)
	seen := map[string]bool{}
	for range 2 {
		w := get(h, "/docs/use/start")
		csp := w.Header().Get("Content-Security-Policy")
		nonce := csp[strings.Index(csp, "'nonce-")+7:]
		nonce = nonce[:strings.Index(nonce, "'")]
		seen[nonce] = true
		if !strings.Contains(w.Body.String(), `<style nonce="`+nonce+`">#d-`+hash) || strings.Contains(w.Body.String(), manual.NonceSlot) {
			t.Fatalf("the diagram does not carry the nonce %s", nonce)
		}
	}
	if len(seen) != 2 {
		t.Error("two responses share a nonce")
	}
	name := manual.ShotName("tab", manual.SchemeLight, picture)
	if w := get(h, "/docs/_/"+name); w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" ||
		w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Errorf("%s: %d %q %q", name, w.Code, w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"))
	}
	files, err := HashedFiles(tree)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range files {
		found = found || (f.Path == name && f.Locale == StoreDir && f.Size == int64(len(picture)))
	}
	if !found {
		t.Errorf("the shared store does not publish %s: %+v", name, files)
	}
}
