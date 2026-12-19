//go:build integration

package huggingfacevirtual

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/hfstub"
)

// datasetCases are the dataset's subtests (formats/huggingface.md R-HF-046): they run in the installation of
// TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers after its model's, so they start no stack of their own and find the
// model acme/tiny and t/tiny-gguf in the local member. A dataset created and committed through the virtual repository lands in the
// deployment target beside the model of its ID, its url and commitUrl naming the virtual repository's dataset, and is read back through
// it from the local member; a dataset of the remote member's upstream is read through the same repository; the shadowing check of a
// dataset's first create asks the remote member for api/datasets/{id}: the stub's dataset t/tickets needs manage, while the dataset of
// the model t/tiny-gguf's ID, which the stub serves as no dataset, is created by a writer. Payloads of a few dozen bytes, under a
// second.
func datasetCases(t *testing.T, e *env) {
	const dataset = "datasets/acme/tiny"

	t.Run("R-HF-046 a dataset's commit through the virtual repository lands in the target and names the virtual repository", func(t *testing.T) {
		e := e.at(t)
		a := e.do(http.MethodPost, e.alice, "api/repos/create", map[string]any{"name": "tiny", "organization": "acme", "type": "dataset"})
		if a.Status != http.StatusOK || !strings.HasSuffix(string(a.Body), base(models)+dataset+`"}`) {
			t.Fatalf("create_repo of the dataset through the virtual repository: %d %s", a.Status, a.Body)
		}
		body := `{"key":"header","value":{"summary":"Add rows","description":""}}` + "\n" +
			`{"key":"file","value":{"path":"rows.csv","content":"` + base64.StdEncoding.EncodeToString([]byte("a,b\n1,2\n")) + `","encoding":"base64"}}` + "\n"
		a = e.do(http.MethodPost, e.alice, "api/"+dataset+"/commit/main", []byte(body))
		var c struct{ CommitOID, CommitURL string }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &c) != nil || !strings.HasSuffix(c.CommitURL, base(models)+dataset+"/commit/"+c.CommitOID) {
			t.Fatalf("the dataset's commit through the virtual repository: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM huggingface_commits c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.package = $2 AND c.commit_id = $3`,
			local, dataset, c.CommitOID); n != 1 {
			t.Fatalf("the dataset's commit is %d times in the deployment target", n)
		}
		a = e.do(http.MethodGet, e.alice, dataset+"/resolve/main/rows.csv", nil)
		if a.Status != http.StatusOK || string(a.Body) != "a,b\n1,2\n" || a.Header.Get("X-Repo-Commit") != c.CommitOID || a.Header.Get("Quader-Resolved-From") != local {
			t.Fatalf("the dataset's file through the virtual repository: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
		if a := e.do(http.MethodGet, e.alice, "acme/tiny/resolve/main/rows.csv", nil); a.Status != http.StatusNotFound {
			t.Errorf("the dataset's file at the model of its ID: %d %s, want 404", a.Status, a.Body)
		}
	})

	t.Run("R-HF-046 a dataset of the remote member's upstream is read through the virtual repository", func(t *testing.T) {
		e := e.at(t)
		want, err := e.stub.Commit(hfstub.DatasetTickets, hfstub.DefaultBranch)
		if err != nil {
			t.Fatal(err)
		}
		a := e.do(http.MethodGet, e.alice, "api/"+hfstub.DatasetTickets, nil)
		var info struct{ SHA string }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &info) != nil || info.SHA != want.SHA || a.Header.Get("Quader-Resolved-From") != hub {
			t.Fatalf("the remote dataset's info: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
		var card []byte
		for _, f := range want.Files {
			if f.Path == "README.md" {
				card = f.Body
			}
		}
		a = e.do(http.MethodGet, e.alice, hfstub.DatasetTickets+"/resolve/main/README.md", nil)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, card) || a.Header.Get("Quader-Resolved-From") != hub {
			t.Fatalf("the remote dataset's card: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
	})

	t.Run("R-REPO-048 the first create of a dataset is checked against the remote's datasets", func(t *testing.T) {
		e := e.at(t)
		served := map[string]any{"name": "tickets", "organization": "t", "type": "dataset"}
		a := e.do(http.MethodPost, e.alice, "api/repos/create", served)
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "manage") {
			t.Fatalf("a writer's create of a served dataset: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM huggingface_commits WHERE package = $1`, hfstub.DatasetTickets); n != 0 {
			t.Fatalf("the refused create stored %d commits", n)
		}
		if a := e.do(http.MethodPost, e.maria, "api/repos/create", served); a.Status != http.StatusOK {
			t.Fatalf("a manager's create of a served dataset: %d %s", a.Status, a.Body)
		}
		details := e.st.Text(`SELECT COALESCE(string_agg(details::text, ' '), '') FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND repository = $1`,
			project+"/"+local)
		if !strings.Contains(details, hfstub.DatasetTickets) {
			t.Errorf("repository.remote_package_shadowed of hf-local names no %s: %q", hfstub.DatasetTickets, details)
		}
		if a := e.do(http.MethodPost, e.alice, "api/repos/create", map[string]any{"name": "tiny-gguf", "organization": "t", "type": "dataset"}); a.Status != http.StatusOK {
			t.Errorf("a writer's create of the dataset of a served model's ID: %d %s", a.Status, a.Body)
		}
	})
}
