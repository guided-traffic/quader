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

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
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

// TestR_HF_019_TheFactsOfAFrontMatter: the licence, the base model and the task of a front matter, from the recorded card and from crafted
// ones: "other" named by license_name, lists, values that are no short text left out, and a front matter that uses an alias, is too large
// or too deep, or is no mapping, giving none. Unit tier, microseconds to a millisecond; texts of bytes to 64 KiB.
func TestR_HF_019_TheFactsOfAFrontMatter(t *testing.T) {
	front, _, _ := splitCard(recordedCard(t, "qwen2.5-0.5b-instruct.md"))
	want := cardFacts{Licenses: []string{"apache-2.0"}, BaseModels: []string{"Qwen/Qwen2.5-0.5B"}, Task: "text-generation"}
	if got := readCardFacts(front); !reflect.DeepEqual(got, want) {
		t.Errorf("the recorded card: %+v, want %+v", got, want)
	}
	sd, _, _ := splitCard(string(recorded(CardFile)))
	if got := readCardFacts(sd); !reflect.DeepEqual(got, cardFacts{Licenses: []string{"creativeml-openrail-m"}}) {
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
		if got := readCardFacts(tc.front); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// TestR_HF_018_TheCardOfACommitIsBounded: the card rides last on a probe of its commit when its listing names a README.md of at most
// 1 MiB, once; a larger one, a directory of that name, or none adds nothing. Unit tier, microseconds; listings of a few entries.
func TestR_HF_018_TheCardOfACommitIsBounded(t *testing.T) {
	listing := func(t *testing.T, entries ...Entry) *Listing {
		t.Helper()
		b := newListingBuilder(keptCommit)
		if _, err := b.add(pageDoc(t, "", entries...)); err != nil {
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
