package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// putRoleSpecs replaces what is kept of the argument specs of a version's roles beside their entries (R-ANS-052, the table
// ansible_role_specs): those of an archive a remote cached, and in both classes the codes of those that could not be read. The reads of the
// documentation join them to the roles' entries (queries/ansible_docs.sql).
func putRoleSpecs(ctx context.Context, qs *q.Queries, repoID int64, name, version string, list []rows.RoleSpecs) error {
	if err := qs.AnsibleRoleSpecsDelete(ctx, q.AnsibleRoleSpecsDeleteParams{RepoID: repoID, Name: name, Version: version}); err != nil {
		return err
	}
	for _, r := range list {
		if err := qs.AnsibleRoleSpecsInsert(ctx, q.AnsibleRoleSpecsInsertParams{
			RepoID: repoID, Name: name, Version: version, Role: r.Name, ShortDescription: r.Short, Doc: string(r.Doc),
			SearchText: textfold.WordText(r.SearchText), Refused: r.Refused,
		}); err != nil {
			return err
		}
	}
	return nil
}
