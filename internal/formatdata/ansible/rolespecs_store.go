package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// putRoleSpecs replaces the argument specs of the roles of a version a remote cached (R-ANS-052, the table ansible_role_specs). The reads of
// the documentation join them to the roles' entries (queries/ansible_docs.sql).
func putRoleSpecs(ctx context.Context, qs *q.Queries, repoID int64, name, version string, list []rows.RoleSpecs) error {
	if err := qs.AnsibleRoleSpecsDelete(ctx, q.AnsibleRoleSpecsDeleteParams{RepoID: repoID, Name: name, Version: version}); err != nil {
		return err
	}
	for _, r := range list {
		if err := qs.AnsibleRoleSpecsInsert(ctx, q.AnsibleRoleSpecsInsertParams{
			RepoID: repoID, Name: name, Version: version, Role: r.Name, ShortDescription: r.Short, Doc: r.Doc,
			SearchText: textfold.WordText(r.SearchText),
		}); err != nil {
			return err
		}
	}
	return nil
}
