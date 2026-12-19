package composer

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_COMPOSER_018_TheHintNamesAComposerRepositorysURL: a site's page gives the hint that a Composer repository's URL is the one before
// packages.json, wpackagist's Composer 1 root the hint that Quader reads Composer 2, a JSON answer without metadata-url that it names
// none; Packagist's and Drupal's packages.json, a cut answer, a refusal, a plain 404 and a server's failure give none (R-COMPOSER-018,
// Q-COMPOSER-42). Unit, microseconds; bodies of a few dozen bytes.
func TestR_COMPOSER_018_TheHintNamesAComposerRepositorysURL(t *testing.T) {
	const probe = "https://example.com/packages.json"
	page := []byte("<!DOCTYPE html><html><body>Our packages</body></html>")
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"packagist.org's site", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/html; charset=UTF-8", Body: page}, HintWebPage},
		{"a site's 404 page", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintWebPage},
		{"wpackagist's Composer 1 root", formats.ProbeAnswer{
			Address: probe, Status: http.StatusOK, ContentType: "application/json",
			Body: []byte(`{"packages":[],"providers-url":"/p/%package%$%hash%.json","provider-includes":{"p/providers-this-week$%hash%.json":{}}}`),
		}, HintV1Only},
		{"JSON without metadata-url", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"packages":[]}`)}, HintRootUnreadable},
		{"a metadata-url without %package%", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"metadata-url":"/p2/all.json"}`)}, HintRootUnreadable},
		{"Packagist's packages.json", formats.ProbeAnswer{
			Address: probe, Status: http.StatusOK, ContentType: "application/json",
			Body: []byte(`{"packages":[],"providers-url":"/p/%package%$%hash%.json","metadata-url":"https://repo.packagist.org/p2/%package%.json","search":"https://packagist.org/search.json?q=%query%&type=%type%"}`),
		}, ""},
		{"Drupal's packages.json", formats.ProbeAnswer{
			Address: probe, Status: http.StatusOK, ContentType: "application/json",
			Body: []byte(`{"metadata-url":"/files/packages/8/p2/%package%.json","search":"/8/search.json?s=%query%"}`),
		}, ""},
		{"a packages.json above 64 KiB", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"packages":{"a/b":`), Cut: true}, ""},
		{"a refusal", formats.ProbeAnswer{Address: probe, Status: http.StatusUnauthorized, ContentType: "application/json", Body: []byte(`{"error":"auth"}`)}, ""},
		{"a plain 404", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/plain", Body: []byte("not found")}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: probe, Status: http.StatusBadGateway, ContentType: "text/html", Body: page}, ""},
	}
	for _, c := range cases {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		switch {
		case c.code == "" && ok:
			t.Errorf("%s: hint %+v, want none", c.name, h)
		case c.code != "" && (!ok || h.Code != c.code || !strings.HasPrefix(h.Message, c.a.Address+" ")):
			t.Errorf("%s: hint %+v %v, want %s with a sentence that names the address", c.name, h, ok, c.code)
		}
	}
}

func TestR_COMPOSER_018_TheConnectionTestNamesWhereTheDocumentsAndTheSearchAre(t *testing.T) {
	answer := func(body string) formats.ProbeAnswer {
		return formats.ProbeAnswer{Address: "https://packages.drupal.org/8/packages.json", Status: http.StatusOK, ContentType: "application/json", Body: []byte(body)}
	}
	cases := []struct {
		name string
		body string
		want []formats.ProbeFact
	}{
		{"Drupal's paths from /", `{"metadata-url":"/files/packages/8/p2/%package%.json","search":"/8/search.json?s=%query%"}`, []formats.ProbeFact{
			{Name: "metadataUrl", Value: "https://packages.drupal.org/files/packages/8/p2/%package%.json"},
			{Name: "searchUrl", Value: "https://packages.drupal.org/8/search.json?s=%query%"},
		}},
		{"Packagist's absolute addresses", `{"metadata-url":"https://repo.packagist.org/p2/%package%.json","search":"https://packagist.org/search.json?q=%query%&type=%type%"}`, []formats.ProbeFact{
			{Name: "metadataUrl", Value: "https://repo.packagist.org/p2/%package%.json"},
			{Name: "searchUrl", Value: "https://packagist.org/search.json?q=%query%&type=%type%"},
		}},
		{"no search", `{"metadata-url":"/p2/%package%.json"}`, []formats.ProbeFact{
			{Name: "metadataUrl", Value: "https://packages.drupal.org/p2/%package%.json"}, {Name: "searchUrl", Value: "none"},
		}},
		{"no Composer 2 repository", `{"packages":[]}`, nil},
	}
	for _, c := range cases {
		if got := (remoteAdapter{}).ProbeFacts(answer(c.body)); !slices.Equal(got, c.want) {
			t.Errorf("%s: facts %v, want %v", c.name, got, c.want)
		}
	}
}
