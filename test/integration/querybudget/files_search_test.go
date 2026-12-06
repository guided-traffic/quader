//go:build integration

package querybudget

import (
	"crypto/md5"  //nolint:gosec // the digest a client asks by, not a protection
	"crypto/sha1" //nolint:gosec // the digest a client asks by, not a protection
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"net/http"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_API_028_AFileSearchCostsABoundedNumberOfStatements: a page of the file search runs no statement per match. With 10 and with
// 10,000 files that match, a search by name, by checksum and by path glob runs a bounded set of statements, and with 10,000 never
// more of any statement than with 10: a name reads its rungs one statement each until the page is full (all four with 10 matches,
// the first alone with 10,000), a checksum and a glob one statement. The rows are tiny and share one blob.
func TestR_API_028_AFileSearchCostsABoundedNumberOfStatements(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "querybudget"})
	st.Repository("generic-local", "local", "generic", `{}`)
	ada := st.User("ada", "budget-leads")
	st.Bind("admin", ada)
	tok := st.Token(ada, scope.Scope{Inherit: true, Admin: true})
	b := []byte("budget")
	s256, s512, s1, m5 := sha256.Sum256(b), sha512.Sum512(b), sha1.Sum(b), md5.Sum(b) //nolint:gosec // see the imports
	st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, $5)`, s256[:], s1[:], m5[:], s512[:], len(b))
	seed := func(from, to int) {
		st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, name_fold)
		         SELECT r.id, 'dist/budget-' || n || '.bin', 'dist', 'file', $3, 6, 'budget-' || n || '.bin'
		           FROM repositories r, generate_series($1::int, $2::int) n WHERE r.key = 'generic-local'`, from, to, s256[:])
	}
	seed(1, 10)
	rt := testenv.NewRequestTransactions()
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-files", Database: []postgres.Option{rt.Option()}})
	paths := map[string]string{
		"name":     "/api/v1/search/items?name=budget&limit=20",
		"checksum": "/api/v1/search/items?checksum=" + hex.EncodeToString(s256[:]) + "&limit=20",
		"glob":     "/api/v1/search/items?pathGlob=" + url.QueryEscape("dist/*.bin") + "&repository=it/generic-local&limit=20",
	}
	measure := func(t *testing.T, path string) (map[string]int, int) {
		t.Helper()
		if a := st.Do(r, "GET", path, tok, nil); a.Status != http.StatusOK {
			t.Fatalf("warm-up: %d %s", a.Status, a.Body)
		}
		var rounds []map[string]int
		for range 3 {
			rt.Count(true)
			a := st.Do(r, "GET", path, tok, nil)
			rt.Count(false)
			if a.Status != http.StatusOK {
				t.Fatalf("%d %s", a.Status, a.Body)
			}
			rounds = append(rounds, rt.Of(a.Header.Get("X-Request-Id")).Statements())
		}
		return leastOf(rounds)
	}
	few := map[string]map[string]int{}
	for what, path := range paths {
		few[what], _ = measure(t, path)
	}
	seed(11, 10_000)
	st.Exec(`ANALYZE items`)
	for what, path := range paths {
		many, total := measure(t, path)
		t.Logf("%s: 10 matches %s; 10,000 matches %d statements (%s)", what, describe(few[what]), total, describe(many))
		for name, n := range many {
			if n > few[what][name] {
				t.Errorf("R-API-028 %s: %s ran %d times with 10,000 matches and %d with 10", what, name, n, few[what][name])
			}
		}
		searches := many["SearchFilesByName"] + many["SearchFilesSimilar"] + many["SearchFilesByModified"]
		if searches < 1 || searches > 4 || many["FileSearchSettings"] != 1 {
			t.Errorf("R-API-028 %s: %d search statements and %d settings (%s)", what, searches, many["FileSearchSettings"], describe(many))
		}
	}
}
