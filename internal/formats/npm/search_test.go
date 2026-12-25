package npm

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_NPM_037_TheQualifiersAndTheBoundsOfASearch: scope: and keywords: are qualifiers, every other term free text whose words are
// prefixes; size and from stay inside their bounds (Q-NPM-99, Q-NPM-100).
func TestR_NPM_037_TheQualifiersAndTheBoundsOfASearch(t *testing.T) {
	cases := []struct {
		name, query string
		want        searchParams
	}{
		{"free words are prefixes", "text=acme+UI-Kit", searchParams{size: 20, query: rows.SearchQuery{
			TSQuery: "'acme':* & 'ui':* & 'kit':*", Exact: "acme UI-Kit",
		}}},
		{"scope with and without @, folded", "text=scope:%40Acme+scope:acme+scope:Ölmann+ui", searchParams{size: 20, query: rows.SearchQuery{
			TSQuery: "'ui':*", Exact: "ui", Scopes: []string{"acme", "ölmann"},
		}}},
		{"keywords of every qualifier are alternatives", "text=keywords:React,Hooks,+keywords:react,cli", searchParams{
			size:  20,
			query: rows.SearchQuery{Keywords: []string{"react", "hooks", "cli"}},
		}},
		{"another qualifier is free text", "text=author:alice", searchParams{size: 20, query: rows.SearchQuery{
			TSQuery: "'author':* & 'alice':*", Exact: "author:alice",
		}}},
		{"an empty qualifier is none", "text=scope:+keywords:,", searchParams{size: 20}},
		{"no text matches every package", "", searchParams{size: 20}},
		{"size and from", "text=a&size=50&from=40", searchParams{size: 50, from: 40, query: rows.SearchQuery{TSQuery: "'a':*", Exact: "a"}}},
		{"size above the bound", "size=1000", searchParams{size: 250}},
		{"size below the bound", "size=0", searchParams{size: 1}},
		{"size no number", "size=many&from=-3", searchParams{size: 20}},
		{"from at the window", "from=5000", searchParams{size: 20, from: 5000}},
		{"from beyond the window", "from=5001", searchParams{size: 20, from: 5001, beyond: true}},
		{"the weights npm sends are ignored", "text=x&quality=0.65&popularity=0.98&maintenance=0.5", searchParams{
			size:  20,
			query: rows.SearchQuery{TSQuery: "'x':*", Exact: "x"},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, err := url.ParseQuery(c.query)
			if err != nil {
				t.Fatal(err)
			}
			if got := parseSearch(v); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("parseSearch(%q)\n got %+v\nwant %+v", c.query, got, c.want)
			}
		})
	}
	// Only the first 32 terms count.
	v := url.Values{"text": {strings.Repeat("w ", 40) + "scope:late"}}
	if got := parseSearch(v); len(got.query.Scopes) != 0 || strings.Count(got.query.TSQuery, "'w':*") != searchMaxTerms {
		t.Fatalf("%+v", got.query)
	}
}

// TestR_NPM_037_TheAnswerIsWhatNpmAndPnpmRead: objects[].package with the members npm's search output and pnpm 11's read
// (maintainers on every hit, a date as text), score, searchScore, total and time; links.npm is the package's page of the web interface,
// below /ui/ on the origin the link builder's Page names, a scoped name in two segments (Q-NPM-116, R-EP-005).
func TestR_NPM_037_TheAnswerIsWhatNpmAndPnpmRead(t *testing.T) {
	at := time.Date(2026, 10, 28, 9, 12, 44, 512_000_000, time.UTC)
	hits := []shownHit{
		{SearchHit: rows.SearchHit{
			Name: "@acme/ui", Version: "1.2.0", Description: "Acme UI kit", Keywords: []string{"ui"}, Date: at,
			Publisher: "alice", Maintainers: []string{"alice"},
		}, score: 1, project: "web"},
		{SearchHit: rows.SearchHit{Name: "left-pad", Version: "1.3.0"}, score: 0.25, project: "web"},
	}
	page := formattest.Links("https://packages.example.com", ID, qname.Repo{Project: "web", Key: "npm-all"}).Page
	b, err := json.Marshal(renderSearch(page, hits, 7, at))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"objects":[` +
		`{"package":{"name":"@acme/ui","scope":"acme","version":"1.2.0","description":"Acme UI kit","keywords":["ui"],` +
		`"date":"2026-10-28T09:12:44.512Z","links":{"npm":"https://packages.example.com/ui/projects/web/packages/npm/@acme/ui"},` +
		`"publisher":{"username":"alice"},"maintainers":[{"username":"alice"}]},` +
		`"score":{"final":1,"detail":{"maintenance":1,"popularity":1,"quality":1}},"searchScore":1},` +
		`{"package":{"name":"left-pad","scope":"unscoped","version":"1.3.0","keywords":[],` +
		`"links":{"npm":"https://packages.example.com/ui/projects/web/packages/npm/left-pad"},"maintainers":[]},` +
		`"score":{"final":0.25,"detail":{"maintenance":1,"popularity":1,"quality":1}},"searchScore":0.25}],` +
		`"total":7,"time":"2026-10-28T09:12:44.512Z"}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
	empty, _ := json.Marshal(renderSearch(page, nil, 0, at)) //nolint:errcheck // a struct of plain values
	if !strings.HasPrefix(string(empty), `{"objects":[],"total":0,`) {
		t.Fatalf("%s", empty)
	}
	// An endpoint that names no page of the web interface (endpoints.md Q-EP-112) leaves links.npm out; links stays an object.
	none, _ := json.Marshal(renderSearch(func(string) string { return "" }, hits[1:], 1, at)) //nolint:errcheck // a struct of plain values
	if !strings.Contains(string(none), `"links":{}`) {
		t.Fatalf("without page links: %s", none)
	}
}

// TestR_NPM_037_AVersionShownForAHiddenLatestIsFoundByItsOwnText: a package whose latest the caller may not see is shown with the newest
// version the caller may see, and kept only where that version's own text answers the query as the statements match (Q-NPM-114): every
// free word a prefix of a word of the name, the keywords or the description, and one of the keywords: qualifier's keywords.
func TestR_NPM_037_AVersionShownForAHiddenLatestIsFoundByItsOwnText(t *testing.T) {
	shown := rows.SearchHit{Name: "@acme/ui-kit", Version: "1.4.0", Description: "Buttons and Forms", Keywords: []string{"React", " widgets "}}
	cases := []struct {
		query string
		want  bool
	}{
		{"text=acme+kit", true},
		{"text=butt+form", true},
		{"text=reac", true},
		{"text=", true},
		{"text=tables", false},
		{"text=acme+tables", false},
		{"text=keywords:widgets", true},
		{"text=keywords:vue,react+button", true},
		{"text=keywords:vue", false},
		{"text=keywords:reac", false},
	}
	for _, c := range cases {
		v, err := url.ParseQuery(c.query)
		if err != nil {
			t.Fatal(err)
		}
		if got := textMatches(parseSearch(v).query, shown); got != c.want {
			t.Errorf("%s: %v, want %v", c.query, got, c.want)
		}
	}
}

// TestR_NPM_037_APackageBesideAProtectedPrefixIsListedAndLookedUp: with a claim of acme-* held elsewhere and a block of corp-*, the search
// of a remote, through a virtual repository and addressed directly, lists the stored packages acme and corp, whose own requests the
// remote serves, and none of the protected names, for a word that could be either; the lookup of a version answers the same way. The
// data port's twin with five records; microseconds.
func TestR_NPM_037_APackageBesideAProtectedPrefixIsListedAndLookedUp(t *testing.T) {
	owner := formats.RepoRef{ID: 2, Name: qr("owner"), Class: formats.Local, Format: ID}
	remote := formats.RepoRef{ID: 1, Name: qr("npm-remote"), Class: formats.Remote, Format: ID}
	block := []rules.Rule{{Kind: rc.KindSection, Pattern: "corp-*", Effect: rc.Block}}
	for _, class := range []formats.Class{formats.Virtual, formats.Remote} {
		twin := npmtest.New()
		o := formattest.HostOptions{Class: class, RepoKey: "npm-all", RepoID: 9, Data: twin, Resolver: formattest.Claimed{
			Prefix: "acme-", Owner: owner.Name, Planned: []formats.PlannedMember{{Member: remote, Tier: formats.TierRemote, MayFill: true}},
		}}
		if class == formats.Remote {
			o.RepoKey, o.RepoID, o.Delivery = remote.Name.Key, remote.ID, &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: block}
		}
		h := formattest.NewHost(New(), o)
		if class == formats.Virtual {
			m, err := repository.WithRules(repository.Repository{
				ID: "1", Name: remote.Name, Class: formats.Remote, Format: "npm", Lifecycle: repository.Active, Config: []byte(`{}`),
			}, rc.AllExceptBlocked, block, rules.Canon{})
			if err != nil {
				t.Fatal(err)
			}
			*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{m}, nil, 60)
		}
		all := []string{"acme", "acme-core", "corp", "corp-core", "left-pad"}
		for _, n := range all {
			fill := rows.RemoteFill{RepoID: remote.ID, Name: n, Search: rows.SearchSource{Latest: "1.0.0"}}
			if _, err := twin.ApplyFill(t.Context(), nil, fill); err != nil {
				t.Fatal(err)
			}
			twin.SetStored(n, "1.0.0", storedOf(remote.ID, n, ""))
		}
		for text, want := range map[string][]string{"": {"acme", "corp", "left-pad"}, "acme": {"acme"}, "corp": {"corp"}, "acme-core": nil, "corp-core": nil} {
			rq, err := h.NewRequest(t.Context(), http.MethodGet, "-/v1/search?text="+text, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp := h.ServeRequest(rq, false)
			var a struct {
				Objects []struct {
					Package struct {
						Name string `json:"name"`
					} `json:"package"`
				} `json:"objects"`
				Total int `json:"total"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &a); err != nil || resp.Code != http.StatusOK {
				t.Fatalf("%s, %q: %d %s", class, text, resp.Code, resp.Body)
			}
			var got []string
			for _, x := range a.Objects {
				got = append(got, x.Package.Name)
			}
			if slices.Sort(got); !slices.Equal(got, want) || a.Total != len(want) {
				t.Errorf("%s, %q: %v of %d, want %v", class, text, got, a.Total, want)
			}
		}
		if class == formats.Virtual {
			continue // its lookup asks the plan of the version's tarball
		}
		for _, n := range all {
			_, err := lookupOn(t, h, n, "1.0.0")
			if kept := n == "acme-core" || n == "corp-core"; kept != (errs.KindOf(err) == errs.NotFound) {
				t.Errorf("the lookup of %s: %v, kept %v", n, err, kept)
			}
		}
	}
}
