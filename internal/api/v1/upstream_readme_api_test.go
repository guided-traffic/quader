package v1

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_028_TheFactsOfAnUpstreamPackageAreTheSchemas: the API's enum of a link's kind lists the catalogue's kinds, and the about of
// a package answer is null where the answers told nothing and otherwise holds the members the schema requires, null where empty.
// Microseconds on the shared parse.
func TestR_CUR_028_TheFactsOfAnUpstreamPackageAreTheSchemas(t *testing.T) {
	links := specDocument(t).Components.Schemas["UpstreamAbout"].Value.Properties["links"].Value.Items.Value.Properties["kind"]
	var got []string
	for _, v := range links.Value.Enum {
		got = append(got, v.(string))
	}
	var want []string
	for _, k := range discover.LinkKinds() {
		want = append(want, string(k))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("R-CUR-028 the API's link kinds are %v, the catalogue's %v", got, want)
	}
	if aboutRow(discover.About{}) != nil {
		t.Fatal("R-CUR-028 facts that tell nothing are not null")
	}
	b, err := json.Marshal(aboutRow(discover.About{
		Version: "1.0.0", Dependencies: []discover.Dependency{{Name: "x"}},
		Deprecation: &discover.Deprecation{Reasons: []string{"Legacy"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	const wantJSON = `{"dependencies":[{"group":null,"name":"x","range":null}],"deprecation":{"alternate":null,"alternateRange":null,` +
		`"message":null,"reasons":["Legacy"]},"license":null,"links":[],"version":"1.0.0"}`
	if string(b) != wantJSON {
		t.Fatalf("R-CUR-028 about = %s\nwant %s", b, wantJSON)
	}
}

// TestR_CUR_028_AnUpstreamsReadmeIsSanitizedAsTheMarkupItIs: the HTML an upstream rendered (a Galaxy collection's docs-blob) is
// sanitized as HTML and answered as text/html, so its script, handler and javascript link are gone and its heading stays; Markdown is
// rendered, and Markdown that holds the same HTML is sanitized too; a README the upstream cut stays marked truncated. The sanitizer's
// own rules are internal/packages/readme's. Microseconds, a README of a few hundred bytes.
func TestR_CUR_028_AnUpstreamsReadmeIsSanitizedAsTheMarkupItIs(t *testing.T) {
	const hostile = `<h1>acme.tools</h1><script>alert(1)</script><img src="x" onerror="alert(1)"><a href="javascript:alert(1)">x</a>`
	clean := func(t *testing.T, html string) {
		t.Helper()
		for _, bad := range []string{"<script", "onerror", "javascript:"} {
			if strings.Contains(html, bad) {
				t.Errorf("the README holds %q: %s", bad, html)
			}
		}
	}
	rr := testReadme(t)

	t.Run("the HTML of a Galaxy collection is sanitized as HTML", func(t *testing.T) {
		got := upstreamReadmeBody(rr, discover.Readme{Found: true, HTML: true, Text: hostile})
		if got.ContentType != gen.PackageReadmeContentTypeTexthtml || !strings.Contains(got.Html, ">acme.tools</h1>") || got.Truncated {
			t.Fatalf("%+v", got)
		}
		clean(t, got.Html)
	})
	t.Run("Markdown is rendered and sanitized", func(t *testing.T) {
		got := upstreamReadmeBody(rr, discover.Readme{Found: true, Text: "# acme.tools\n\n" + hostile})
		if got.ContentType != gen.PackageReadmeContentTypeTextmarkdown || !strings.Contains(got.Html, ">acme.tools</h1>") {
			t.Fatalf("%+v", got)
		}
		clean(t, got.Html)
	})
	// A model card the remote does not hold keeps an image's alternative text where a README's relative image is dropped (R-HF-018).
	t.Run("R-HF-018 a model card's relative image is its alternative text", func(t *testing.T) {
		const card = "![Accuracy chart](assets/chart.png) ![](assets/blank.png)"
		got := upstreamReadmeBody(rr, discover.Readme{Found: true, Text: card, RelativeImages: true})
		if !strings.Contains(got.Html, "Accuracy chart") || strings.Contains(got.Html, "<img") || strings.Contains(got.Html, "assets/") {
			t.Fatalf("the card: %s", got.Html)
		}
		if plain := upstreamReadmeBody(rr, discover.Readme{Found: true, Text: card}); strings.Contains(plain.Html, "Accuracy chart") {
			t.Fatalf("a README's relative image: %s", plain.Html)
		}
	})
	t.Run("a README the upstream cut is truncated", func(t *testing.T) {
		if got := upstreamReadmeBody(rr, discover.Readme{Found: true, HTML: true, Text: "<p>a</p>", Truncated: true}); !got.Truncated {
			t.Fatalf("%+v", got)
		}
	})
}
