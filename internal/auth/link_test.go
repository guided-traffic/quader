package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/netip"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/qname"
)

// fakeLinks resolves the links of a table by hash, counting the lookups and the failures as the links' service does.
type fakeLinks struct {
	known   map[[32]byte]Link
	revoked map[[32]byte]bool
	lookups int
	down    bool
}

func (f *fakeLinks) ResolveLink(ctx context.Context, hash [32]byte, req token.Request) (Link, error) {
	if req.Throttle != nil && req.Throttle.Exceeded(ctx) {
		return Link{}, &token.ThrottledError{RetryAfter: req.RetryAfter}
	}
	f.lookups++
	if f.down {
		return Link{}, errors.New("database down")
	}
	l, ok := f.known[hash]
	if !ok || f.revoked[hash] {
		if req.Throttle != nil {
			req.Throttle.Count(ctx)
		}
		if ok {
			return Link{}, token.ErrRevoked
		}
		return Link{}, token.ErrUnknown
	}
	return l, nil
}

// TestR_STOR_113_TheLinkRouteReadsTheLinkInItsPathAndNothingElse: on /files/-/<link>/<name> the stage reads the link from the path and
// ignores Authorization, a session cookie and the API-key header, valid or not, so a link answers every holder alike; a link that opens
// nothing is the link subject without a file, never a 401 (the route answers it), each well-formed one costing the one lookup and a
// malformed one none; what was looked up in vain counts on the address's throttle, and nothing else; an endpoint that does not accept lnk looks nothing up; a method
// other than GET and HEAD reads no credential at all (R-AUTH-001, R-AUTH-038, R-EP-010).
func TestR_STOR_113_TheLinkRouteReadsTheLinkInItsPathAndNothingElse(t *testing.T) {
	good, _ := token.Generate(token.TypeLNK)
	revoked, _ := token.Generate(token.TypeLNK)
	unknown, _ := token.Generate(token.TypeLNK)
	pat, _ := token.Generate(token.TypePAT)
	file := Link{ID: "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12", Hint: token.Hint(good), Repo: qname.Repo{Project: "web", Key: "generic-local"}, ItemID: 42, Path: "tools/x.msi", CreatedBy: alice.ID}
	links := &fakeLinks{known: map[[32]byte]Link{token.Hash(good): file, token.Hash(revoked): file}, revoked: map[[32]byte]bool{token.Hash(revoked): true}}
	lim := &countingLimiter{n: map[string]int{}}
	ft := &fakeTokens{known: map[string]token.Info{}}
	s := newStage(ft, Options{Links: links, Limiter: lim, Principals: creators(alice), ClientAddr: func(*http.Request) netip.Addr { return netip.MustParseAddr("203.0.113.7") }})
	foreign := []string{
		"Authorization", "Bearer " + pat,
		"Cookie", SessionCookie + "=whatever",
		HeaderAPIKey, pat,
	}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("x:"+pat))
	// An endpoint without anonymous access that accepts links: the link is a credential of its own.
	accepting := closedRules()
	accepting.TokenTypes = append(accepting.TokenTypes, token.TypeLNK)

	for _, hdr := range [][]string{nil, foreign, {"Authorization", basic}} {
		res, err := s.Authenticate(req(http.MethodGet, LinkPrefix+good+"/x.msi", hdr...), accepting)
		l := res.Credential.Link
		if err != nil || res.Principal.Kind != principal.KindLink || l == nil || l.Refusal != "" || l.ID != file.ID || l.ItemID != 42 ||
			res.Credential.Method != MethodLink || res.Credential.TokenID != file.ID || res.Principal.Name != file.Hint || res.Anonymous {
			t.Fatalf("headers %v: %+v, %v", hdr, res, err)
		}
		if c := l.Creator; c == nil || c.ID != alice.ID || c.Status != principal.StatusActive || len(c.Groups) != 1 {
			t.Fatalf("headers %v: the creator %+v", hdr, c)
		}
	}
	if ft.calls.Load() != 0 {
		t.Fatalf("the token in a header was looked up %d times", ft.calls.Load())
	}

	for _, tc := range []struct {
		name, path string
		rules      EndpointRules
		reason     string
		lookups    int
	}{
		{"unknown", LinkPrefix + unknown + "/x.msi", accepting, LinkUnknown, 1},
		{"revoked", LinkPrefix + revoked + "/x.msi", accepting, LinkUnknown, 1},
		{"a flipped checksum", LinkPrefix + flipLast(good) + "/x.msi", accepting, LinkMalformed, 0},
		{"a personal token in the path", LinkPrefix + pat + "/x.msi", accepting, LinkMalformed, 0},
		{"nothing after the route", LinkPrefix, accepting, LinkMalformed, 0},
		{"an endpoint that does not accept lnk", LinkPrefix + good + "/x.msi", defaultRules(), LinkNotAccepted, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, failures := links.lookups, lim.of("203.0.113.7")
			res, err := s.Authenticate(req(http.MethodGet, tc.path, foreign...), tc.rules)
			l := res.Credential.Link
			if err != nil || res.Principal.Kind != principal.KindLink || l == nil || l.Refusal != tc.reason || l.ItemID != 0 || res.Credential.TokenID != "" {
				t.Fatalf("%+v, %v", res, err)
			}
			if got := links.lookups - before; got != tc.lookups {
				t.Fatalf("%d lookups, want %d", got, tc.lookups)
			}
			if counted := lim.of("203.0.113.7") - failures; counted != tc.lookups {
				t.Fatalf("%d failures counted, want %d", counted, tc.lookups)
			}
		})
	}
	t.Run("a database that does not answer is no refusal of the link", func(t *testing.T) {
		down := newStage(ft, Options{Links: &fakeLinks{down: true}, Principals: creators(alice)})
		res, err := down.Authenticate(req(http.MethodHead, LinkPrefix+good+"/x.msi"), accepting)
		if err != nil || res.Credential.Link == nil || res.Credential.Link.Refusal != LinkUnavailable {
			t.Fatalf("%+v, %v", res, err)
		}
	})
	t.Run("a PUT reads no credential", func(t *testing.T) {
		res, err := s.Authenticate(req(http.MethodPut, LinkPrefix+good+"/x.msi", foreign...), closedRules())
		if err != nil || !res.Anonymous || res.Credential.Link != nil {
			t.Fatalf("%+v, %v", res, err)
		}
	})
	t.Run("an escaped route is no link route", func(t *testing.T) {
		before := links.lookups
		if _, err := s.Authenticate(req(http.MethodGet, "/files/%2D/"+good+"/x.msi"), closedRules()); err == nil || links.lookups != before {
			t.Fatalf("err %v, %d lookups", err, links.lookups-before)
		}
	})
}

// flipLast changes a token's last character to another one, so its checksum no longer holds. Setting it to a fixed
// letter would leave a token that already ends in that letter unchanged, one draw in 62.
func flipLast(token string) string {
	last := token[len(token)-1]
	repl := byte('x')
	if last == repl {
		repl = 'y'
	}
	return token[:len(token)-1] + string(repl)
}

// creators is a principal cache that knows the principals given, alice a member of team-web.
func creators(ps ...principal.Principal) fakeStore {
	f := fakeStore{groups: map[string][]principal.GroupRef{alice.ID: {{ID: "g1", Name: "team-web"}}}, byID: map[string]principal.Principal{}}
	for _, p := range ps {
		f.byID[p.ID] = p
	}
	return f
}

// TestR_STOR_113_AnUnknownCreatorIsTheRefusalOfAnUnknownLink: a link whose creator the principal cache does not know, or that names
// none, is refused as a link that does not exist (Q-STOR-645): the same refusal, counted on the address's throttle the same way, so the
// answer says nothing about the creator. A creator the cache knows reaches the decision point with its status and groups, whatever its
// kind: the decision refuses a disabled one or one that is not a user (internal/authz).
func TestR_STOR_113_AnUnknownCreatorIsTheRefusalOfAnUnknownLink(t *testing.T) {
	unknownLink, _ := token.Generate(token.TypeLNK)
	byGhost, _ := token.Generate(token.TypeLNK)
	byNobody, _ := token.Generate(token.TypeLNK)
	byDisabled, _ := token.Generate(token.TypeLNK)
	disabled := principal.Principal{ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a99", Kind: principal.KindUser, Name: "dora", Status: principal.StatusDisabled}
	link := func(creator string) Link {
		return Link{ID: "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12", Repo: qname.Repo{Project: "web", Key: "generic-local"}, ItemID: 42, Path: "x.msi", CreatedBy: creator}
	}
	links := &fakeLinks{known: map[[32]byte]Link{
		token.Hash(byGhost):    link("0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a00"),
		token.Hash(byNobody):   link(""),
		token.Hash(byDisabled): link(disabled.ID),
	}}
	lim := &countingLimiter{n: map[string]int{}}
	s := newStage(&fakeTokens{known: map[string]token.Info{}}, Options{
		Links: links, Limiter: lim, Principals: creators(alice, disabled),
		ClientAddr: func(*http.Request) netip.Addr { return netip.MustParseAddr("203.0.113.7") },
	})
	accepting := closedRules()
	accepting.TokenTypes = append(accepting.TokenTypes, token.TypeLNK)
	open := func(raw string) (Result, int) {
		t.Helper()
		before := lim.of("203.0.113.7")
		res, err := s.Authenticate(req(http.MethodGet, LinkPrefix+raw+"/x.msi"), accepting)
		if err != nil {
			t.Fatal(err)
		}
		return res, lim.of("203.0.113.7") - before
	}
	want, wantCounted := open(unknownLink)
	if want.Credential.Link == nil || want.Credential.Link.Refusal != LinkUnknown || wantCounted != 1 {
		t.Fatalf("an unknown link: %+v, %d counted", want, wantCounted)
	}
	for name, raw := range map[string]string{"a creator the cache does not know": byGhost, "a link that names no creator": byNobody} {
		got, counted := open(raw)
		if !reflect.DeepEqual(got, want) || counted != wantCounted {
			t.Fatalf("%s: %+v, %d counted; an unknown link is %+v, %d counted", name, got, counted, want, wantCounted)
		}
	}
	got, counted := open(byDisabled)
	if l := got.Credential.Link; l == nil || l.Refusal != "" || l.Creator == nil || l.Creator.Status != principal.StatusDisabled || counted != 0 {
		t.Fatalf("a disabled creator: %+v, %d counted", got, counted)
	}
}
