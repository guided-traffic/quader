package rawfiles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// linkDecider decides the link subject by its rule (authz link.go): read of the artifact at the link's path, nothing else; with
// ceiling set it refuses as an endpoint's exposure or a Bastion's distribution does.
type linkDecider struct {
	authz.Decider
	ceiling bool
}

func (linkDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return new(authz.Index), nil
}

func (d linkDecider) DecideOn(_ context.Context, _ *authz.Index, sub authz.Subject, c authz.Coordinate) authz.Decision {
	if d.ceiling {
		return authz.Decision{Outcome: authz.DenyHidden, Reason: authz.ReasonExposure}
	}
	if sub.Link != nil && sub.Link.Repo == c.Repository && sub.Link.Path == c.Path && c.Kind == authz.KindArtifact && !c.Listing {
		return authz.Decision{Outcome: authz.Allow, Reason: authz.ReasonAllowLink}
	}
	return authz.Decision{Outcome: authz.DenyHidden, Reason: authz.ReasonNoGrant}
}

func (linkDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, _ authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	return make([]bool, len(paths)), nil
}

// counted is a tree whose item lookups are counted: the statements a request costs behind the stage's one lookup.
type counted struct {
	tree
	lives int
}

func (c *counted) Live(ctx context.Context, r items.RepoRef, path string) (items.Item, bool, error) {
	c.lives++
	return c.tree.Live(ctx, r, path)
}

// gateFormat is a format whose serve-time check answers err: what the malware gate, the vulnerability block or the signature gate
// answer is decided at the same place of Stat, after the item was looked up.
type gateFormat struct{ err error }

func (gateFormat) Classify(repository.Repository, repository.Cleaned) files.PathClass {
	return files.PathClass{}
}

func (g gateFormat) ServeCheck(context.Context, repository.Repository, items.Item) error {
	return g.err
}

func (gateFormat) ServeFactsKey(repository.Repository, string) servefacts.Key {
	return servefacts.Key{}
}

func (gateFormat) DeliverySubject(_ repository.Repository, _, pkg string, _ servefacts.Facts) servefacts.Subject {
	return servefacts.Subject{Package: pkg}
}
func (gateFormat) RawDeploy(repository.Repository) error                      { return nil }
func (gateFormat) ImageManifest(repository.Repository, string) (string, bool) { return "", false }
func (gateFormat) ChecksumSidecars(repository.Repository) bool                { return true }
func (gateFormat) CheckRemoval(context.Context, meta.Tx, files.Removal) error { return nil }
func (gateFormat) CheckRestore(context.Context, meta.Tx, files.Removal) (items.CheckedOwners, error) {
	return items.CheckedOwners{}, nil
}

func (gateFormat) Unexposed(context.Context, repository.Repository, files.Exposure, []string) ([]bool, error) {
	return nil, nil
}

// noted counts the downloads the route reports for its links, and the links it marks as having opened their file.
type noted struct{ ids, opened []string }

func (n *noted) NoteUse(id string)                       { n.ids = append(n.ids, id) }
func (n *noted) Opened(_ context.Context, secret string) { n.opened = append(n.opened, secret) }

const (
	linkSecret = "qdr_lnk_000000000000000000000000000000000000000000005aUGf"
	linkID     = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12"
	linkPath   = "tools/installer/2.4.1/installer-2.4.1.msi"
)

// linkPrincipal is what the stage stores for a request on the link route: the link subject with its file, or with a refusal.
func linkPrincipal(refusal string, itemID int64, path string) caller.Principal {
	p := caller.Principal{Kind: caller.KindLink, Name: "qdr_lnk_0000", Credential: caller.Credential{
		Method: caller.MethodLink, TokenType: caller.TokenLNK,
		Link: &caller.LinkReach{Repo: qr("generic-local"), ItemID: itemID, Path: path, Refusal: refusal},
	}}
	if refusal == "" {
		p.Credential.TokenID = linkID
	}
	return p
}

// TestR_STOR_113_TheLinkRouteServesItsFileAndRefusesEverythingElseAlike: a link opens its file with the headers that keep it out of
// other hands; every refusal - an unknown, revoked or malformed link, one the endpoint does not accept, no link at all, a name that is
// not the file's, a path that holds another item, a file that is gone, a decision that refuses, a format's or a gate's refusal and a
// gate that waits - is one answer, byte for byte with the same headers, that names neither the link nor the repository nor the path. A
// refusal costs no item lookup unless the link opened a file: the lookups behind the stage's one statement are counted. A throttled
// address and an outage answer as what they are.
func TestR_STOR_113_TheLinkRouteServesItsFileAndRefusesEverythingElseAlike(t *testing.T) {
	var sum blob.Digest
	sum[0] = 9
	file := items.Item{ID: 42, RepoID: 5, Repository: qr("generic-local"), Path: linkPath, Kind: items.KindFile, Size: 3, Digest: sum, SHA512: make([]byte, 64)}
	newTree := func() *counted {
		return &counted{tree: tree{store: store{body: []byte("abc")}, at: map[string]items.Item{linkPath: file}}}
	}
	type result struct {
		answer
		lives   int
		refused bool
	}
	ask := func(t *testing.T, p caller.Principal, st *counted, f files.Formats, uses *noted, method, target string, ceiling ...bool) result {
		t.Helper()
		svc, err := files.New(files.Options{Items: st, Repos: repos{}, Formats: f})
		if err != nil {
			t.Fatal(err)
		}
		charge := &limits.Charge{}
		r := httptest.NewRequest(method, target, nil)
		r = r.WithContext(caller.WithPrincipal(limits.WithCharge(r.Context(), charge), p))
		rec := httptest.NewRecorder()
		o := Options{Service: svc, Decider: linkDecider{ceiling: len(ceiling) > 0}}
		if uses != nil {
			o.LinkUses = uses
		}
		New(o).ServeHTTP(rec, r)
		return result{answer: answer{status: rec.Code, header: rec.Header(), body: rec.Body.String()}, lives: st.lives, refused: charge.Refused()}
	}
	good := LinkPrefix + linkSecret + "/installer-2.4.1.msi"

	t.Run("GET and HEAD answer the file with the link's headers", func(t *testing.T) {
		for _, m := range []string{http.MethodGet, http.MethodHead} {
			uses := &noted{}
			got := ask(t, linkPrincipal("", 42, linkPath), newTree(), nil, uses, m, good)
			h := got.header
			if got.status != http.StatusOK || (m == http.MethodGet && got.body != "abc") || h.Get("Cache-Control") != "private, no-store" ||
				h.Get("Referrer-Policy") != "no-referrer" || h.Get("X-Robots-Tag") != "noindex" ||
				!strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || h.Get("ETag") == "" {
				t.Fatalf("%s: %d %v %q", m, got.status, h, got.body)
			}
			if want := map[string]int{http.MethodGet: 1, http.MethodHead: 0}[m]; len(uses.ids) != want || (want == 1 && uses.ids[0] != linkID) {
				t.Fatalf("%s: downloads counted %v", m, uses.ids)
			}
			if len(uses.opened) != 1 || uses.opened[0] != linkSecret {
				t.Fatalf("%s: the link opened its file and is marked %v", m, uses.opened)
			}
		}
	})

	baseline := ask(t, linkPrincipal("unknown", 0, ""), newTree(), nil, nil, http.MethodGet, good)
	if baseline.status != http.StatusNotFound || baseline.lives != 0 {
		t.Fatalf("the refusal of an unknown link: %+v", baseline)
	}
	for _, leak := range []string{linkSecret[8:], "generic-local", "installer", "tools/"} {
		if strings.Contains(baseline.body, leak) {
			t.Fatalf("the refusal names %q: %s", leak, baseline.body)
		}
	}
	gate := func(err error) files.Formats { return gateFormat{err: err} }
	for _, tc := range []struct {
		name   string
		p      caller.Principal
		f      files.Formats
		target string
		lives  int
		ceil   bool
	}{
		{"a revoked link", linkPrincipal("unknown", 0, ""), nil, good, 0, false},
		{"a malformed link", linkPrincipal("malformed", 0, ""), nil, good, 0, false},
		{"a link the endpoint does not accept", linkPrincipal("type_not_accepted", 0, ""), nil, good, 0, false},
		{"no link at all", caller.AnonymousPrincipal(), nil, good, 0, false},
		{"another name", linkPrincipal("", 42, linkPath), nil, LinkPrefix + linkSecret + "/installer-2.4.2.msi", 0, false},
		{"the name in a folder", linkPrincipal("", 42, linkPath), nil, LinkPrefix + linkSecret + "/2.4.1/installer-2.4.1.msi", 0, false},
		{"the path instead of the name", linkPrincipal("", 42, linkPath), nil, LinkPrefix + linkSecret + "/" + linkPath, 0, false},
		{"no name", linkPrincipal("", 42, linkPath), nil, LinkPrefix + linkSecret, 0, false},
		{"a name with a trailing slash", linkPrincipal("", 42, linkPath), nil, good + "/", 0, false},
		{"a ceiling that refuses", linkPrincipal("", 42, linkPath), nil, good, 0, true},
		{"a path that holds another item", linkPrincipal("", 41, linkPath), nil, good, 1, false},
		{"a format's refusal", linkPrincipal("", 42, linkPath), gate(errs.E(errs.NotFound, errs.CodeNotFound, "tombstoned")), good, 1, false},
		{"a gate's refusal naming the path", linkPrincipal("", 42, linkPath), gate(errs.E(errs.Forbidden, errs.CodeMalwareFound, "generic-local/"+linkPath+" holds malware")), good, 1, false},
		{"a gate that waits", linkPrincipal("", 42, linkPath), gate(errs.E(errs.Unavailable, errs.CodeMalwareCheckPending, "generic-local/"+linkPath+" is being scanned", errs.WithRetryAfter(time.Second))), good, 1, false},
		{"the signature gate that waits", linkPrincipal("", 42, linkPath), gate(errs.E(errs.Unavailable, errs.CodeSignatureCheckPending, "checking", errs.WithRetryAfter(time.Second))), good, 1, false},
	} {
		for _, m := range []string{http.MethodGet, http.MethodHead} {
			t.Run(m+" "+tc.name, func(t *testing.T) {
				var ceil []bool
				if tc.ceil {
					ceil = []bool{true}
				}
				uses := &noted{}
				got := ask(t, tc.p, newTree(), tc.f, uses, m, tc.target, ceil...)
				// A refused link opened nothing, so it is not marked: a decision that refuses (its creator may no longer read or deploy there)
				// leaves it refused before the lookup at a throttled address (Q-STOR-542).
				if len(uses.opened) != 0 || len(uses.ids) != 0 {
					t.Fatalf("a refused link was marked %v or counted %v", uses.opened, uses.ids)
				}
				want := baseline.answer
				if m == http.MethodHead {
					want = ask(t, linkPrincipal("unknown", 0, ""), newTree(), nil, nil, m, good).answer
				}
				if !reflect.DeepEqual(got.answer, want) {
					t.Fatalf("the answer differs from the refusal of an unknown link:\n got %+v\nwant %+v", got.answer, want)
				}
				if got.lives != tc.lives {
					t.Fatalf("%d item lookups, want %d", got.lives, tc.lives)
				}
			})
		}
	}
	t.Run("a throttled address and an outage answer as what they are, and name nothing", func(t *testing.T) {
		th := ask(t, linkPrincipal("throttled", 0, ""), newTree(), nil, nil, http.MethodGet, good)
		down := ask(t, linkPrincipal("unavailable", 0, ""), newTree(), nil, nil, http.MethodGet, good)
		storeDown := ask(t, linkPrincipal("", 42, linkPath), newTree(), gate(errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "down", errs.WithRetryAfter(time.Second))), nil, http.MethodGet, good)
		if th.status != http.StatusTooManyRequests || down.status != http.StatusServiceUnavailable || storeDown.status != http.StatusServiceUnavailable {
			t.Fatalf("statuses %d %d %d", th.status, down.status, storeDown.status)
		}
		for _, got := range []result{th, down, storeDown} {
			if strings.Contains(got.body, linkSecret[8:]) || got.header.Get("Cache-Control") != "private, no-store" || got.header.Get("Referrer-Policy") != "no-referrer" {
				t.Fatalf("%d: %v %s", got.status, got.header, got.body)
			}
		}
	})
	t.Run("a write is not allowed on a link", func(t *testing.T) {
		got := ask(t, caller.AnonymousPrincipal(), newTree(), nil, nil, http.MethodPut, good)
		if got.status != http.StatusMethodNotAllowed || got.header.Get("Allow") != "GET, HEAD" || strings.Contains(got.body, linkSecret[8:]) {
			t.Fatalf("%+v", got)
		}
	})
}
