package v1

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// readsOnly admits the action form on the repositories it names and refuses every other coordinate, as the decision point refuses a
// caller that reads a virtual repository (a grant on it, or its level) and not its deployment target.
type readsOnly struct {
	allowAll
	readable map[qname.Repo]bool
}

func (a readsOnly) RequireAction(_ context.Context, c authz.Coordinate) error {
	if a.readable[c.Repository] {
		return nil
	}
	return errs.E(errs.NotFound, errs.CodeNotFound, "The repository does not exist.")
}

// readsKeys is the decision point's question of which repositories the caller reads: the keys it names.
type readsKeys struct {
	authz.Decider
	readable map[qname.Repo]bool
}

func (readsKeys) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (d readsKeys) ReadableOn(_ context.Context, _ *authz.Index, _ authz.Subject, keys []qname.Repo) ([]qname.Repo, error) {
	var out []qname.Repo
	for _, k := range keys {
		if d.readable[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

// tasksOf serves the import tasks of one repository by its ID and records which repository was asked.
type tasksOf struct {
	AnsibleStore
	repoID int64
	asked  *[]int64
}

func (f tasksOf) Tasks(_ context.Context, repoID int64, _ rows.TaskFilter, _ string, _ int) ([]rows.Task, error) {
	*f.asked = append(*f.asked, repoID)
	if repoID != f.repoID {
		return nil, nil
	}
	return []rows.Task{{
		ID: "6f1c2b9e-0d4a-4c1e-9a77-2f3e8c1d5b10", State: rows.TaskFailed, Namespace: "acme", Name: "internal_secrets", Version: "0.1.0",
		CreatedAt: time.Unix(1_800_000_000, 0).UTC(), FinishedAt: time.Unix(1_800_000_000, 0).UTC(), CreatedBy: "carol",
		ErrorCode: "invalid_archive", ErrorDescription: "MANIFEST.json names acme.internal_secrets",
	}}, nil
}

// TestR_ANS_009_TheImportTasksOfADeploymentTargetNeedReadOnTheTarget: a virtual repository lists its deployment target's import tasks
// (collection names and versions, failed ones included, the failure texts and who uploaded) only to a caller who may read the target;
// a caller who reads the virtual repository (a grant on it, or its level internal or public) and not the target gets an empty list,
// and the target's tasks are not read for it. Unit, microseconds.
func TestR_ANS_009_TheImportTasksOfADeploymentTargetNeedReadOnTheTarget(t *testing.T) {
	galaxy := func(id, key string, class repository.Class) repository.Repository {
		return repository.Repository{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: "ansible", Lifecycle: repository.Active}
	}
	target := galaxy("11", "ans-team", repository.Local)
	front := repository.Assemble(galaxy("12", "ans-all", repository.Virtual), []repository.Repository{target}, &target, 0)
	list := func(readable ...qname.Repo) (int, []map[string]any, []int64) {
		t.Helper()
		reads := map[qname.Repo]bool{}
		for _, k := range readable {
			reads[k] = true
		}
		var asked []int64
		s := newSetup(t, func(o *Options) {
			o.Access = readsOnly{readable: reads}
			o.Repositories.Reader = fakeReader{map[string]repository.Repository{"ans-team": target, "ans-all": front}}
			o.Repositories.Authz = readsKeys{readable: reads}
			o.Ansible = tasksOf{repoID: target.NumericID(), asked: &asked}
			o.API.Config = apiCfg()
		}, authed)
		w := s.get("/api/v1/projects/it/repositories/ans-all/ansible/imports")
		var page struct {
			Items []map[string]any `json:"items"`
		}
		if w.Code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatalf("%v: %s", err, w.Body.String())
			}
		}
		return w.Code, page.Items, asked
	}

	code, items, asked := list(front.Name)
	if code != 200 || len(items) != 0 || len(asked) != 0 {
		t.Fatalf("R-ANS-009 a caller that reads the virtual repository and not its deployment target: %d, %d tasks, repositories asked %v; "+
			"want 200, an empty list and no read of the target's tasks", code, len(items), asked)
	}
	code, items, _ = list(front.Name, target.Name)
	if code != 200 || len(items) != 1 || items[0]["name"] != "internal_secrets" {
		t.Fatalf("R-ANS-009 a caller that reads both lists the target's tasks through the virtual repository: %d %v", code, items)
	}
}
