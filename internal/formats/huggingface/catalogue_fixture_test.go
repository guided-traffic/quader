package huggingface

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The catalogue's fixture (check 22) reads answers of the Hub recorded once (testdata/catalogue/, about 31 KB): two pages of each search
// for imdb, of the models and of the datasets (R-HF-048), recorded on 2026-12-19 with a page size of 1, the half of the fixture's page
// of 2 each asks while both go on; and the model info, refs and model card of CompVis/stable-diffusion-v1-4, whose eight branches name
// eight commits. The second pages' Links are left out, so the search ends there. The card is the README.md of the commit the model info
// names; its front matter is stripped (R-HF-018).

const (
	catalogueModel = "CompVis/stable-diffusion-v1-4"
	// catalogueCommit is the commit the recorded model info names.
	catalogueCommit = "133a221b8aa7292a167afc5127cb63fb5005638b"
	// catalogueSearch is the text of the recorded searches.
	catalogueSearch = "imdb"
)

// recorded reads a recorded answer.
func recorded(name string) []byte {
	b, err := os.ReadFile(filepath.Join("testdata", "catalogue", name))
	if err != nil {
		panic(err)
	}
	return b
}

// searchURL is the address the format asks for a page of a kind's search of catalogueSearch, of one entry.
func searchURL(t repoType, cursor string) string {
	v := url.Values{"search": {catalogueSearch}, "limit": {"1"}}
	if cursor != "" {
		v.Set("cursor", cursor)
	}
	return hubURL + t.apiDir() + "?" + v.Encode()
}

// recordedSearch are the canned answers of both kinds' recorded searches: the first page of each with the Link it was answered, the
// second without one. It returns the Hub's cursor of each kind's second page.
func recordedSearch(answers map[string]formattest.CannedAnswer) map[repoType]string {
	json := http.Header{"Content-Type": {"application/json"}}
	cursors := map[repoType]string{}
	for _, t := range repoTypes {
		kind := t.fileDir()
		link := strings.TrimSpace(string(recorded("search-" + kind + "-1.link")))
		next, err := url.Parse(strings.TrimSuffix(strings.TrimPrefix(strings.SplitN(link, ";", 2)[0], "<"), ">"))
		if err != nil {
			panic(err)
		}
		cursors[t] = next.Query().Get("cursor")
		answers[searchURL(t, "")] = formattest.CannedAnswer{
			Status: http.StatusOK, Body: recorded("search-" + kind + "-1.json"),
			Header: http.Header{"Content-Type": {"application/json"}, "Link": {link}},
		}
		answers[searchURL(t, cursors[t])] = formattest.CannedAnswer{Status: http.StatusOK, Body: recorded("search-" + kind + "-2.json"), Header: json}
	}
	return cursors
}

// catalogueFixture is the fixture of check 22.
func catalogueFixture() *formattest.CatalogueFixture {
	answers := map[string]formattest.CannedAnswer{
		hubURL + catalogueModel + "/resolve/" + catalogueCommit + "/" + CardFile: {
			Status: http.StatusOK, Body: recorded(CardFile), Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}},
		},
	}
	recordedSearch(answers)
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "the Hub", Base: hubURL, Answers: answers,
		Documents: map[string][]byte{
			InfoPath(catalogueModel): recorded("model-info.json"),
			RefsPath(catalogueModel): recorded("refs.json"),
		},
		Search: catalogueSearch, Package: catalogueModel, Absent: "acme/absent", Limit: 2,
		Readme: "# Stable Diffusion v1-4 Model Card",
	}}}
}
