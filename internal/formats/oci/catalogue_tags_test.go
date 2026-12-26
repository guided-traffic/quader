package oci

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// budgetedUpstream is a canned upstream with the catalogue's budget and keeper as the engine lends them: Get answers 429
// catalogue_budget_exhausted without sending once budget requests are sent, and Gathered keeps a step's whole form, or the part a stopped
// read gathered, which the next step reads on from (Q-CUR-299). sent counts the requests that went out.
type budgetedUpstream struct {
	canned
	budget int
	sent   int
	whole  any
	part   any
}

func (b *budgetedUpstream) Get(ctx context.Context, u *url.URL, accept string, max int64) (*discover.Response, error) {
	if b.sent >= b.budget {
		return nil, errs.E(errs.RateLimited, errs.CodeCatalogueBudgetExhausted, "the budget is spent")
	}
	b.sent++
	return b.canned.Get(ctx, u, accept, max)
}

func (b *budgetedUpstream) Gathered(ctx context.Context, _ string, step discover.GatherStep) (discover.Gathered, error) {
	if b.whole != nil {
		return discover.Gathered{V: b.whole, Whole: true, Found: true}, nil
	}
	g, err := step(ctx, b.part)
	switch {
	case g.Found && g.Whole:
		b.whole, b.part = g.V, nil
	case g.Found && g.V != nil:
		b.part = g.V
	}
	return g, err
}

// cosignPages serves the cut first page of ghcr.io's tags list of sigstore/cosign/cosign (testdata/catalogue/ghcr-tags-cosign.json) in
// pages of two, each with the Link to the next as ghcr.io writes it.
func cosignPages(t *testing.T) (answers map[string]discover.Response, pages int) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "catalogue", "ghcr-tags-cosign.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	const list = "https://ghcr.io/v2/sigstore/cosign/cosign/tags/list"
	answers = map[string]discover.Response{}
	last := ""
	for i := 0; i < len(doc.Tags); i += 2 {
		page := doc.Tags[i:min(i+2, len(doc.Tags))]
		body, _ := json.Marshal(map[string]any{"name": "sigstore/cosign/cosign", "tags": page})
		q := url.Values{"n": {"1000"}}
		if last != "" {
			q.Set("last", last)
		}
		h := http.Header{}
		if i+2 < len(doc.Tags) {
			h.Set("Link", fmt.Sprintf(`</v2/sigstore/cosign/cosign/tags/list?last=%s&n=1000>; rel="next"`, page[len(page)-1]))
		}
		answers[list+"?"+q.Encode()] = discover.Response{Status: http.StatusOK, Header: h, Body: body}
		last = page[len(page)-1]
		pages++
	}
	return answers, pages
}

// TestR_OCI_038_AnImagesTagsAreReadOnceAndPagedFromWhatWasRead: an image whose tags list takes many pages is read whole once, and the
// next page of its versions is answered from what was read, without a request (Q-OCI-355). ghcr.io's first page of
// sigstore/cosign/cosign of 2026-12-19, cut to eleven tags and served in six pages of two; milliseconds, 1 KB.
func TestR_OCI_038_AnImagesTagsAreReadOnceAndPagedFromWhatWasRead(t *testing.T) {
	ctx := context.Background()
	answers, pages := cosignPages(t)
	u := &budgetedUpstream{canned: canned{base: "https://ghcr.io/", answers: answers}, budget: 100}
	first, err := remoteAdapter{}.Package(ctx, u, "ghcr.io/sigstore/cosign/cosign", discover.VersionsRequest{Limit: 5})
	if err != nil || !first.Found || first.Partial || first.Total != 8 || len(first.Versions) != 5 || first.Versions[0].Version != "v1.6.0" {
		t.Fatalf("the first page: %+v %v, want 5 of 8 versions, v1.6.0 first, whole", first, err)
	}
	if u.sent != pages {
		t.Fatalf("the first page sent %d requests, want the %d pages of the tags list", u.sent, pages)
	}
	second, err := remoteAdapter{}.Package(ctx, u, "sigstore/cosign/cosign", discover.VersionsRequest{Limit: 5, Cursor: first.Cursor})
	if err != nil || len(second.Versions) != 3 || !second.Done || u.sent != pages {
		t.Fatalf("the second page: %+v %v after %d requests, want the last 3 versions and no request", second, err, u.sent)
	}
}

// TestR_CUR_008_AReadTheBudgetStopsAnswersWhatItReadAndReadsOn: a lookup whose tags list needs more requests than the budget allows answers
// the part it read, marked Partial, and no 429; the next call reads on from where the read stopped, so no page is read twice; a read the
// budget stops before its first page answers the budget's 429 (Q-CUR-299). The cut ghcr.io pages of the test above; milliseconds, 1 KB.
func TestR_CUR_008_AReadTheBudgetStopsAnswersWhatItReadAndReadsOn(t *testing.T) {
	ctx := context.Background()
	t.Run("R-CUR-008 the part, then the rest", func(t *testing.T) {
		answers, pages := cosignPages(t)
		u := &budgetedUpstream{canned: canned{base: "https://ghcr.io/", answers: answers}, budget: 3}
		part, err := remoteAdapter{}.Package(ctx, u, "sigstore/cosign/cosign", discover.VersionsRequest{Limit: 100})
		if err != nil || !part.Found || !part.Partial || u.sent != 3 {
			t.Fatalf("the stopped read: %+v %v after %d requests, want a partial answer of 3 pages", part, err, u.sent)
		}
		u.budget = 100
		whole, err := remoteAdapter{}.Package(ctx, u, "sigstore/cosign/cosign", discover.VersionsRequest{Limit: 100})
		if err != nil || whole.Partial || whole.Total != 8 || whole.Total <= part.Total {
			t.Fatalf("the next call: %+v %v, want the whole 8 versions", whole, err)
		}
		if u.sent != pages || !strings.Contains(u.asked[3], "last=") {
			t.Fatalf("%d requests (%v), want %d: the next call goes on at the fourth page", u.sent, u.asked, pages)
		}
	})
	t.Run("R-CUR-008 nothing read: the budget's 429", func(t *testing.T) {
		answers, _ := cosignPages(t)
		u := &budgetedUpstream{canned: canned{base: "https://ghcr.io/", answers: answers}}
		if _, err := (remoteAdapter{}).Package(ctx, u, "sigstore/cosign/cosign", discover.VersionsRequest{}); !readStopped(err) {
			t.Fatalf("got %v, want catalogue_budget_exhausted", err)
		}
	})
}

// TestR_OCI_038_DockerHubsPagesFlagTheirTagsAndTheTagsListAddsTheRest: an image with more tags than five pages of Docker Hub's API gets
// the rest from the tags list, asked for 10,000 a page; the attachments the API's pages tell still flag the tags they name, a tag only the
// tags list names has no flag, and a tag named by a digest is no version from either (Q-OCI-354). Docker Hub's answer for bitnami/redis
// of 2026-12-19 (testdata/catalogue) with a next page, four pages of one row and a tags list; milliseconds, 3 KB.
func TestR_OCI_038_DockerHubsPagesFlagTheirTagsAndTheTagsListAddsTheRest(t *testing.T) {
	const hub = "https://hub.docker.com/v2/namespaces/bitnami/repositories/redis/tags?page="
	first := recorded(t, http.StatusOK, "hub-tags-bitnami-redis.json")
	first.Body = []byte(strings.Replace(string(first.Body), `"next": null`, `"next": "p2"`, 1))
	answers := map[string]discover.Response{hub + "1&page_size=100": first}
	for page := 2; page <= wholeTagPages; page++ {
		answers[fmt.Sprintf("%s%d&page_size=100", hub, page)] = discover.Response{Status: http.StatusOK, Body: []byte(fmt.Sprintf(
			`{"count":642,"next":"more","results":[{"name":"7.2.%d","last_updated":"2026-11-0%dT10:00:00Z","full_size":1}]}`, page, page))}
	}
	answers["https://registry-1.docker.io/v2/bitnami/redis/tags/list?n=10000"] = discover.Response{Status: http.StatusOK, Body: []byte(
		`{"name":"bitnami/redis","tags":["7.2.1","7.2.2","latest","latest-metadata","sha256-` + strings.Repeat("ab", 32) + `.sig"]}`)}
	u := &budgetedUpstream{canned: canned{base: "https://registry-1.docker.io/", answers: answers}, budget: 100}
	p, err := remoteAdapter{}.Package(context.Background(), u, "bitnami/redis", discover.VersionsRequest{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string][]string{}
	for _, v := range p.Versions {
		flags[v.Version] = slices.DeleteFunc(slices.Clone(v.Flags), func(f string) bool { return f == "prerelease" })
	}
	want := map[string][]string{
		"latest":          {flagSignature, flagAttestation, flagAttachment},
		"latest-metadata": {flagSignature},
		"7.2.1":           {}, "7.2.2": {}, "7.2.3": {}, "7.2.4": {}, "7.2.5": {},
	}
	if fmt.Sprint(flags) != fmt.Sprint(want) || p.Total != 7 || p.Partial || u.sent != wholeTagPages+1 {
		t.Fatalf("got %v, total %d, partial %v after %d requests; want %v, total 7, whole, %d requests", flags, p.Total, p.Partial, u.sent, want,
			wholeTagPages+1)
	}
}

// TestR_OCI_038_ATagThatIsAHashIsACommitTagListedAfterTheNamedTags: an image's tag that is wholly 7 to 64 lowercase hex digits with a
// digit and a letter (a git commit, short or whole; a SHA-256), or `sha-` and 7 to 64 such digits, is a version flagged commit, listed
// after every other tag and counted in CommitTags, also on a filtered page; a hash inside another name, a number and a word are not
// (Q-OCI-356). The table testdata/commit-tags.json, which holds the statements (area postgres) and the web (commit-tag.spec.ts) to the
// same verdicts, and ghcr.io's first page of sigstore/cosign/cosign cut to eleven tags, 1 KB; milliseconds.
func TestR_OCI_038_ATagThatIsAHashIsACommitTagListedAfterTheNamedTags(t *testing.T) {
	ctx := context.Background()
	raw, err := os.ReadFile("testdata/commit-tags.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Tag, Why string
		Commit   bool
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("the cases: %d, %v", len(cases), err)
	}
	for _, c := range cases {
		if got := commitTag(c.Tag); got != c.Commit {
			t.Errorf("commitTag(%q) = %v, want %v: %s", c.Tag, got, c.Commit, c.Why)
		}
	}
	answers, _ := cosignPages(t)
	u := &budgetedUpstream{canned: canned{base: "https://ghcr.io/", answers: answers}, budget: 100}
	all, err := remoteAdapter{}.Package(ctx, u, "sigstore/cosign/cosign", discover.VersionsRequest{Limit: 100})
	if err != nil || all.Total != 8 || all.CommitTags != 7 || all.Versions[0].Version != "v1.6.0" || slices.Contains(all.Versions[0].Flags, flagCommit) {
		t.Fatalf("the image: %+v %v, want v1.6.0 first and 7 commit tags of 8 versions", all, err)
	}
	for _, v := range all.Versions[1:] {
		if !slices.Contains(v.Flags, flagCommit) {
			t.Errorf("%s: flags %v, want commit", v.Version, v.Flags)
		}
	}
	filtered, err := remoteAdapter{}.Package(ctx, u, "sigstore/cosign/cosign", discover.VersionsRequest{Limit: 100, Filter: "C2"})
	if err != nil || filtered.Total != 2 || filtered.CommitTags != 2 {
		t.Fatalf("filtered by C2: %+v %v, want the 2 commit tags that hold it, whatever the case", filtered, err)
	}
	named := slices.SortedFunc(slices.Values([]discover.VersionFacts{{Version: "5a337316c145c553847662d19cbb92f94d336a6b"}, {Version: "sha-4f2a9c1"}, {Version: "main"}, {Version: "v1.6.0"}}), newestTagFirst)
	if named[0].Version != "v1.6.0" || named[1].Version != "main" {
		t.Fatalf("the order: %v, want v1.6.0, main, then the commit tags", named)
	}
}
