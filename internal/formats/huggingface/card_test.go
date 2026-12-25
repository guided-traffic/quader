package huggingface

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/test/hfstub"
)

// recordedCard reads a model card the Hub served (testdata/card/, recorded once: Qwen/Qwen2.5-0.5B-Instruct at main, 4.9 KB).
func recordedCard(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "card", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestR_HF_018_AFrontMatterIsStripped: a card's front matter is "---" on the first line up to the next "---" line; the body is the rest.
// A card without one, and one whose front matter is never closed, stays as it is; a "---" inside the body is the body's. Unit tier,
// microseconds; texts of a few bytes and the recorded card of 4.9 KB.
func TestR_HF_018_AFrontMatterIsStripped(t *testing.T) {
	for _, tc := range []struct {
		name, text, front, body string
		ok                      bool
	}{
		{"no front matter", "# Tiny\n\nA model.\n", "", "# Tiny\n\nA model.\n", false},
		{"a front matter", "---\nlicense: mit\n---\n# Tiny\n", "license: mit\n", "# Tiny\n", true},
		{"a rule in the body stays", "---\nlicense: mit\n---\n# Tiny\n\n---\n\nMore.\n", "license: mit\n", "# Tiny\n\n---\n\nMore.\n", true},
		{"never closed", "---\nlicense: mit\n# Tiny\n", "", "---\nlicense: mit\n# Tiny\n", false},
		{"a rule that does not start the card", "# Tiny\n---\nlicense: mit\n---\n", "", "# Tiny\n---\nlicense: mit\n---\n", false},
		{"a first line that is no delimiter", "--- \t\r\nlicense: mit\r\n---\r\n# Tiny\r\n", "license: mit\r\n", "# Tiny\r\n", true},
		{"a byte order mark and the end of the text", "\uFEFF---\nlicense: mit\n---", "license: mit\n", "", true},
		{"an empty front matter", "---\n---\n# Tiny\n", "", "# Tiny\n", true},
		{"only a delimiter", "---", "", "---", false},
		{"a delimiter that is longer", "----\nlicense: mit\n----\n# Tiny\n", "", "----\nlicense: mit\n----\n# Tiny\n", false},
	} {
		front, body, ok := splitCard(tc.text)
		if front != tc.front || body != tc.body || ok != tc.ok {
			t.Errorf("%s: front %q, body %q, ok %v; want %q, %q, %v", tc.name, front, body, ok, tc.front, tc.body, tc.ok)
		}
	}
	card := recordedCard(t, "qwen2.5-0.5b-instruct.md")
	body := cardText(card)
	if !strings.HasPrefix(body, "\n# Qwen2.5-0.5B-Instruct\n") || strings.Contains(body, "pipeline_tag") || len(body) >= len(card) {
		t.Errorf("the recorded card's body starts %q", body[:min(len(body), 60)])
	}
	if got := cardText("# Tiny \xff\n"); got != "# Tiny \uFFFD\n" {
		t.Errorf("a card of invalid UTF-8: %q", got)
	}
}

// factsOf are the facts of a front matter on a replica without a memory guard.
func factsOf(t *testing.T, front string, typ repoType) cardFacts {
	t.Helper()
	f, err := readCardFacts(t.Context(), front, typ)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// TestR_HF_019_TheFactsOfAFrontMatter: the licence, the base model and the task of a front matter, from the recorded card and from crafted
// ones: "other" named by license_name, lists, values that are no short text left out, and a front matter that uses an alias, is too large
// or too deep, or is no mapping, giving none. Unit tier, milliseconds; texts of bytes to 512 KiB.
func TestR_HF_019_TheFactsOfAFrontMatter(t *testing.T) {
	front, _, _ := splitCard(recordedCard(t, "qwen2.5-0.5b-instruct.md"))
	want := cardFacts{Licenses: []string{"apache-2.0"}, BaseModels: []string{"Qwen/Qwen2.5-0.5B"}, Task: "text-generation"}
	if got := factsOf(t, front, typeModel); !reflect.DeepEqual(got, want) {
		t.Errorf("the recorded card: %+v, want %+v", got, want)
	}
	sd, _, _ := splitCard(string(recorded(CardFile)))
	if got := factsOf(t, sd, typeModel); !reflect.DeepEqual(got, cardFacts{Licenses: []string{"creativeml-openrail-m"}}) {
		t.Errorf("the recorded card of the catalogue: %+v", got)
	}
	many := "tags:\n" + strings.Repeat("- a\n", maxFrontMatterNodes)
	for _, tc := range []struct {
		name, front string
		want        cardFacts
	}{
		{"other, named", "license: other\nlicense_name: llama3.1\n", cardFacts{Licenses: []string{"llama3.1"}}},
		{"other, unnamed", "license: other\n", cardFacts{Licenses: []string{"other"}}},
		{
			"lists", "license: [mit, apache-2.0]\nbase_model:\n- a/b\n- c/d\n- not a model id\n",
			cardFacts{Licenses: []string{"mit", "apache-2.0"}, BaseModels: []string{"a/b", "c/d"}},
		},
		{"a task that is a list", "pipeline_tag: [a, b]\n", cardFacts{}},
		{"a value with a control character", "license: \"mi\\u0007t\"\n", cardFacts{}},
		{"a null and a mapping", "license: ~\nbase_model: {a: b}\n", cardFacts{}},
		{"a value too long", "license: " + strings.Repeat("x", maxFactBytes+1) + "\n", cardFacts{}},
		{"the first of two keys", "license: mit\nlicense: gpl-3.0\n", cardFacts{Licenses: []string{"mit"}}},
		{"an alias", "base: &b a/b\nbase_model: *b\nlicense: mit\n", cardFacts{}},
		{"a tag", "license: !!str mit\n", cardFacts{}},
		{"too many nodes", "license: mit\n" + many, cardFacts{}},
		{"too large", "license: mit\nx: " + strings.Repeat("y", maxFrontMatterBytes) + "\n", cardFacts{}},
		{"no mapping", "- license\n- mit\n", cardFacts{}},
		{"no YAML", "license: [mit\n", cardFacts{}},
	} {
		if got := factsOf(t, tc.front, typeModel); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// TestR_HF_047_TheFactsOfADatasetCard: a dataset card gives the licence, its tasks and its size category: the test upstream's card and
// imdb's front matter as the Hub serves it, the first size of the Hub's set where the card names several or one outside it, the first 16
// tasks, and a model's facts left out; the refusals of R-HF-019 give none, and a model's card reads no dataset's facts. Unit tier,
// milliseconds; texts of bytes to 512 KiB and the test upstream's card of 317 bytes.
func TestR_HF_047_TheFactsOfADatasetCard(t *testing.T) {
	stub, err := hfstub.New(hfstub.Config{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := stub.Commit(hfstub.DatasetTickets, hfstub.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(c.Files, func(f hfstub.File) bool { return f.Path == CardFile })
	if i < 0 {
		t.Fatal("the test upstream's dataset has no card")
	}
	front, _, _ := splitCard(string(c.Files[i].Body))
	want := cardFacts{Licenses: []string{"mit"}, Tasks: []string{"text-classification"}, SizeCategory: "n<1K"}
	if got := factsOf(t, front, typeDataset); !reflect.DeepEqual(got, want) {
		t.Errorf("the test upstream's card: %+v, want %+v", got, want)
	}
	var tasks strings.Builder
	for n := range maxFactValues + 2 {
		fmt.Fprintf(&tasks, "- task-%d\n", n)
	}
	firstTasks := make([]string, maxFactValues)
	for n := range firstTasks {
		firstTasks[n] = fmt.Sprintf("task-%d", n)
	}
	for _, tc := range []struct {
		name, front string
		want        cardFacts
	}{
		{
			"imdb", "license:\n- other\ntask_categories:\n- text-classification\nsize_categories:\n- 10K<n<100K\nconfigs: []\n",
			cardFacts{Licenses: []string{"other"}, Tasks: []string{"text-classification"}, SizeCategory: "10K<n<100K"},
		},
		{"other, named", "license: other\nlicense_name: tickets-terms\n", cardFacts{Licenses: []string{"tickets-terms"}}},
		{"a size and a task as one value", "task_categories: translation\nsize_categories: n>1T\n", cardFacts{Tasks: []string{"translation"}, SizeCategory: "n>1T"}},
		{"the first size of the set", "size_categories:\n- unknown\n- 1M<n<10M\n- n<1K\n", cardFacts{SizeCategory: "1M<n<10M"}},
		{"a size outside the set", "size_categories: [10K<n<50K, 1k<n<10k]\n", cardFacts{}},
		{"the first tasks", "task_categories:\n" + tasks.String(), cardFacts{Tasks: firstTasks}},
		{"a model's facts", "base_model: a/b\npipeline_tag: text-generation\nlicense: mit\n", cardFacts{Licenses: []string{"mit"}}},
		{"an alias", "s: &s n<1K\nsize_categories: *s\n", cardFacts{}},
		{"too large", "size_categories: n<1K\nx: " + strings.Repeat("y", maxFrontMatterBytes) + "\n", cardFacts{}},
		{"no mapping", "- n<1K\n", cardFacts{}},
	} {
		if got := factsOf(t, tc.front, typeDataset); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
	if got := factsOf(t, front, typeModel); !reflect.DeepEqual(got, cardFacts{Licenses: []string{"mit"}}) {
		t.Errorf("a model's card of a dataset's front matter: %+v", got)
	}

	// The version's page: the tasks and the size category are members of the metadata beside the licence; a list reads no card.
	st := &memStore{files: map[string][]byte{FilePath(testDataset, keptCommit, CardFile): c.Files[i].Body}}
	vs := []formats.ViewVersion{{ID: 1, Repo: formats.RepoRef{ID: 7, Class: formats.Remote, Format: ID}, Package: testDataset, Version: keptCommit}}
	got, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs, formats.ViewSummary|formats.ViewDetails|formats.ViewFacts, nil)
	if d := got[1]; err != nil || !reflect.DeepEqual(d.Licenses, want.Licenses) || !reflect.DeepEqual(d.Metadata["tasks"], want.Tasks) ||
		d.Metadata["sizeCategory"] != want.SizeCategory || d.Metadata["task"] != nil || d.Metadata["baseModels"] != nil {
		t.Errorf("the dataset's version: %v %+v", err, d)
	}
	list, err := Format{}.View().Describe(context.Background(), portsOf{st}, vs, formats.ViewSummary|formats.ViewDetails, nil)
	if d := list[1]; err != nil || d.Metadata["tasks"] != nil || d.Metadata["sizeCategory"] != nil {
		t.Errorf("a list reads the dataset's card: %v %+v", err, d)
	}
}

// TestR_HF_018_TheCardOfACommitIsBounded: the card rides last on a probe of its commit when its listing names a README.md of at most
// 1 MiB, once; a larger one, a directory of that name, or none adds nothing. Unit tier, microseconds; listings of a few entries.
func TestR_HF_018_TheCardOfACommitIsBounded(t *testing.T) {
	listing := func(t *testing.T, entries ...Entry) *Listing {
		t.Helper()
		b := newListingBuilder(keptCommit)
		if _, err := b.add(free(), pageDoc(t, "", entries...)); err != nil {
			t.Fatal(err)
		}
		return b.l
	}
	config := Entry{Type: entryFile, OID: strings.Repeat("2", 40), Size: 70, Path: "config.json"}
	card := func(size int64) Entry {
		return Entry{Type: entryFile, OID: strings.Repeat("3", 40), Size: size, Path: CardFile}
	}
	probe := formats.Probe{Name: testModel, Version: keptCommit, Files: []formats.Path{{Path: FilePath(testModel, keptCommit, "config.json")}}}
	withIt := append(append([]formats.Path{}, probe.Files...), formats.Path{Path: FilePath(testModel, keptCommit, CardFile)})
	for _, tc := range []struct {
		name string
		l    *Listing
		want []formats.Path
	}{
		{"a card", listing(t, config, card(400)), withIt},
		{"a card of the bound", listing(t, config, card(MaxCardBytes)), withIt},
		{"a card above the bound", listing(t, config, card(MaxCardBytes+1)), probe.Files},
		{"no card", listing(t, config), probe.Files},
		{"a directory of the name", listing(t, config, Entry{Type: entryDirectory, OID: strings.Repeat("4", 40), Path: CardFile}), probe.Files},
	} {
		if got := withCard(probe, tc.l, testModel); !reflect.DeepEqual(got.Files, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got.Files, tc.want)
		}
	}
	twice := withCard(withCard(probe, listing(t, config, card(400)), testModel), listing(t, config, card(400)), testModel)
	if !reflect.DeepEqual(twice.Files, withIt) {
		t.Errorf("the card twice: %v", twice.Files)
	}
	st := &memStore{files: map[string][]byte{FilePath(testModel, keptCommit, CardFile): []byte(strings.Repeat("x", MaxCardBytes+1))}}
	if text, ok := storedCard(context.Background(), st, 1, testModel, keptCommit); ok || text != "" {
		t.Errorf("a stored card above the bound is shown: %d bytes", len(text))
	}
}

// TestR_HF_018_AStoredCommitsReadmeIsItsCard: a commit that holds its card has a README, its body without the front matter, and with the
// version's own page the licence, the base model and the task; a commit without one has none; a card that is all front matter has no
// README and its facts; every commit names its content, with or without a card, and a remote's commit without its stored card is
// incomplete. Unit tier, milliseconds; the recorded card of 4.9 KB.
func TestR_HF_018_AStoredCommitsReadmeIsItsCard(t *testing.T) {
	card := recordedCard(t, "qwen2.5-0.5b-instruct.md")
	st := &memStore{docs: screenDocs(t), files: map[string][]byte{
		FilePath(testModel, screenMain, CardFile): []byte(card),
		FilePath(testModel, screenTag, CardFile):  []byte("---\nlicense: mit\n---\n \n"),
	}}
	repo := formats.RepoRef{ID: 7, Class: formats.Remote, Format: ID}
	vs := []formats.ViewVersion{
		{ID: 1, Repo: repo, Package: testModel, Version: screenMain},
		{ID: 2, Repo: repo, Package: testModel, Version: screenRelease},
		{ID: 3, Repo: repo, Package: testModel, Version: screenTag},
	}
	a := Format{}.View()
	ctx := context.Background()

	got, err := a.Describe(ctx, portsOf{st}, vs, formats.ViewDetails|formats.ViewReadme, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := got[1]; !d.HasReadme || d.ReadmeFile != CardFile || d.Readme != cardText(card) || strings.Contains(d.Readme, "license:") ||
		d.ReadmeBase != FilePath(testModel, screenMain, "") {
		t.Errorf("the card of main: %v %q %q", d.HasReadme, d.ReadmeFile, d.Readme[:min(len(d.Readme), 60)])
	}
	if d := got[2]; d.HasReadme || d.Readme != "" {
		t.Errorf("a commit without a card has a README: %+v", d)
	}
	// Every copy of a commit names its content, the commit, so the page reads the card of another repository's copy (Q-UI-2411); a
	// remote's copy that did not store the card is incomplete (ADR-805), one that stored it is not, even a card all front matter.
	if d := got[2]; d.ContentKey != "commit "+screenRelease || !d.Incomplete {
		t.Errorf("a commit without its card: content key %q, incomplete %v", d.ContentKey, d.Incomplete)
	}
	if d := got[3]; d.HasReadme || d.Readme != "" || d.Incomplete || got[1].Incomplete {
		t.Errorf("a card that is all front matter has a README, or a stored card is incomplete: %+v", d)
	}

	facts, err := a.Describe(ctx, portsOf{st}, vs, formats.ViewSummary|formats.ViewDetails|formats.ViewFacts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := facts[1]; !d.HasReadme || d.Readme != "" || !reflect.DeepEqual(d.Licenses, []string{"apache-2.0"}) ||
		!reflect.DeepEqual(d.Metadata["baseModels"], []string{"Qwen/Qwen2.5-0.5B"}) || d.Metadata["task"] != "text-generation" {
		t.Errorf("the facts of main: %v %q %v %v", d.HasReadme, d.Licenses, d.Metadata["baseModels"], d.Metadata["task"])
	}
	if d := facts[3]; d.HasReadme || !reflect.DeepEqual(d.Licenses, []string{"mit"}) {
		t.Errorf("the facts of a card that is all front matter: %v %v", d.HasReadme, d.Licenses)
	}
	if d := facts[2]; d.Licenses != nil || d.Metadata["baseModels"] != nil || d.Metadata["task"] != nil {
		t.Errorf("a commit without a card has facts: %+v", d)
	}
	if list, err := a.Describe(ctx, portsOf{st}, vs, formats.ViewSummary|formats.ViewDetails, nil); err != nil || list[1].HasReadme {
		t.Errorf("a list reads the card: %v %v", list[1].HasReadme, err)
	}
}

// probeUpstream is a run's upstream whose Artifact answers the card's fetch with err and records the paths it was asked for.
type probeUpstream struct {
	err   error
	asked []string
}

func (*probeUpstream) Base() *url.URL            { return &url.URL{} }
func (*probeUpstream) Settings() json.RawMessage { return nil }
func (*probeUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("no document is read")
}

func (*probeUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return nil, false, errors.New("no document is read")
}

func (u *probeUpstream) Artifact(_ context.Context, path string, _ int64) ([]byte, bool, error) {
	u.asked = append(u.asked, path)
	return nil, u.err == nil, u.err
}

// probeRateLimit is an upstream's rate-limit answer.
type probeRateLimit struct{}

func (probeRateLimit) Error() string                     { return "429" }
func (probeRateLimit) RetryAfter() (time.Duration, bool) { return time.Minute, true }
func (probeRateLimit) RateLimitReason() string           { return "too_many_requests" }

// TestR_HF_018_ACardsFailureFailsNoFileOfTheDownload: the background download's content of a probe is its files without the card, which
// is fetched beside them; a failure of the card's own (the upstream's 502, a digest that does not match, a refusal) is dropped, and what
// ends the run for every file (a rate limit, a pre-emption, the shutdown, an offline remote, a cancelled run) is returned (Q-HF-60). Unit
// tier, microseconds; no bytes.
func TestR_HF_018_ACardsFailureFailsNoFileOfTheDownload(t *testing.T) {
	config, card := FilePath(testModel, keptCommit, "config.json"), FilePath(testModel, keptCommit, CardFile)
	probe := formats.Probe{Name: testModel, Version: keptCommit, Files: []formats.Path{{Path: config}, {Path: card}}}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name string
		ctx  context.Context
		err  error
		fail bool
	}{
		{"stored", context.Background(), nil, false},
		{"the upstream's 502", context.Background(), errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "502"), false},
		{"a digest that does not match", context.Background(), fmt.Errorf("permanent: %w", errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "x")), false},
		{"a refusal", context.Background(), errs.E(errs.Forbidden, errs.CodeForbidden, "gated"), false},
		{"a rate limit", context.Background(), fmt.Errorf("deferred: %w", probeRateLimit{}), true},
		{"a pre-emption", context.Background(), errors.New("pre-empted"), true},
		{"the shutdown", context.Background(), errs.E(errs.Unavailable, errs.CodeShuttingDown, "draining"), true},
		{"an offline remote", context.Background(), errs.E(errs.NotFound, errs.CodeNotCachedOffline, "offline"), true},
		{"a cancelled run", cancelled, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "502"), true},
	} {
		u := &probeUpstream{err: tc.err}
		items, err := remoteAdapter{}.ProbeContent(tc.ctx, u, probe)
		if !slices.Equal(u.asked, []string{card}) {
			t.Errorf("%s: the upstream was asked for %v, want the card", tc.name, u.asked)
		}
		if tc.fail {
			if err == nil {
				t.Errorf("%s: the run goes on", tc.name)
			}
			continue
		}
		if err != nil || len(items) != 1 || items[0].Path != config {
			t.Errorf("%s: %v, %v; want the client's file alone", tc.name, items, err)
		}
	}
	u := &probeUpstream{}
	if items, err := (remoteAdapter{}).ProbeContent(context.Background(), u, formats.Probe{Name: testModel, Version: keptCommit, Files: probe.Files[:1]}); err != nil ||
		len(items) != 1 || len(u.asked) != 0 {
		t.Errorf("a probe without a card: %v, %v, asked %v", items, err, u.asked)
	}
}

// TestR_HF_047_ADatasetOfManyConfigurationsShowsItsFacts: a benchmark collection writes the features and the splits of each configuration
// into its front matter, as GLUE's card does; 90 such configurations are above 64 KiB and 10,000 nodes, and the licence, the tasks and the
// rows are read all the same. The tree is charged to the replica's memory guard before it is built and given back, and a replica without
// room answers so instead of a page without facts. Unit tier, about 10 ms; one text of 90 KB.
func TestR_HF_047_ADatasetOfManyConfigurationsShowsItsFacts(t *testing.T) {
	var b strings.Builder
	b.WriteString("license:\n- mit\ntask_categories:\n- text-classification\nsize_categories:\n- 10K<n<100K\ndataset_info:\n")
	for n := range 90 {
		fmt.Fprintf(&b, "- config_name: subject-%d\n  features:\n", n)
		for f := range 20 {
			fmt.Fprintf(&b, "  - name: column_%d\n    dtype: string\n", f)
		}
		b.WriteString("  splits:\n")
		for _, split := range []string{"train", "validation", "test"} {
			fmt.Fprintf(&b, "  - name: %s\n    num_bytes: 4681603\n    num_examples: 1104\n", split)
		}
		b.WriteString("  download_size: 80767\n")
	}
	front := b.String()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(front), &root); err != nil {
		t.Fatal(err)
	}
	nodes := 0
	var count func(n *yaml.Node)
	count = func(n *yaml.Node) {
		nodes++
		for _, c := range n.Content {
			count(c)
		}
	}
	count(&root)
	if len(front) <= 64<<10 || nodes <= 10_000 {
		t.Fatalf("the front matter holds %d bytes and %d nodes, want more than 64 KiB and 10,000", len(front), nodes)
	}
	want := cardFacts{Licenses: []string{"mit"}, Tasks: []string{"text-classification"}, SizeCategory: "10K<n<100K"}
	var guard formattest.WorkLedger
	got, err := readCardFacts(guard.In(t.Context()), front, typeDataset)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v, want %+v", got, err, want)
	}
	if guard.Charged < int64(nodes)*200 || guard.Held != 0 {
		t.Errorf("%d bytes charged for %d nodes, %d still held", guard.Charged, nodes, guard.Held)
	}
	guard.Refuse = true
	if _, err := readCardFacts(guard.In(t.Context()), front, typeDataset); err == nil {
		t.Error("a replica without room read the front matter")
	}
}
