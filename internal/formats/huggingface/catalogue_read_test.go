package huggingface

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_AHuggingFaceLookupReadsTheModelsPageAndItsDownloadCommand: what the Hub's page and a model card show to copy reads as the
// model and the revision it names; a page of a space, and a text of no ID, are the shape error.
func TestR_CUR_029_AHuggingFaceLookupReadsTheModelsPageAndItsDownloadCommand(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"openai-community/gpt2", "openai-community/gpt2", ""},
		{"gpt2", "gpt2", ""},
		{"https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct", "Qwen/Qwen2.5-0.5B-Instruct", ""},
		{"https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct/tree/main", "Qwen/Qwen2.5-0.5B-Instruct", "main"},
		{"https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct/blob/v1.0/config.json", "Qwen/Qwen2.5-0.5B-Instruct", "v1.0"},
		{"https://huggingface.co/gpt2", "gpt2", ""},
		{"huggingface-cli download Qwen/Qwen2.5-0.5B-Instruct --local-dir ./m", "Qwen/Qwen2.5-0.5B-Instruct", ""},
		{"hf download openai-community/gpt2 --revision v1.0", "openai-community/gpt2", "v1.0"},
		{"git clone https://huggingface.co/openai-community/gpt2", "openai-community/gpt2", ""},
		{`model = AutoModelForCausalLM.from_pretrained("Qwen/Qwen2.5-0.5B-Instruct")`, "Qwen/Qwen2.5-0.5B-Instruct", ""},
		{`pipe = pipeline("text-generation", model="openai-community/gpt2")`, "openai-community/gpt2", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"https://huggingface.co/spaces/a/b", "hf download", "gpt 2"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a model; want the shape error", in)
		}
	}
}

// TestR_HF_048_AHuggingFaceLookupReadsADatasetsTexts: a dataset's page on the Hub (with its revision), its download command with
// --repo-type dataset, a load_dataset line, a repo_type="dataset" beside a repo_id, an hf:// path and its package name as typed read as
// the dataset datasets/{id} and the revision they name; the same texts without the dataset's marks still read as the model, and an
// hf:// path of a model as the model; a dataset's name of no ID is the shape error (R-HF-048). Unit tier, microseconds, no data.
func TestR_HF_048_AHuggingFaceLookupReadsADatasetsTexts(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"https://huggingface.co/datasets/stanfordnlp/imdb", "datasets/stanfordnlp/imdb", ""},
		{"https://huggingface.co/datasets/stanfordnlp/imdb/tree/main", "datasets/stanfordnlp/imdb", "main"},
		{"https://huggingface.co/datasets/stanfordnlp/imdb/blob/v1.0/README.md", "datasets/stanfordnlp/imdb", "v1.0"},
		{"https://hf.co/datasets/stanfordnlp/imdb/resolve/main/plain_text/train-00000-of-00001.parquet", "datasets/stanfordnlp/imdb", "main"},
		{"https://huggingface.co/datasets/squad", "datasets/squad", ""},
		{"hf download stanfordnlp/imdb --repo-type dataset", "datasets/stanfordnlp/imdb", ""},
		{"hf download --repo-type=dataset stanfordnlp/imdb --revision v1.0", "datasets/stanfordnlp/imdb", "v1.0"},
		{"huggingface-cli download stanfordnlp/imdb --repo-type dataset --local-dir ./d", "datasets/stanfordnlp/imdb", ""},
		{"git clone https://huggingface.co/datasets/stanfordnlp/imdb", "datasets/stanfordnlp/imdb", ""},
		{`ds = load_dataset("stanfordnlp/imdb")`, "datasets/stanfordnlp/imdb", ""},
		{`snapshot_download(repo_id="stanfordnlp/imdb", repo_type="dataset")`, "datasets/stanfordnlp/imdb", ""},
		{"hf://datasets/stanfordnlp/imdb", "datasets/stanfordnlp/imdb", ""},
		{"hf://datasets/stanfordnlp/imdb@refs%2Fconvert%2Fparquet/plain_text/train/0000.parquet", "datasets/stanfordnlp/imdb", "refs/convert/parquet"},
		{"datasets/stanfordnlp/imdb", "datasets/stanfordnlp/imdb", ""},
		{"hf download stanfordnlp/imdb --repo-type model", "stanfordnlp/imdb", ""},
		{`snapshot_download(repo_id="openai-community/gpt2")`, "openai-community/gpt2", ""},
		{"hf://openai-community/gpt2@main/config.json", "openai-community/gpt2", "main"},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"datasets/", "datasets/a/b/c", "hf://datasets/imdb", "https://huggingface.co/datasets", `load_dataset("a b")`} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a dataset; want the shape error", in)
		}
	}
}

// gatedUpstream is the Hub for a gated model whose terms the remote's account has not accepted: it answers the model info, in the Hub's
// spelling of the ID, and refuses the refs as the catalogue's upstream does (401).
type gatedUpstream struct{}

func (gatedUpstream) Base() *url.URL            { b, _ := url.Parse(hubURL); return b }
func (gatedUpstream) Settings() json.RawMessage { return nil }
func (gatedUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: 404}, nil
}

func (gatedUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	switch path {
	case InfoPath("acme/tiny"), InfoPath("Acme/Tiny"):
		return modelInfoDoc("Acme/Tiny", keptCommit), true, nil
	case RefsPath("Acme/Tiny"):
		return nil, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 401 to the document.",
			errs.WithCause(discover.ErrDocumentRefused))
	}
	return nil, false, nil
}

func (gatedUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// TestR_CUR_007_AGatedModelIsLookedUpWithItsHeadCommit: the Hub refuses the refs of a gated model to an account that has not accepted its
// terms; the lookup answers the model, in the Hub's spelling of its ID, with the commit its info names, not an upstream error.
func TestR_CUR_007_AGatedModelIsLookedUpWithItsHeadCommit(t *testing.T) {
	p, err := (remoteAdapter{}).Package(context.Background(), gatedUpstream{}, "acme/tiny", discover.VersionsRequest{})
	if err != nil || !p.Found || p.Name != "Acme/Tiny" || p.Total != 1 || p.Versions[0].Version != keptCommit {
		t.Fatalf("Package(acme/tiny) = %q found %v %+v, %v; want Acme/Tiny at %s", p.Name, p.Found, p.Versions, err, keptCommit)
	}
}

// cannedUpstream is the Hub answering canned answers by the URL asked, 404 for any other, and recording what it was asked.
type cannedUpstream struct {
	answers map[string]formattest.CannedAnswer
	asked   []string
}

func (u *cannedUpstream) Base() *url.URL            { b, _ := url.Parse(hubURL); return b }
func (u *cannedUpstream) Settings() json.RawMessage { return nil }
func (u *cannedUpstream) Get(_ context.Context, target *url.URL, _ string, _ int64) (*discover.Response, error) {
	u.asked = append(u.asked, target.String())
	a, ok := u.answers[target.String()]
	if !ok {
		return &discover.Response{Status: http.StatusNotFound, Header: http.Header{}}, nil
	}
	return &discover.Response{Status: a.Status, Header: a.Header, Body: a.Body}, nil
}

func (u *cannedUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return nil, false, nil
}

func (u *cannedUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// TestR_HF_048_ASearchPageListsModelsThenDatasets: over the Hub's recorded searches for imdb, a page of two asks each kind for one entry
// and lists the model, then the dataset by its package name; its cursor carries both of the Hub's cursors, and the next page asks each
// kind from its own and ends where both ended. Once the models have ended the datasets ask for the whole page, and a page of one asks the
// models alone (R-HF-048, Q-HF-147). Unit tier, microseconds; the recorded answers of 3.5 KB.
func TestR_HF_048_ASearchPageListsModelsThenDatasets(t *testing.T) {
	ctx := context.Background()
	u := &cannedUpstream{answers: map[string]formattest.CannedAnswer{}}
	cursors := recordedSearch(u.answers)
	names := func(p discover.SearchPage) []string {
		var out []string
		for _, h := range p.Hits {
			out = append(out, h.Name)
		}
		return out
	}
	q := discover.SearchQuery{Text: catalogueSearch, Limit: 2}
	p, err := (remoteAdapter{}).Search(ctx, u, q)
	want := []string{"tishak04/distilbert-imdb-sentiment", "datasets/saitejabandaru/imdb-top-700-movies-2026-edition"}
	if err != nil || p.Done || !slices.Equal(names(p), want) || !slices.Equal(u.asked, []string{searchURL(typeModel, ""), searchURL(typeDataset, "")}) {
		t.Fatalf("the first page: %v done %v, %v, asked %v; want %v", names(p), p.Done, err, u.asked, want)
	}
	var c searchCursor
	if json.Unmarshal(p.Cursor, &c) != nil || c.Models.Cursor != cursors[typeModel] || c.Datasets.Cursor != cursors[typeDataset] {
		t.Fatalf("the first page's cursor %s, want both of the Hub's", p.Cursor)
	}
	q.Cursor, u.asked = p.Cursor, nil
	p, err = (remoteAdapter{}).Search(ctx, u, q)
	want = []string{"balabuilds/distilbert-imdb-sentiment-lora", "datasets/stanfordnlp/imdb"}
	if err != nil || !p.Done || !slices.Equal(names(p), want) ||
		!slices.Equal(u.asked, []string{searchURL(typeModel, cursors[typeModel]), searchURL(typeDataset, cursors[typeDataset])}) {
		t.Fatalf("the second page: %v done %v, %v, asked %v; want %v and the end", names(p), p.Done, err, u.asked, want)
	}

	whole := hubURL + "api/datasets?" + url.Values{"search": {catalogueSearch}, "limit": {"2"}, "cursor": {cursors[typeDataset]}}.Encode()
	u.answers[whole] = u.answers[searchURL(typeDataset, cursors[typeDataset])]
	q.Cursor, u.asked = []byte(`{"models":{"done":true},"datasets":{"cursor":"`+cursors[typeDataset]+`"}}`), nil
	if p, err := (remoteAdapter{}).Search(ctx, u, q); err != nil || !p.Done || !slices.Equal(names(p), []string{"datasets/stanfordnlp/imdb"}) ||
		!slices.Equal(u.asked, []string{whole}) {
		t.Errorf("the datasets after the models ended: %v done %v, %v, asked %v", names(p), p.Done, err, u.asked)
	}

	one := hubURL + "api/models?" + url.Values{"search": {catalogueSearch}, "limit": {"1"}}.Encode()
	q, u.asked = discover.SearchQuery{Text: catalogueSearch, Limit: 1}, nil
	if p, err := (remoteAdapter{}).Search(ctx, u, q); err != nil || p.Done || len(p.Hits) != 1 || !slices.Equal(u.asked, []string{one}) {
		t.Errorf("a page of one: %v done %v, %v, asked %v; want the models alone", names(p), p.Done, err, u.asked)
	}
}

// TestR_HF_048_ASearchOfAKindTheUpstreamLacksHasEnded: an upstream that answers 404 to one kind's search, a Hub-compatible one without
// datasets, has ended that kind: the models fill the page and the next one, and where the models' search is the one missing the datasets
// take the whole first page. A 404 of both kinds, and any other failure of one, fail the search (R-HF-048, Q-HF-151). Unit tier,
// microseconds; the recorded answers of 3.5 KB.
func TestR_HF_048_ASearchOfAKindTheUpstreamLacksHasEnded(t *testing.T) {
	ctx := context.Background()
	whole := func(kind repoType, cursor string) string {
		v := url.Values{"search": {catalogueSearch}, "limit": {"2"}}
		if cursor != "" {
			v.Set("cursor", cursor)
		}
		return hubURL + kind.apiDir() + "?" + v.Encode()
	}
	q := discover.SearchQuery{Text: catalogueSearch, Limit: 2}

	recordedAnswers := map[string]formattest.CannedAnswer{}
	cursors := recordedSearch(recordedAnswers)
	models := &cannedUpstream{answers: map[string]formattest.CannedAnswer{
		searchURL(typeModel, ""): recordedAnswers[searchURL(typeModel, "")], whole(typeModel, cursors[typeModel]): recordedAnswers[searchURL(typeModel, cursors[typeModel])],
	}}
	p, err := (remoteAdapter{}).Search(ctx, models, q)
	if err != nil || p.Done || len(p.Hits) != 1 || !slices.Equal(models.asked, []string{searchURL(typeModel, ""), searchURL(typeDataset, "")}) {
		t.Fatalf("no datasets, the first page: %v done %v, %v, asked %v", p.Hits, p.Done, err, models.asked)
	}
	q.Cursor, models.asked = p.Cursor, nil
	if p, err := (remoteAdapter{}).Search(ctx, models, q); err != nil || !p.Done || len(p.Hits) != 1 ||
		!slices.Equal(models.asked, []string{whole(typeModel, cursors[typeModel])}) {
		t.Errorf("no datasets, the second page: %v done %v, %v, asked %v; want the models' whole page", p.Hits, p.Done, err, models.asked)
	}

	q.Cursor = nil
	datasets := &cannedUpstream{answers: map[string]formattest.CannedAnswer{whole(typeDataset, ""): recordedAnswers[searchURL(typeDataset, "")]}}
	if p, err := (remoteAdapter{}).Search(ctx, datasets, q); err != nil || p.Done || len(p.Hits) != 1 || p.Hits[0].Name != "datasets/saitejabandaru/imdb-top-700-movies-2026-edition" ||
		!slices.Equal(datasets.asked, []string{searchURL(typeModel, ""), whole(typeDataset, "")}) {
		t.Errorf("no models: %v done %v, %v, asked %v; want the datasets' whole page", p.Hits, p.Done, err, datasets.asked)
	}

	if _, err := (remoteAdapter{}).Search(ctx, &cannedUpstream{answers: map[string]formattest.CannedAnswer{}}, q); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("no search at all: %v, want the upstream's failure", err)
	}
	failing := &cannedUpstream{answers: map[string]formattest.CannedAnswer{
		searchURL(typeModel, ""): recordedAnswers[searchURL(typeModel, "")], searchURL(typeDataset, ""): {Status: http.StatusInternalServerError, Header: http.Header{}},
	}}
	if _, err := (remoteAdapter{}).Search(ctx, failing, q); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("the datasets' search failing: %v, want the upstream's failure", err)
	}
}
