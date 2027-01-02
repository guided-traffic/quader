//go:build integration

package ansiblevirtual

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_ANS_041_AMemberWhoseWikiTheCallerMayNotReadIsSkippedForTheDocumentation: the documentation through a virtual repository needs
// the wiki of the virtual repository and that of the member it is read from (Q-AUTHZ-473, R-ANS-037, R-ANS-041, R-AUTHZ-034).
// A caller who reads the artifacts of every repository through their internal level, and not the wiki of the local member, gets the documentation of the remote member through the virtual repository, the local
// member's own route answers as a version without documentation, and its version document is served as before. A reader with a grant
// gets the local member's documentation. The changelog of the page follows the same rule (R-ANS-053, Q-UI-51480): it is the documentation's
// repository's, else another's the caller may read, and never one of a repository whose wiki the caller may not read.
func TestR_ANS_041_AMemberWhoseWikiTheCallerMayNotReadIsSkippedForTheDocumentation(t *testing.T) {
	e := newEnv(t, options{levels: map[string][2]string{
		rLocal: {"internal", "private"}, rGalaxy: {"internal", "internal"}, rVirtual: {"internal", "internal"},
	}})
	s := spec("acme", "tools", "1.0.0")
	s.Files["plugins/modules/local_only.py"] = "DOCUMENTATION = '''\nshort_description: only in the local member\n'''\n"
	s.Files["CHANGELOG.md"] = "# Changes\n\n- kept by the local member\n"
	if a, _ := e.publish(rLocal, e.writer, s); a.Status != http.StatusAccepted {
		t.Fatalf("publish: %d %s", a.Status, a.Body)
	}
	outsider := e.st.Token(e.st.User("outsider"), scope.Default())
	// The remote member's documentation is filled by a reader with a grant, so the outsider's read needs no fill of a cache.
	if a := e.get(rGalaxy, docsPathOf("acme", "tools", "1.0.0"), e.reader); a.Status != http.StatusOK {
		t.Fatalf("the remote member's documentation: %d %s", a.Status, a.Body)
	}

	if a := e.get(rVirtual, docsPathOf("acme", "tools", "1.0.0"), e.reader); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"content_name":"local_only"`) {
		t.Errorf("a reader with a grant through the virtual repository: %d %s", a.Status, a.Body)
	}
	a := e.get(rVirtual, docsPathOf("acme", "tools", "1.0.0"), outsider)
	if a.Status != http.StatusOK || strings.Contains(string(a.Body), "local_only") || !strings.Contains(string(a.Body), `"content_name":"ping_host"`) {
		t.Errorf("the outsider through the virtual repository gets the remote member's documentation: %d %s", a.Status, a.Body)
	}
	if a := e.get(rLocal, docsPathOf("acme", "tools", "1.0.0"), outsider); a.Status != http.StatusNotFound || strings.Contains(string(a.Body), "local_only") {
		t.Errorf("the outsider at the local member's route: %d %s", a.Status, a.Body)
	}
	if a := e.get(rLocal, "v3/collections/acme/tools/versions/1.0.0/", outsider); a.Status != http.StatusOK {
		t.Errorf("the outsider reads the local member's version document: %d %s", a.Status, a.Body)
	}

	// The remote member holds the version too, and its archive has no changelog.
	if a := e.get(rGalaxy, "v3/artifacts/collections/acme-tools-1.0.0.tar.gz", e.reader); a.Status != http.StatusOK {
		t.Fatalf("the remote member's archive: %d %s", a.Status, a.Body)
	}
	page := "/api/v1/packages/" + view.ID("ansible", "acme.tools") + "/versions/1.0.0"
	// changelog is what the page of the version tells a caller: the announcement, the repository the tree names and the changelog's HTML.
	changelog := func(token string) (announced any, repository, html string) {
		t.Helper()
		md, _ := e.st.Do(e.rep, http.MethodGet, page, token, nil).JSON(t)["metadata"].(map[string]any)
		docs, _ := md["docs"].(map[string]any)
		head, _ := e.st.Do(e.rep, http.MethodGet, page+"/docs", token, nil).JSON(t)["changelog"].(map[string]any)
		repository, _ = head["repository"].(string)
		if a := e.st.Do(e.rep, http.MethodGet, page+"/docs/files/changelog", token, nil); a.Status == http.StatusOK {
			html, _ = a.JSON(t)["html"].(string)
		} else if a.Status != http.StatusNotFound {
			t.Errorf("the changelog: %d %s", a.Status, a.Body)
		}
		return docs["changelog"], repository, html
	}
	if says, repo, html := changelog(e.reader); says != true || repo != testenv.DefaultProject+"/"+rLocal || !strings.Contains(html, "kept by the local member") {
		t.Errorf("a reader with a grant: %v, %q, %q", says, repo, html)
	}
	if says, repo, html := changelog(outsider); says != false || repo != "" || html != "" {
		t.Errorf("the outsider is told of a changelog of a wiki they may not read: %v, %q, %q", says, repo, html)
	}
	// Now the remote member keeps the version's only changelog, and the documentation is the local member's.
	e.st.Exec(`DELETE FROM ansible_changelogs c USING repositories r WHERE r.id = c.repo_id AND r.key = $1`, rLocal)
	if n := e.st.Number(`WITH u AS (UPDATE ansible_changelogs c SET format = 'markdown', source = 'CHANGELOG.md', body = '- kept by the remote member'
		FROM repositories r WHERE r.id = c.repo_id AND r.key = $1 AND c.name = 'acme.tools' AND c.version = '1.0.0' RETURNING 1) SELECT count(*) FROM u`, rGalaxy); n != 1 {
		t.Fatalf("%d rows of the remote member's archive, want 1", n)
	}
	for who, token := range map[string]string{"a reader with a grant": e.reader, "the outsider": outsider} {
		if says, repo, html := changelog(token); says != true || repo != testenv.DefaultProject+"/"+rGalaxy || !strings.Contains(html, "kept by the remote member") {
			t.Errorf("%s, the remote member keeps the changelog: %v, %q, %q", who, says, repo, html)
		}
	}
	// Who names a repository is never shown another's changelog.
	if a := e.st.Do(e.rep, http.MethodGet, page+"/docs/files/changelog?repository="+testenv.DefaultProject+"/"+rLocal, e.reader, nil); a.Status != http.StatusNotFound {
		t.Errorf("the local member's changelog by its name: %d %s", a.Status, a.Body)
	}
}
