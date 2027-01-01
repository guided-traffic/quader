//go:build integration

package querybudget

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// copyPerFile is the most statements one more file of a folder adds to its copy: the unit's savepoint and its release, the file's row,
// and what the hooks of a commit ask of the new item (R-STOR-019).
const copyPerFile = 7

// TestR_STOR_019_AFileMoreCostsAFolderCopyFewStatements: what does not differ from file to file is asked once per transaction, so a copy of
// a folder of 25 files runs at most seven statements more per file than one of 5: the gates' reads, the sources' locks, the target's
// folders and the audit's rows do not grow with the files. Data: thirty files of a byte, one web replica, two requests; about 4 s, most of
// it the replica's start.
func TestR_STOR_019_AFileMoreCostsAFolderCopyFewStatements(t *testing.T) {
	const few, many = 5, 25
	st := testenv.NewStack(t, testenv.StackOptions{Name: "querybudget"})
	st.Repository("gen-staging", "local", "generic", `{}`)
	st.Repository("gen-release", "local", "generic", `{}`)
	ops := st.User("ops")
	st.Policy("copiers", []string{"read", "deploy"}, []string{"gen-staging", "gen-release"}, ops)
	tok := st.Token(ops, scope.Default())
	rt := testenv.NewRequestTransactions()
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web", Database: []postgres.Option{rt.Option()}})
	for _, n := range []int{few, many} {
		for i := range n {
			path := fmt.Sprintf("/files/it/gen-staging/dist/of-%d/%02d.bin", n, i)
			if a := st.Do(r, http.MethodPut, path, tok, []byte{byte('a' + i)}); a.Status != http.StatusCreated {
				t.Fatalf("PUT %s: %d %s", path, a.Status, a.Body)
			}
		}
	}
	// copied runs the copy of the folder of n files and returns its statements by name and their number.
	copied := func(n int) (map[string]int, int) {
		t.Helper()
		from := fmt.Sprintf("dist/of-%d", n)
		rt.Count(true)
		defer rt.Count(false)
		a := st.Do(r, http.MethodPost, "/api/v1/content/copy", tok, map[string]any{
			"source": map[string]string{"repository": "it/gen-staging", "path": from},
			"target": map[string]string{"repository": "it/gen-release", "path": from},
		})
		var out struct{ Files int }
		if err := json.Unmarshal(a.Body, &out); err != nil || a.Status != http.StatusOK || out.Files != n {
			t.Fatalf("the copy of %d files: %d %s", n, a.Status, a.Body)
		}
		ran := rt.Of(a.Header.Get("X-Request-Id")).Statements()
		total := 0
		for _, c := range ran {
			total += c
		}
		return ran, total
	}
	small, smallTotal := copied(few)
	large, largeTotal := copied(many)
	t.Logf("%d files: %d statements (%s)", few, smallTotal, describe(small))
	t.Logf("%d files: %d statements (%s)", many, largeTotal, describe(large))
	if grown := largeTotal - smallTotal; grown > copyPerFile*(many-few) {
		t.Errorf("%d files more cost the copy %d statements, want at most %d a file", many-few, grown, copyPerFile)
	}
}
