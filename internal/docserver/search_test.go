package docserver

import (
	"bytes"
	"compress/gzip"
	"io"
	"testing"
)

// TestR_UI_050_TheSearchIndexIsServedBehindThePagesGate: the site's search index (Q-UI-1675) is served at its hashed name to a
// caller who may read the pages, compressed for a browser that takes gzip, as JSON the browser keeps for itself; a caller the pages
// refuse gets 401; the index of the other release comes from the shared store under the same rules, and a name no release has is 404.
func TestR_UI_050_TheSearchIndexIsServedBehindThePagesGate(t *testing.T) {
	load := site(t)
	s, _ := load()
	name, data, _ := s.SearchIndex()
	path := MountPath + "_/" + name
	h := serve(t, Options{Load: load, Shared: store{"docs/search-ZYXWVUTS.json": []byte(`{"other":1}`)}, PublicContent: public(false)}, signedIn)

	w := get(h, path)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Content-Type") != "application/json" ||
		w.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" || w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("plain: %d %v", w.Code, w.Header())
	}
	w = get(h, path, "Accept-Encoding", "br, gzip;q=0.8")
	if w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("gzip: %d %v", w.Code, w.Header())
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(zr); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("the compressed index does not hold the index: %v", err)
	}
	if w := get(h, path, "Accept-Encoding", "gzip;q=0"); w.Header().Get("Content-Encoding") != "" {
		t.Errorf("gzip;q=0 got %q", w.Header().Get("Content-Encoding"))
	}

	if w := get(h, MountPath+"_/search-ZYXWVUTS.json"); w.Code != 200 || w.Body.String() != `{"other":1}` ||
		w.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Errorf("the other release's index: %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	if w := get(h, MountPath+"_/search-QQQQQQQQ.json"); w.Code != 404 {
		t.Errorf("an index no release published: %d", w.Code)
	}

	for _, p := range []string{path, MountPath + "_/search-ZYXWVUTS.json"} {
		w := get(serve(t, Options{Load: load, Shared: store{"docs/search-ZYXWVUTS.json": []byte("{}")}, PublicContent: public(false)}, nil), p)
		if w.Code != 401 || bytes.Contains(w.Body.Bytes(), []byte("Install")) {
			t.Errorf("anonymous without public content, %s: %d %s", p, w.Code, w.Body.String())
		}
	}
	if w := get(serve(t, Options{Load: load, PublicContent: public(true)}, nil), path); w.Code != 200 {
		t.Errorf("anonymous with public content: %d", w.Code)
	}
}
