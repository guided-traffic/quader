package providerdocs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// indexDoc is an index in the shape of api.opentofu.org's, a few hundred bytes.
const indexDoc = `{
  "id": "v3.2.4",
  "docs": {
    "index": {"name": "index", "title": "Provider: Null", "subcategory": "", "description": "No-op constructs.",
              "edit_link": "https://github.com/opentofu/terraform-provider-null/blob/v3.2.4/docs/index.md"},
    "resources": [{"name": "resource", "title": "null_resource Resource", "subcategory": "", "description": "A resource.", "edit_link": "x"}],
    "datasources": [{"name": "data_source", "title": "null_data_source", "subcategory": "Data", "description": "A data source.", "edit_link": "x"},
                    {"name": "../escape", "title": "no page name", "edit_link": "x"}],
    "functions": [{"name": "parse", "title": "parse Function", "edit_link": "x"}],
    "guides": [{"name": "upgrade", "title": "Upgrading", "subcategory": "Upgrades", "edit_link": "x"}]
  },
  "license": [{"spdx": "MPL-2.0", "confidence": 0.99, "is_compatible": true, "file": "LICENSE",
               "link": "https://github.com/opentofu/terraform-provider-null/blob/v3.2.4/LICENSE"}],
  "incompatible_license": false
}`

func TestR_TF_024_TheIndexListsThePagesInTheScreensOrder(t *testing.T) {
	l, err := ParseIndex([]byte(indexDoc))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range l.Entries {
		got = append(got, e.Key()+" "+e.Title+" "+e.Subcategory)
	}
	want := []string{
		"overview/index Provider: Null ", "guides/upgrade Upgrading Upgrades", "resources/resource null_resource Resource ",
		"data-sources/data_source null_data_source Data", "functions/parse parse Function ",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("entries:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if l.Listed != 5 || l.Ignored != 1 || l.Withheld != "" {
		t.Fatalf("listed %d, ignored %d, withheld %q; want 5, 1 and none", l.Listed, l.Ignored, l.Withheld)
	}
	if want := (rows.DocLicense{SPDX: "MPL-2.0", URL: "https://github.com/opentofu/terraform-provider-null/blob/v3.2.4/LICENSE"}); l.License != want {
		t.Fatalf("licence %+v, want %+v", l.License, want)
	}
	if _, err := ParseIndex([]byte(`<html>`)); !errors.Is(err, ErrRefused) {
		t.Fatalf("a document that is no index: %v, want ErrRefused", err)
	}
	// A NUL, which a text column does not hold, never reaches a row.
	nul, err := ParseIndex([]byte(`{"docs":{"index":{"name":"index","title":"a\u0000b","description":"\u0000"}},"license":[{"spdx":"MPL\u0000"}]}`))
	if err != nil || len(nul.Entries) != 1 || strings.ContainsRune(nul.Entries[0].Title+nul.Entries[0].Description+nul.License.SPDX, 0) {
		t.Fatalf("an index with NUL: %+v, %v", nul, err)
	}
}

// TestR_TF_024_AWithheldVersionListsNothing: a source without an OSI-approved licence and a blocked provider list no page (Q-TF-95).
func TestR_TF_024_AWithheldVersionListsNothing(t *testing.T) {
	for _, c := range []struct{ doc, want string }{
		{`{"docs":{"index":{"name":"index","title":"Provider"},"resources":[{"name":"r"}]},"license":[{"spdx":"BUSL-1.1"}],"incompatible_license":true}`, WithheldLicense},
		{`{"docs":{"index":{"name":"index","title":"","edit_link":""},"resources":[],"datasources":[],"functions":[],"guides":[]},"incompatible_license":false}`, WithheldBlocked},
	} {
		l, err := ParseIndex([]byte(c.doc))
		if err != nil {
			t.Fatal(err)
		}
		if l.Withheld != c.want || len(l.Entries) != 0 || l.Listed != 0 {
			t.Fatalf("%s: withheld %q with %d entries, want %q and none", c.doc, l.Withheld, len(l.Entries), c.want)
		}
	}
}

// TestR_TF_024_TheIndexIsBoundedAtMaxPages: a set holds MaxPages pages; the listing counts the rest, so the set says it is partial.
func TestR_TF_024_TheIndexIsBoundedAtMaxPages(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"docs":{"resources":[`)
	for i := range MaxPages + 1 {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"name":"r%d"}`, i)
	}
	b.WriteString(`]}}`)
	l, err := ParseIndex([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Entries) != MaxPages || l.Listed != MaxPages+1 {
		t.Fatalf("%d entries of %d listed, want %d of %d", len(l.Entries), l.Listed, MaxPages, MaxPages+1)
	}
}

// fakeGetter answers each address with a status and a body and records what was asked, with the bound.
type fakeGetter struct {
	answers map[string]discover.Response
	asked   []string
}

func (g *fakeGetter) Get(_ context.Context, u *url.URL, accept string, max int64) (*discover.Response, error) {
	g.asked = append(g.asked, fmt.Sprintf("%s %s %d", u.String(), accept, max))
	if r, ok := g.answers[u.String()]; ok {
		return &r, nil
	}
	return &discover.Response{Status: http.StatusNotFound}, nil
}

// TestR_TF_024_TheFetchAsksTheOpenTofuRegistrysDocumentation: only the OpenTofu Registry's documentation is fetched (Q-TF-94), from the
// addresses of api.opentofu.org, each bounded; a page takes the index's title where its front matter has none; absence, an error page,
// a server's failure and a refusal are told apart.
func TestR_TF_024_TheFetchAsksTheOpenTofuRegistrysDocumentation(t *testing.T) {
	if _, ok := SourceOf("registry.terraform.io"); ok {
		t.Fatal("registry.terraform.io's documentation is fetched; its terms forbid it")
	}
	src, ok := SourceOf("registry.opentofu.org")
	if !ok || src.Host() != "api.opentofu.org" {
		t.Fatalf("the OpenTofu Registry's documentation: %v %q", ok, src.Host())
	}
	base := "https://api.opentofu.org/registry/docs/providers/hashicorp/null/v3.2.4/"
	g := &fakeGetter{answers: map[string]discover.Response{
		base + "index.json":                 {Status: http.StatusOK, Body: []byte(indexDoc)},
		base + "index.md":                   {Status: http.StatusOK, Body: []byte("# Null Provider\n\nNo-op.\n")},
		base + "resources/resource.md":      {Status: http.StatusOK, Body: []byte("---\npage_title: \"null_resource\"\n---\n# null_resource\n")},
		base + "guides/upgrade.md":          {Status: http.StatusOK, Body: []byte("# 502 File too large\n\nWe are sorry.\n")},
		base + "functions/parse.md":         {Status: http.StatusBadGateway},
		base + "datasources/data_source.md": {Status: http.StatusForbidden},
	}}
	ctx := context.Background()
	l, found, err := src.Index(ctx, g, "HashiCorp", "Null", "3.2.4")
	if err != nil || !found || l.Listed != 5 {
		t.Fatalf("index: %v %v %d", err, found, l.Listed)
	}
	byKey := map[string]Listed{}
	for _, e := range l.Entries {
		byKey[e.Key()] = e
	}
	over, served, err := src.Page(ctx, g, "hashicorp", "null", "3.2.4", byKey["overview/index"])
	if err != nil || !served || over.Title != "Provider: Null" || over.Description != "No-op constructs." {
		t.Fatalf("the overview: %v %v %+v; want the index's title and description", err, served, over)
	}
	res, served, err := src.Page(ctx, g, "hashicorp", "null", "3.2.4", byKey["resources/resource"])
	if err != nil || !served || res.Title != "null_resource" || res.Body != "# null_resource\n" {
		t.Fatalf("the resource: %v %v %+v; want the front matter's title", err, served, res)
	}
	if _, served, err := src.Page(ctx, g, "hashicorp", "null", "3.2.4", byKey["guides/upgrade"]); err != nil || served {
		t.Fatalf("an error page of the host: %v %v, want not served", err, served)
	}
	if _, _, err := src.Page(ctx, g, "hashicorp", "null", "3.2.4", byKey["functions/parse"]); err == nil || errors.Is(err, ErrRefused) {
		t.Fatalf("a server's failure: %v, want an error to retry", err)
	}
	if _, _, err := src.Page(ctx, g, "hashicorp", "null", "3.2.4", byKey["data-sources/data_source"]); !errors.Is(err, ErrRefused) {
		t.Fatalf("a 403: %v, want ErrRefused", err)
	}
	if _, found, err := src.Index(ctx, g, "hashicorp", "null", "9.9.9"); err != nil || found {
		t.Fatalf("a version without an index: %v %v, want not found", err, found)
	}
	want := []string{
		base + "index.json application/json 8388608",
		base + "index.md text/markdown 2097152",
		base + "resources/resource.md text/markdown 2097152",
	}
	if got := strings.Join(g.asked[:3], "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("asked:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}
