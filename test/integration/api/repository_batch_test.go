//go:build integration

package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_API_023_RepositoryBatchOperationsOnTheWire is the wire form of the batch operations (R-REPO-014, R-API-023) on a replica
// of the role api, every answer validated against the document: a refused document of batch-create is named by a pointer into it,
// an entry of batch-update without ifMatch answers 428 naming its index, batch-get lists a key the caller may not see under missing,
// and batch-delete answers one result per key. The transaction, the order of the creates and the limit are the repository area's
// (TestR_REPO_014_BatchOperations). Rows only, no payloads.
func TestR_API_023_RepositoryBatchOperationsOnTheWire(t *testing.T) {
	e := newEnv(t, false)
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "batch", Role: "api"})
	const base = "/api/v1/projects/it/repositories/"
	local := func(key string, extra ...string) map[string]any {
		d := map[string]any{"key": key, "class": "local", "format": "generic"}
		if len(extra) == 2 {
			d[extra[0]] = []string{extra[1]}
		}
		return d
	}
	pointers := func(a testenv.Answer) []string {
		var out []string
		errors, _ := a.JSON(t)["errors"].([]any)
		for _, f := range errors {
			p, _ := f.(map[string]any)["pointer"].(string)
			out = append(out, p)
		}
		return out
	}

	refused := e.stack.Do(r, http.MethodPost, base+"batch-create", e.admin.token,
		map[string]any{"repositories": []any{local("bt-a"), local("bt-b"), local("bt-c", "includePatterns", "a//b")}})
	if ps := pointers(refused); refused.Status != http.StatusUnprocessableEntity || len(ps) == 0 || !strings.HasPrefix(ps[0], "/repositories/2/") {
		t.Fatalf("batch-create with an invalid third document: %d %s", refused.Status, refused.Body)
	}
	created := e.stack.Do(r, http.MethodPost, base+"batch-create", e.admin.token,
		map[string]any{"repositories": []any{local("bt-a"), local("bt-b")}}, "Idempotency-Key", "bt-create")
	if created.Status != http.StatusCreated {
		t.Fatalf("batch-create: %d %s", created.Status, created.Body)
	}

	update := e.stack.Do(r, http.MethodPost, base+"batch-update", e.admin.token, map[string]any{"updates": []any{
		map[string]any{"key": "bt-a", "ifMatch": "1", "patch": map[string]any{"description": "one"}},
		map[string]any{"key": "bt-b", "patch": map[string]any{"description": "two"}},
	}})
	if ps := pointers(update); update.Status != http.StatusPreconditionRequired || !slices.Equal(ps, []string{"/updates/1/ifMatch"}) {
		t.Fatalf("batch-update without the second ifMatch: %d %s", update.Status, update.Body)
	}

	read := e.stack.Do(r, http.MethodPost, base+"batch-get", e.admin.token, map[string]any{"keys": []string{"bt-a", "bt-gone"}})
	body := read.JSON(t)
	repos, _ := body["repositories"].(map[string]any)
	versions, _ := body["configVersions"].(map[string]any)
	if _, ok := repos["bt-a"]; read.Status != http.StatusOK || !ok || versions["bt-a"] != float64(1) || !slices.Equal(body["missing"].([]any), []any{"bt-gone"}) {
		t.Fatalf("batch-get: %d %s", read.Status, read.Body)
	}
	unseen := e.stack.Do(r, http.MethodPost, base+"batch-get", e.alice.token, map[string]any{"keys": []string{"bt-a"}})
	if body := unseen.JSON(t); unseen.Status != http.StatusOK || !slices.Equal(body["missing"].([]any), []any{"bt-a"}) {
		t.Fatalf("batch-get of a key the caller may not see: %d %s", unseen.Status, unseen.Body)
	}

	deleted := e.stack.Do(r, http.MethodPost, base+"batch-delete", e.admin.token, map[string]any{"keys": []string{"bt-a", "bt-gone"}})
	results, _ := deleted.JSON(t)["results"].([]any)
	if deleted.Status != http.StatusAccepted || len(results) != 2 {
		t.Fatalf("batch-delete: %d %s", deleted.Status, deleted.Body)
	}
	first, second := results[0].(map[string]any), results[1].(map[string]any)
	problem, _ := second["problem"].(map[string]any)
	if first["status"] != float64(202) || first["job"] == nil || second["status"] != float64(404) || problem["code"] != "repository_not_found" {
		t.Fatalf("batch-delete results: %s", deleted.Body)
	}
}
