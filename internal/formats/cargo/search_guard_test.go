package cargo

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// guard is the resolver of a remote, or of a virtual repository over one, that keeps the crate acme-core away from the remote.
type guard struct{ formattest.Resolver }

func (guard) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: vRemote, Tier: formats.TierRemote, MayFill: true}}}, nil
}

func (guard) KeepsAway(_ context.Context, _ *formats.Request, _ formats.RepoRef, term string) (bool, error) {
	return names.Canonical(term) == names.Canonical("acme-core"), nil
}

// TestR_CARGO_014_ASearchForAProtectedCrateStaysHere: a search with a word the configuration keeps away from the remote sends its upstream
// nothing and answers from the rows, on the remote and through a virtual repository, wherever in the query the word stands; so does a
// query of more words than the guard reads. Any other search is sent. Unit, one row of the protected crate.
func TestR_CARGO_014_ASearchForAProtectedCrateStaysHere(t *testing.T) {
	for _, c := range []struct {
		q    string
		asks bool
	}{
		{"http", true},
		{"http client", true},
		{strings.Repeat("http ", 17), true},
		{"acme_core", false},
		{"ACME-core", false},
		{"acme_core http", false},
		{"acme_core+http", false},
		{`"-acme-core-"`, false},
		{"a b c d e f g h i j k l m n o p q", false},
	} {
		for _, class := range []formats.Class{formats.Remote, formats.Virtual} {
			up := &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{Body: []byte(`{"crates":[{"name":"found","max_version":"1.0.0"}],"meta":{"total":1}}`)}, nil
			}}
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote, o.Resolver = class, kitUpstream, up, guard{}
			if class == formats.Virtual {
				o.RemoteURL, o.Members = "", []repository.Repository{vrepo(vRemote)}
			}
			h := formattest.NewHost(New(), o)
			if err := twinOf(t, h).PutVersion(t.Context(), nil, rows.Version{
				RepoID: h.Ref().ID, Canonical: names.Canonical("acme-core"), Name: "acme-core", VersionCanon: "0.9.0", Version: "0.9.0", Facts: []byte(`{}`), State: rows.StateLive,
			}); err != nil {
				t.Fatal(err)
			}
			res, err := send(h, http.MethodGet, pathCrates+"?q="+url.QueryEscape(c.q), nil)
			if err != nil || res.Code != http.StatusOK {
				t.Fatalf("%s, %q: %v %d %s", class, c.q, err, res.Code, res.Body)
			}
			var a searchAnswer
			if err := json.Unmarshal(res.Body.Bytes(), &a); err != nil {
				t.Fatal(err)
			}
			asked := slices.Contains(up.Asked(), "query "+pathCrates)
			if asked != c.asks || c.asks && (len(a.Crates) != 1 || a.Crates[0].Name != "found") {
				t.Errorf("%s, %q: asked the upstream %v, want %v; %s", class, c.q, asked, c.asks, res.Body)
			}
			if class == formats.Remote && c.q == "acme_core" && (len(a.Crates) != 1 || a.Crates[0].MaxVersion != "0.9.0") {
				t.Errorf("%s: the kept search does not answer the stored crate: %s", class, res.Body)
			}
		}
	}
}

// union plans two local members and a remote one, and keeps the crates below acme- away from every member but the first, as its claim does.
func union() formattest.Claimed {
	return formattest.Claimed{Prefix: names.Canonical("acme-"), Owner: vLocal.Name, Planned: []formats.PlannedMember{
		{Member: vLocal, Tier: formats.TierLocal}, {Member: vSecond, Tier: formats.TierLocal, Position: 1}, {Member: vRemote, Tier: formats.TierRemote, MayFill: true},
	}}
}

// TestR_CARGO_014_ACrateBesideAProtectedPrefixIsListed: with a claim of acme-* the search of a virtual repository lists the upstream's
// crate acme, whose own request the remote serves, and none below the prefix; the typed word acme, which may be meant for either, and a
// name below the prefix still send the upstream nothing. Unit, an upstream answer of three crates.
func TestR_CARGO_014_ACrateBesideAProtectedPrefixIsListed(t *testing.T) {
	for _, c := range []struct {
		q     string
		asked bool
		want  string
	}{
		{"http", true, "acme http-new"},
		{"acme", false, ""},
		{"acme-core", false, ""},
		{"http acme_core", false, ""},
	} {
		up := &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
			return &formats.QueryResult{Body: []byte(`{"crates":[{"name":"acme"},{"name":"acme-core"},{"name":"http-new"}],"meta":{"total":3}}`)}, nil
		}}
		o := hostOptions()
		o.Class, o.Remote, o.Resolver, o.Members = formats.Virtual, up, union(), []repository.Repository{vrepo(vLocal), vrepo(vSecond), vrepo(vRemote)}
		res, err := send(formattest.NewHost(New(), o), http.MethodGet, pathCrates+"?q="+url.QueryEscape(c.q), nil)
		if err != nil || res.Code != http.StatusOK {
			t.Fatalf("%q: %v %d %s", c.q, err, res.Code, res.Body)
		}
		var a searchAnswer
		if err := json.Unmarshal(res.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, x := range a.Crates {
			got = append(got, x.Name)
		}
		if asked := slices.Contains(up.Asked(), "query "+pathCrates); asked != c.asked || strings.Join(got, " ") != c.want {
			t.Errorf("%q: asked the upstream %v and listed %q, want %v and %q", c.q, asked, got, c.asked, c.want)
		}
	}
}

// TestR_CARGO_014_TheTotalCountsWhatTheSearchCouldList: a virtual repository's total counts each crate once and none a claim keeps away
// from the member that holds it, whatever the page holds of them; of an upstream's crates it takes out those its page shows and the
// search leaves out, a crate the remote's rules refuse among them, also on the remote itself. An upstream's total is a number it states,
// and none makes the sum negative or overflow. Unit, five rows.
func TestR_CARGO_014_TheTotalCountsWhatTheSearchCouldList(t *testing.T) {
	for _, c := range []struct {
		name     string
		class    formats.Class
		perPage  string
		upstream string
		want     string
		total    int
	}{
		{"each crate once, no claimed one", formats.Virtual, "10", `{"crates":[{"name":"http_a"},{"name":"acme-x"},{"name":"http-new"}],"meta":{"total":3}}`, "acme-tls http-a http-b http-new", 4},
		{"a page of one", formats.Virtual, "1", `{"crates":[{"name":"acme-x"}],"meta":{"total":1}}`, "acme-tls", 3},
		{"more upstream than its page shows", formats.Virtual, "2", `{"crates":[{"name":"http-a"},{"name":"http-new"}],"meta":{"total":40}}`, "acme-tls http-a", 42},
		{"a total below what the page shows", formats.Virtual, "10", `{"crates":[{"name":"http-new"}],"meta":{"total":-5}}`, "acme-tls http-a http-b http-new", 4},
		{"a total past every count", formats.Virtual, "10", `{"crates":[],"meta":{"total":9223372036854775807}}`, "acme-tls http-a http-b", math.MaxInt32},
		{"a refused crate on the remote", formats.Remote, "10", `{"crates":[{"name":"blocked"},{"name":"http-new"}],"meta":{"total":2}}`, "http-new", 1},
	} {
		o := hostOptions()
		o.Class, o.Remote = c.class, &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
			return &formats.QueryResult{Body: []byte(c.upstream)}, nil
		}}
		if c.class == formats.Remote {
			o.RemoteURL = kitUpstream
			o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "blocked", Effect: rc.Block}}}
		} else {
			o.Resolver, o.Members = union(), []repository.Repository{vrepo(vLocal), vrepo(vSecond), vrepo(vRemote)}
		}
		h := formattest.NewHost(New(), o)
		for _, r := range []struct {
			repo formats.RepoRef
			name string
		}{{vLocal, "acme-tls"}, {vLocal, "http-a"}, {vSecond, "acme-hidden"}, {vSecond, "http-a"}, {vSecond, "http-b"}} {
			if err := twinOf(t, h).PutVersion(t.Context(), nil, rows.Version{
				RepoID: r.repo.ID, Canonical: names.Canonical(r.name), Name: r.name, VersionCanon: "1.0.0", Version: "1.0.0", Facts: []byte(`{}`), State: rows.StateLive,
			}); err != nil {
				t.Fatal(err)
			}
		}
		res, err := send(h, http.MethodGet, pathCrates+"?q=&per_page="+c.perPage, nil)
		if err != nil || res.Code != http.StatusOK {
			t.Fatalf("%s: %v %d %s", c.name, err, res.Code, res.Body)
		}
		var a searchAnswer
		if err := json.Unmarshal(res.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, x := range a.Crates {
			got = append(got, x.Name)
		}
		if strings.Join(got, " ") != c.want || a.Meta.Total != c.total {
			t.Errorf("%s: %q of %d, want %q of %d", c.name, got, a.Meta.Total, c.want, c.total)
		}
	}
}

// TestR_REPO_005_TheSearchOfAVirtualRepositoryFollowsItsPatterns: the search of a virtual repository lists no crate its own exclude
// pattern refuses or its include list leaves out, in either spelling of a separator. Unit, an upstream answer of two crates.
func TestR_REPO_005_TheSearchOfAVirtualRepositoryFollowsItsPatterns(t *testing.T) {
	o := hostOptions()
	o.Class, o.Resolver, o.Members = formats.Virtual, union(), []repository.Repository{vrepo(vLocal), vrepo(vSecond), vrepo(vRemote)}
	o.Remote = &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		return &formats.QueryResult{Body: []byte(`{"crates":[{"name":"corp_core"},{"name":"http-new"}],"meta":{"total":2}}`)}, nil
	}}
	h := formattest.NewHost(New(), o)
	for _, c := range []struct {
		include, exclude []string
		want             string
	}{{nil, nil, "corp_core http-new"}, {nil, []string{"corp-*"}, "http-new"}, {[]string{"corp-*"}, nil, "corp_core"}} {
		h.SetPatterns(t, c.include, c.exclude)
		res, err := send(h, http.MethodGet, pathCrates+"?q=new", nil)
		if err != nil || res.Code != http.StatusOK {
			t.Fatal(err, res.Code)
		}
		var a searchAnswer
		if err := json.Unmarshal(res.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, x := range a.Crates {
			got = append(got, x.Name)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("include %q, exclude %q: the search lists %q, want %q", c.include, c.exclude, got, c.want)
		}
	}
}

// TestR_CARGO_014_ACopyShowsNoCrateAnUpstreamNames: where the version a local member's hit would show is a copy, a remote member's crate of
// the name is shown in its place, counted once; an own version, a copy above what the remote names and a copy no remote names stay. Unit,
// two rows a case.
func TestR_CARGO_014_ACopyShowsNoCrateAnUpstreamNames(t *testing.T) {
	for _, c := range []struct {
		name, upstream string
		copied         map[string]bool
		want           string
	}{
		{"a copy below the upstream's newest", "2.0.0", map[string]bool{"http@1.1.0": true}, "2.0.0 upstream"},
		{"a copy of the upstream's newest", "1.1.0", map[string]bool{"http@1.1.0": true}, "1.1.0 upstream"},
		{"an own version above a copy", "2.0.0", map[string]bool{"http@1.0.0": true}, "1.1.0 local"},
		{"a copy above what the upstream names", "1.0.5", map[string]bool{"http@1.1.0": true}, "1.1.0 local"},
		{"a copy the upstream does not name", "", map[string]bool{"http@1.1.0": true}, "1.1.0 local"},
	} {
		crates := ""
		if c.upstream != "" {
			crates = `{"name":"http","max_version":"` + c.upstream + `","description":"upstream"}`
		}
		o := hostOptions()
		o.Class, o.Resolver, o.Members = formats.Virtual, union(), []repository.Repository{vrepo(vLocal), vrepo(vSecond), vrepo(vRemote)}
		o.Remote = &formattest.MemRemote{Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
			return &formats.QueryResult{Body: []byte(`{"crates":[` + crates + `],"meta":{"total":` + strconv.Itoa(min(len(crates), 1)) + `}}`)}, nil
		}}
		h := formattest.NewHost(New(), o)
		twinOf(t, h).copied = c.copied
		for _, v := range []string{"1.0.0", "1.1.0"} {
			if err := twinOf(t, h).PutVersion(t.Context(), nil, rows.Version{
				RepoID: vLocal.ID, Canonical: "http", Name: "http", VersionCanon: v, Version: v, Facts: []byte(`{"description":"local"}`), State: rows.StateLive,
			}); err != nil {
				t.Fatal(err)
			}
		}
		res, err := send(h, http.MethodGet, pathCrates+"?q=http", nil)
		if err != nil || res.Code != http.StatusOK {
			t.Fatalf("%s: %v %d %s", c.name, err, res.Code, res.Body)
		}
		var a searchAnswer
		if err := json.Unmarshal(res.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		if len(a.Crates) != 1 || a.Meta.Total != 1 || a.Crates[0].Description == nil || a.Crates[0].MaxVersion+" "+*a.Crates[0].Description != c.want {
			t.Errorf("%s: %s, want %s alone", c.name, res.Body, c.want)
		}
	}
}
