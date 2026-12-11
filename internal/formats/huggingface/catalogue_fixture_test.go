package huggingface

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The catalogue's fixture (check 22) reads answers of the Hub recorded once (testdata/catalogue/, about 27 KB): two pages of the search
// for tiny-random-gpt2 with a page size of 2, and the model info, refs and model card of CompVis/stable-diffusion-v1-4, whose eight
// branches name eight commits. The second page's Link is left out, so the search ends there. The card is the README.md of the commit
// the model info names; its front matter is stripped (R-HF-018).

const (
	catalogueModel = "CompVis/stable-diffusion-v1-4"
	// catalogueCommit is the commit the recorded model info names.
	catalogueCommit = "133a221b8aa7292a167afc5127cb63fb5005638b"
)

// recorded reads a recorded answer.
func recorded(name string) []byte {
	b, err := os.ReadFile(filepath.Join("testdata", "catalogue", name))
	if err != nil {
		panic(err)
	}
	return b
}

// searchURL is the address the format asks for a page of the search.
func searchURL(cursor string) string {
	v := url.Values{"search": {"tiny-random-gpt2"}, "limit": {"2"}}
	if cursor != "" {
		v.Set("cursor", cursor)
	}
	return hubURL + "api/models?" + v.Encode()
}

// catalogueFixture is the fixture of check 22.
func catalogueFixture() *formattest.CatalogueFixture {
	link := strings.TrimSpace(string(recorded("search-1.link")))
	next, err := url.Parse(strings.TrimSuffix(strings.TrimPrefix(strings.SplitN(link, ";", 2)[0], "<"), ">"))
	if err != nil {
		panic(err)
	}
	json := http.Header{"Content-Type": {"application/json"}}
	first := http.Header{"Content-Type": {"application/json"}, "Link": {link}}
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "the Hub", Base: hubURL,
		Answers: map[string]formattest.CannedAnswer{
			searchURL(""):                         {Status: http.StatusOK, Body: recorded("search-1.json"), Header: first},
			searchURL(next.Query().Get("cursor")): {Status: http.StatusOK, Body: recorded("search-2.json"), Header: json},
			hubURL + catalogueModel + "/resolve/" + catalogueCommit + "/" + CardFile: {
				Status: http.StatusOK, Body: recorded(CardFile), Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}},
			},
		},
		Documents: map[string][]byte{
			ModelInfoPath(catalogueModel): recorded("model-info.json"),
			RefsPath(catalogueModel):      recorded("refs.json"),
		},
		Search: "tiny-random-gpt2", Package: catalogueModel, Absent: "acme/absent", Limit: 2,
		Readme: "# Stable Diffusion v1-4 Model Card",
	}}}
}
