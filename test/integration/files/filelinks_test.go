//go:build integration

package files

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// linkResolver is the links' service as the stage asks it, as the composition root adapts it (internal/app wire_file_links.go).
type linkResolver struct{ s *filelinks.Service }

func (l linkResolver) ResolveLink(ctx context.Context, hash [32]byte, req token.Request) (auth.Link, error) {
	f, err := l.s.ResolveLink(ctx, hash, req)
	if err != nil {
		return auth.Link{}, err
	}
	return auth.Link{ID: f.ID, Hint: f.Hint, Repo: f.Repo, ItemID: f.ItemID, Path: f.Path, CreatedBy: f.CreatedBy}, nil
}

// linkRing is a key ring of one key in a file of the test's own.
func linkRing(t *testing.T) *secrets.KeyRing {
	t.Helper()
	f := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(f, []byte(base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{f}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var requestID = regexp.MustCompile(`"requestId":"[^"]*"`)

// linkCreator is the creator the stage read for the link route, as the composition root hands it on (internal/app m1_convert.go).
func linkCreator(c *auth.LinkCreator) *caller.LinkCreator {
	if c == nil {
		return nil
	}
	out := &caller.LinkCreator{ID: c.ID, Kind: caller.PrincipalKind(c.Kind), Name: c.Name, Active: c.Status == "active", External: c.External}
	for _, g := range c.Groups {
		out.Groups = append(out.Groups, caller.GroupRef{ID: g.ID, Name: g.Name})
	}
	return out
}

// TestR_STOR_112_ALinkOpensOneFileToWhoeverHoldsItUntilItIsRevokedOrTheFileIsDeleted: in a private repository the publisher creates a
// link in a signed-in session, a token makes none; anonymous curl fetches the file through it whatever else it sends, an overwrite serves
// the new bytes, the publisher is shown the link again and a read of the link never carries it; a revoke ends it and so does the delete of
// the file, journaled, and a later upload to the path opens nothing of it. A link opens its file only while its creator may read and deploy there:
// when the creator leaves the group that gave it deploy, the list shows creatorWithoutAccess and the link answers as an unknown one, and it
// opens again when the creator is back. Every refusal is one answer, byte for byte but for the request ID, and names nothing.
func TestR_STOR_112_ALinkOpensOneFileToWhoeverHoldsItUntilItIsRevokedOrTheFileIsDeleted(t *testing.T) {
	e := newEnv(t)
	e.breakGlass()
	ring := linkRing(t)
	a := e.newReplica("a", replicaOpts{validate: apitest.New(t, v1.EmbeddedYAML()), links: func(r *replica) *filelinks.Service {
		return filelinks.New(filelinks.Options{Store: filelinks.NewPG(r.db, r.rec), Ring: ring})
	}})
	stage := auth.New(auth.Options{Links: linkResolver{a.links}, Principals: creators{sqlPrincipals{e}}})
	rules := auth.EndpointRules{Name: "default", TokenTypes: []token.Type{token.TypePAT, token.TypeSAT, token.TypeCIT, token.TypeLNK}, Anonymous: true}
	e.links = func(r *http.Request) (caller.Principal, bool) {
		if !strings.HasPrefix(r.URL.EscapedPath(), auth.LinkPrefix) {
			return caller.Principal{}, false
		}
		res, err := stage.Authenticate(r, rules)
		if err != nil || res.Credential.Link == nil {
			return caller.AnonymousPrincipal(), true
		}
		l := res.Credential.Link
		return caller.Principal{Kind: caller.KindLink, Name: res.Principal.Name, Credential: caller.Credential{
			Method: caller.MethodLink, TokenID: l.ID, TokenType: caller.TokenLNK,
			Link: &caller.LinkReach{Repo: l.Repo, ItemID: l.ItemID, Path: l.Path, Refusal: l.Refusal, Creator: linkCreator(l.Creator)},
		}}, true
	}
	a.createRepository("generic-local", map[string]any{"visibility": map[string]any{"artifacts": "private", "wiki": "private"}})
	e.user("maint")
	e.grant(a, "maint-all", []string{"generic-local"}, authz.PatternLists{}, map[string][]string{"user:maint": {"read", "deploy", "overwrite", "delete"}})
	const file = "/files/it/generic-local/tools/x.bin"
	waitFor(t, "the policy", 10*time.Second, func() bool { return a.put("maint", file, "one").status/100 == 2 })
	if res := a.get("", file); res.status == http.StatusOK {
		t.Fatalf("the private file answers an anonymous caller: %d", res.status)
	}

	links := "/api/v1/projects/it/repositories/generic-local/links"
	if res := a.do("maint", http.MethodPost, links+"?path=tools/x.bin", nil); res.status != http.StatusForbidden || !strings.Contains(res.text(), `"session_required"`) {
		t.Fatalf("a token's create: %d %s, want 403 session_required", res.status, res.body)
	}
	maint := a.session("maint")
	created := a.do("maint", http.MethodPost, links+"?path=tools/x.bin", nil, maint...)
	if created.status != http.StatusCreated {
		t.Fatalf("create: %d %s", created.status, created.body)
	}
	link := created.json(t)
	address, id := link["address"].(string), link["id"].(string)
	if !strings.HasPrefix(address, "/files/-/qdr_lnk_") || !strings.HasSuffix(address, "/x.bin") || link["state"] != "active" {
		t.Fatalf("link %v", link)
	}
	secret := strings.TrimSuffix(strings.TrimPrefix(address, "/files/-/"), "/x.bin")

	got := a.get("", address, "Cookie", "__Host-qdr_session=forged")
	if got.status != http.StatusOK || got.text() != "one" || got.hdr("Cache-Control") != "private, no-store" || got.hdr("Referrer-Policy") != "no-referrer" ||
		got.hdr("X-Robots-Tag") != "noindex" {
		t.Fatalf("fetch: %d %v %q", got.status, got.header, got.body)
	}
	if got := a.do("nobody-at-all", http.MethodGet, address, nil); got.status != http.StatusOK {
		t.Fatalf("an invalid Authorization beside the link: %d %s", got.status, got.body)
	}
	if res := a.put("maint", file, "two"); res.status/100 != 2 {
		t.Fatalf("overwrite: %d %s", res.status, res.body)
	}
	if got := a.get("", address); got.text() != "two" {
		t.Fatalf("after the overwrite: %d %q", got.status, got.body)
	}
	if shown := a.do("maint", http.MethodPost, links+"/"+id+"/reveal", nil, maint...).json(t); shown["address"] != address {
		t.Fatalf("shown again: %v", shown)
	}
	if read := a.get("maint", links+"/"+id); read.status != http.StatusOK || strings.Contains(read.text(), secret) {
		t.Fatalf("a read of the link: %d %s", read.status, read.body)
	}

	// While the level public is restricted, who lacks security-settings:write makes no link and is shown none; each refusal is in the audit
	// with the file, and neither the link nor its secret (Q-AUTHZ-15550).
	e.exec("UPDATE visibility_settings SET restricted_levels = '{public}'")
	for _, call := range []string{links + "?path=tools/x.bin", links + "/" + id + "/reveal"} {
		if res := a.do("maint", http.MethodPost, call, nil, maint...); res.status != http.StatusForbidden || !strings.Contains(res.text(), `"visibility_level_restricted"`) {
			t.Fatalf("POST %s while public is restricted: %d %s", call, res.status, res.body)
		}
	}
	e.exec("UPDATE visibility_settings SET restricted_levels = '{}'")
	refusedLinks := 0
	for _, ev := range a.rec.ofType("authz.denied") {
		if ev.Reason != "deny.capability" || ev.Repository != "it/generic-local" {
			continue
		}
		refusedLinks++
		raw, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		if ev.Path != "tools/x.bin" || !strings.Contains(string(ev.Details), `"security-settings:write"`) || strings.Contains(string(raw), id) || strings.Contains(string(raw), secret) {
			t.Errorf("the event of a refused link: %s", raw)
		}
	}
	if refusedLinks != 2 {
		t.Errorf("%d events of refused links, want 2", refusedLinks)
	}

	unknown, _ := token.Generate(token.TypeLNK)
	refusal := a.get("", "/files/-/"+unknown+"/x.bin")
	if refusal.status != http.StatusNotFound || strings.Contains(refusal.text(), secret[8:]) || strings.Contains(refusal.text(), "generic-local") {
		t.Fatalf("an unknown link: %d %s", refusal.status, refusal.body)
	}
	same := func(what string, res response) {
		t.Helper()
		if res.status != refusal.status || requestID.ReplaceAllString(res.text(), "") != requestID.ReplaceAllString(refusal.text(), "") ||
			res.hdr("Content-Type") != refusal.hdr("Content-Type") || res.hdr("Cache-Control") != refusal.hdr("Cache-Control") {
			t.Fatalf("%s: %d %v %s, want the refusal of an unknown link", what, res.status, res.header, res.body)
		}
	}
	same("another name", a.get("", "/files/-/"+secret+"/y.bin"))

	if res := a.do("maint", http.MethodDelete, links+"/"+id, nil); res.status != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", res.status, res.body)
	}
	same("a revoked link", a.get("", address))

	second := a.do("maint", http.MethodPost, links+"?path=tools/x.bin", nil, maint...).json(t)
	if got := a.get("", second["address"].(string)); got.status != http.StatusOK {
		t.Fatalf("the second link: %d", got.status)
	}
	if res := a.do("maint", http.MethodDelete, file, nil); res.status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", res.status, res.body)
	}
	same("a deleted file's link", a.get("", second["address"].(string)))
	if res := a.put("maint", file, "three"); res.status/100 != 2 {
		t.Fatalf("upload again: %d", res.status)
	}
	same("the deleted file's link after a new upload", a.get("", second["address"].(string)))

	// R-AUTH-029: whoever finds a link hands it in at the revocation of a token by its value, without a credential.
	leaked := a.do("maint", http.MethodPost, links+"?path=tools/x.bin", nil, maint...).json(t)
	leakedSecret := strings.TrimSuffix(strings.TrimPrefix(leaked["address"].(string), "/files/-/"), "/x.bin")
	for i := 0; i < 2; i++ {
		if res := a.postJSON("", "/api/v1/tokens/revoke", map[string]any{"token": leakedSecret}); res.status != http.StatusAccepted {
			t.Fatalf("hand in the leaked link (%d): %d %s", i, res.status, res.body)
		}
	}
	same("a leaked link", a.get("", leaked["address"].(string)))

	revoked := a.rec.ofType(audit.EventFileLinkRevoked)
	if len(revoked) != 3 || revoked[0].Reason != filelinks.ReasonRevoked || revoked[1].Reason != filelinks.ReasonFileDeleted || len(revoked[1].Journal) == 0 ||
		revoked[2].Reason != filelinks.ReasonLeaked || revoked[2].Actor.Kind != "anonymous" || revoked[2].Source.ClientAddr == "" {
		t.Fatalf("revocation events %+v", revoked)
	}
	list := a.get("maint", links+"?path=tools/x.bin").json(t)["items"].([]any)
	states := map[string]int{}
	for _, it := range list {
		states[it.(map[string]any)["state"].(string)]++
	}
	if len(list) != 3 || states["revoked"] != 2 || states["fileDeleted"] != 1 {
		t.Fatalf("list %v", list)
	}

	// Q-STOR-645, Q-STOR-647: a link opens its file while its creator may read and deploy there. dev does through the group devs; out of
	// it, its link is listed as creatorWithoutAccess to whoever manages it and answers as an unknown link; back in, it opens again.
	dev := e.user("dev", "devs")
	e.grant(a, "devs-deploy", []string{"generic-local"}, authz.PatternLists{}, map[string][]string{"group:devs": {"read", "deploy"}})
	waitFor(t, "the policy of devs", 10*time.Second, func() bool {
		return a.do("dev", http.MethodPost, links+"?path=tools/x.bin", nil, a.session("dev")...).status == http.StatusCreated
	})
	var devLink map[string]any
	stateOf := func() string {
		t.Helper()
		devLink = nil
		for _, it := range a.get("maint", links+"?path=tools/x.bin").json(t)["items"].([]any) {
			if l := it.(map[string]any); l["createdBy"] == "user:dev" && l["revokedAt"] == nil {
				devLink = l
			}
		}
		if devLink == nil {
			t.Fatal("dev's link is not listed")
		}
		return devLink["state"].(string)
	}
	if st := stateOf(); st != "active" || devLink["createdByCaller"] != false {
		t.Fatalf("dev's link while dev may deploy: %v", devLink)
	}
	devAddress := a.do("dev", http.MethodPost, links+"/"+devLink["id"].(string)+"/reveal", nil, a.session("dev")...).json(t)["address"].(string)
	if res := a.do("maint", http.MethodPost, links+"/"+devLink["id"].(string)+"/reveal", nil, maint...); res.status != http.StatusForbidden ||
		strings.Contains(res.text(), devAddress) {
		t.Fatalf("another deploy holder's reveal: %d %s, want 403", res.status, res.body)
	}
	if got := a.get("", devAddress); got.status != http.StatusOK {
		t.Fatalf("dev's link: %d", got.status)
	}
	e.leave("dev", "devs")
	if st := stateOf(); st != "creatorWithoutAccess" {
		t.Fatalf("dev's link after dev left devs: %v", devLink)
	}
	same("a link whose creator lost access", a.get("", devAddress))
	e.rejoin(dev)
	if got := a.get("", devAddress); got.status != http.StatusOK || stateOf() != "active" {
		t.Fatalf("dev's link with dev back in devs: %d, %v", got.status, devLink)
	}

	// A link is bound to its repository: under another repository its creator manages, its ID names nothing, and the link lives on.
	live := a.do("maint", http.MethodPost, links+"?path=tools/x.bin", nil, maint...).json(t)
	a.createRepository("generic-other", nil)
	e.grant(a, "maint-other", []string{"generic-other"}, authz.PatternLists{}, map[string][]string{"user:maint": {"read", "deploy", "overwrite", "delete"}})
	waitFor(t, "the policy of generic-other", 10*time.Second, func() bool { return a.put("maint", "/files/it/generic-other/probe.bin", "p").status/100 == 2 })
	foreign := "/api/v1/projects/it/repositories/generic-other/links/" + live["id"].(string)
	for _, m := range []string{http.MethodGet, http.MethodDelete} {
		if res := a.do("maint", m, foreign, nil); res.status != http.StatusNotFound {
			t.Fatalf("%s of a link under another repository: %d %s, want 404", m, res.status, res.body)
		}
	}
	if got := a.get("", live["address"].(string)); got.status != http.StatusOK {
		t.Fatalf("the link after the foreign calls: %d", got.status)
	}

	t.Run("R-API-088 the links of a file are read page by page, those nobody revoked first", func(t *testing.T) {
		a := a.at(t)
		linksArePaged(t, a, maint)
	})

	t.Run("R-STOR-112 a generated file's links end when Quader removes it", func(t *testing.T) {
		a := a.at(t)
		generatedFilesLinkEnds(t, a, maint)
	})

	// R-REPO-004: a disabled repository takes no part in download; its link answers as an unknown link does.
	g := a.get("admin", "/api/v1/projects/it/repositories/generic-local")
	if res := a.do("admin", http.MethodPatch, "/api/v1/projects/it/repositories/generic-local", strings.NewReader(`{"disabled":true}`),
		"Content-Type", "application/merge-patch+json", "If-Match", g.hdr("ETag")); res.status != http.StatusOK {
		t.Fatalf("disable: %d %s", res.status, res.body)
	}
	waitFor(t, "the repository disabled", 10*time.Second, func() bool { return a.get("maint", file).status == http.StatusNotFound })
	same("a link of a disabled repository", a.get("", live["address"].(string)))
}

// linksArePaged: five links to generic-other's probe.bin, the second and the last made revoked, are read in pages of two: the three live
// ones newest first, then the revoked ones newest first, each once, with the total of the file on every page; the repository's list reads
// the same links without a total. The cursor of one list opens no other.
func linksArePaged(t *testing.T, a *replica, session []string) {
	const links = "/api/v1/projects/it/repositories/generic-other/links"
	const ofFile = links + "?path=probe.bin"
	var ids []string
	for range 5 {
		l := a.do("maint", http.MethodPost, ofFile, nil, session...).json(t)
		ids = append(ids, l["id"].(string))
	}
	for _, i := range []int{1, 4} {
		if res := a.do("maint", http.MethodDelete, links+"/"+ids[i], nil); res.status != http.StatusNoContent {
			t.Fatalf("revoke link %d: %d %s", i, res.status, res.body)
		}
	}
	want := []string{ids[3], ids[2], ids[0], ids[4], ids[1]}
	var cursor string
	for _, list := range []struct {
		address string
		total   any
	}{{ofFile + "&limit=2", 5.0}, {links + "?limit=2", nil}} {
		var got []string
		var sizes []int
		for next := ""; ; {
			address := list.address
			if next != "" {
				address += "&cursor=" + url.QueryEscape(next)
			}
			res := a.get("maint", address)
			if res.status != http.StatusOK {
				t.Fatalf("%s: %d %s", address, res.status, res.body)
			}
			page := res.json(t)
			items := page["items"].([]any)
			sizes = append(sizes, len(items))
			for _, it := range items {
				got = append(got, it.(map[string]any)["id"].(string))
			}
			if page["total"] != list.total {
				t.Errorf("%s: total %v, want %v", address, page["total"], list.total)
			}
			var more bool
			if next, more = page["nextCursor"].(string); !more || len(sizes) == 5 {
				break
			}
			cursor = next
		}
		if !slices.Equal(got, want) || !slices.Equal(sizes, []int{2, 2, 1}) {
			t.Errorf("%s: pages of %v links %v, want three pages of %v", list.address, sizes, got, want)
		}
	}
	if res := a.get("maint", ofFile+"&limit=2&cursor="+url.QueryEscape(cursor)); res.status != http.StatusBadRequest || !strings.Contains(res.text(), `"invalid_cursor"`) {
		t.Errorf("the repository's cursor on the file's list: %d %s, want 400 invalid_cursor", res.status, res.body)
	}
}

// generatedFilesLinkEnds: of two links to two files the publication port wrote (Q-STOR-182), the newer one's file is removed by the port:
// the link is revoked as file_deleted by the system, journaled, and stands behind the older, working one.
func generatedFilesLinkEnds(t *testing.T, a *replica, session []string) {
	ctx := context.Background()
	repo, err := a.reader.ByName(ctx, qname.Repo{Project: "it", Key: "generic-other"})
	if err != nil {
		t.Fatal(err)
	}
	publish := func(files []string, remove ...string) {
		t.Helper()
		var gen []items.GeneratedFile
		for _, p := range files {
			gen = append(gen, items.GeneratedFile{Path: repository.Cleaned{Path: p}, Body: strings.NewReader("index"), Size: 5, MediaType: "text/plain"})
		}
		var gone []repository.Cleaned
		for _, p := range remove {
			gone = append(gone, repository.Cleaned{Path: p})
		}
		if err := a.items.Publish(ctx, items.RepoOf(repo), gen, gone, nil); err != nil {
			t.Fatal(err)
		}
	}
	publish([]string{"index/kept", "index/old"})
	const links = "/api/v1/projects/it/repositories/generic-other/links"
	var ids []string
	for _, p := range []string{"index/kept", "index/old"} {
		res := a.do("maint", http.MethodPost, links+"?path="+p, nil, session...)
		if res.status != http.StatusCreated {
			t.Fatalf("a link to the generated %s: %d %s", p, res.status, res.body)
		}
		ids = append(ids, res.json(t)["id"].(string))
	}
	before := len(a.rec.ofType(audit.EventFileLinkRevoked))
	publish(nil, "index/old", "index/never")

	list := a.get("maint", links).json(t)["items"].([]any)
	at := func(id string) (int, map[string]any) {
		i := slices.IndexFunc(list, func(l any) bool { return l.(map[string]any)["id"] == id })
		if i < 0 {
			t.Fatalf("link %s is not listed: %v", id, list)
		}
		return i, list[i].(map[string]any)
	}
	kept, working := at(ids[0])
	gone, ended := at(ids[1])
	if working["state"] != "active" || ended["state"] != "fileDeleted" || ended["revokedAt"] == nil || gone < kept {
		t.Fatalf("the working link at %d: %v; the ended one at %d: %v, want it revoked and behind", kept, working, gone, ended)
	}
	revoked := a.rec.ofType(audit.EventFileLinkRevoked)[before:]
	if len(revoked) != 1 || revoked[0].Reason != filelinks.ReasonFileDeleted || revoked[0].Actor.Kind != "system" || len(revoked[0].Journal) == 0 {
		t.Fatalf("revocation events %+v", revoked)
	}
}
