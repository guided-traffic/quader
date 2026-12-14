package terraform

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/hashicorp/go-version"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// interfaceJSON is the stored form of a directory's interface (Q-TF-90): nil for none, so that the column is NULL.
func interfaceJSON(i *rows.Interface) ([]byte, error) {
	if i == nil {
		return nil, nil
	}
	return json.Marshal(i)
}

// interfaceOf reads a stored interface; nil for NULL and for a value that does not parse, which the next store writes again.
func interfaceOf(raw []byte) *rows.Interface {
	if len(raw) == 0 {
		return nil
	}
	var i rows.Interface
	if json.Unmarshal(raw, &i) != nil {
		return nil
	}
	return &i
}

// Runtimes reads the runtimes a module version declares (R-VULN-038, Q-TF-16): the required_version of its root's terraform blocks,
// joined as Terraform reads several, as a declaration of Terraform and of OpenTofu, which both check it against their own version. None
// declares none, and neither does a constraint go-version, the clients' own reader, does not read.
func Runtimes(requiredVersions []string) []runtimes.Need {
	declared := strings.TrimSpace(strings.Join(requiredVersions, ", "))
	if declared == "" {
		return nil
	}
	if _, err := version.NewConstraint(declared); err != nil {
		return nil
	}
	return []runtimes.Need{{Product: runtimeeol.ProductTerraform, Declared: declared}, {Product: runtimeeol.ProductOpenTofu, Declared: declared}}
}

// putRuntimes writes the runtimes of a module version for its generic version, in the transaction of qs; a version whose generic row is
// not there yet (a reindex ahead of it) is left to the task describe.
func putRuntimes(ctx context.Context, qs *q.Queries, v rows.Version) error {
	if v.Kind != rows.KindModule {
		return nil
	}
	id, err := qs.TerraformVersionID(ctx, q.TerraformVersionIDParams{RepoID: v.RepoID, Name: v.Name, Version: v.Version})
	if postgres.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var required []string
	if v.Interface != nil {
		required = v.Interface.RequiredVersions
	}
	return runtimes.Put(ctx, qs, id, Runtimes(required))
}

// RuntimeSource reads the runtimes of module versions from their stored interface, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	rs, err := qs.TerraformRequiredVersions(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(rs))
	for _, r := range rs {
		out[r.VersionID] = Runtimes(r.RequiredVersions)
	}
	return out, nil
}
