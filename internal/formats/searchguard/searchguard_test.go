package searchguard

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
	"unicode"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_CUR_002_ASearchTextIsReadWordByWord: the words are the runs of the characters a name holds, as typed and without the punctuation
// at their ends, each once. Microseconds.
func TestR_CUR_002_ASearchTextIsReadWordByWord(t *testing.T) {
	name := func(r rune) bool { return unicode.IsLetter(r) || r == '-' || r == '.' }
	for text, want := range map[string][]string{
		"":                       nil,
		"acme":                   {"acme"},
		`json "acme-core", json`: {"json", "acme-core"},
		"(-acme.core.)+http":     {"-acme.core.", "acme.core", "http"},
		"-- acme":                {"--", "acme"},
	} {
		if got := Words(text, name, ".-"); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// TestR_CUR_002_AnExactNameIsKeptOnlyWhereItIsProtectedItself: a package's exact name is kept from a member when a claim holds it there,
// when the member's delivery rules block it or, in mode onlyAllowed, allow nothing of it, and not when it is only the stem of a protected
// prefix; the guard of a typed word (KeepsAway) keeps the stem as well. A name a package rule allows beside a blocked section is not
// kept. Through a virtual repository and on a remote addressed directly. The kit's in-memory host; microseconds, no data.
func TestR_CUR_002_AnExactNameIsKeptOnlyWhereItIsProtectedItself(t *testing.T) {
	ref := func(id int64, key string, c formats.Class) formats.RepoRef {
		return formats.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: c, Format: "test"}
	}
	owner, remote := ref(2, "owner", formats.Local), ref(3, "remote", formats.Remote)
	blocks := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{
		{Kind: rc.KindSection, Pattern: "corp-*", Effect: rc.Block},
		{Kind: rc.KindPackage, Name: "corp-open", Effect: rc.Allow},
		{Kind: rc.KindPackage, Name: "bad", Effect: rc.Block},
	}}
	allows := &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "left-pad", Effect: rc.Allow}}}
	for _, c := range []struct {
		name       string
		rules      *formattest.DeliveryRules
		pkg        string
		exact, typ bool
	}{
		{"a claimed name", blocks, "acme-core", true, true},
		{"the stem of the claim", blocks, "acme", false, true},
		{"a blocked name", blocks, "corp-core", true, true},
		{"the stem of the block", blocks, "corp", false, true},
		{"a name allowed within the block", blocks, "corp-open", false, true},
		{"a package a rule blocks", blocks, "bad", true, true},
		{"a public name", blocks, "left-pad", false, false},
		{"a name no rule allows", allows, "right-pad", true, true},
		{"an allowed name", allows, "left-pad", false, false},
	} {
		for _, class := range []formats.Class{formats.Virtual, formats.Remote} {
			res := formattest.Claimed{Prefix: "acme-", Owner: owner.Name, Planned: []formats.PlannedMember{
				{Member: owner, Tier: formats.TierLocal}, {Member: remote, Tier: formats.TierRemote, MayFill: true, Position: 1},
			}}
			o := formattest.HostOptions{Class: class, RepoKey: "all", Resolver: res, Data: &testformat.MemStore{}}
			member := remote
			if class == formats.Remote {
				o.RepoKey, o.Delivery = remote.Name.Key, c.rules
			}
			h := formattest.NewHost(testformat.New(), o)
			if class == formats.Remote {
				member = h.Ref()
			} else {
				held := func(m formats.RepoRef) repository.Repository {
					return repository.Repository{ID: strconv.FormatInt(m.ID, 10), Name: m.Name, Class: m.Class, Format: string(m.Format), Lifecycle: repository.Active}
				}
				r, err := repository.WithRules(held(remote), c.rules.Mode, c.rules.Rules, rules.Canon{})
				if err != nil {
					t.Fatal(err)
				}
				*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{held(owner), r}, nil, 60)
			}
			rq, err := h.NewRequest(t.Context(), http.MethodGet, "left-pad/-/left-pad-1.0.0.tgz", nil)
			if err != nil {
				t.Fatal(err)
			}
			exact, err := KeepsPackage(t.Context(), rq, member, c.pkg)
			if err != nil {
				t.Fatal(err)
			}
			typed, err := KeepsAway(t.Context(), rq, member, []string{c.pkg})
			if err != nil {
				t.Fatal(err)
			}
			if exact != c.exact || typed != c.typ {
				t.Errorf("%s, %s: the exact name is kept %v, want %v; the typed word %v, want %v", class, c.name, exact, c.exact, typed, c.typ)
			}
			if class == formats.Virtual && c.exact && c.pkg == "acme-core" {
				if own, err := KeepsPackage(t.Context(), rq, owner, c.pkg); err != nil || own {
					t.Errorf("%s: kept from its claimant: %v %v", c.name, own, err)
				}
			}
		}
	}
}
