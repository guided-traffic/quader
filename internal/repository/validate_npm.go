package repository

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// npm.externalDependencies of a virtual npm repository names generic remote repositories of its project by key (formats/npm.md
// R-NPM-034, Q-NPM-111). A write is refused when a key names no such remote, as a missing outbound proxy or client certificate is
// (422 unknown_reference, Q-NPM-112): a mistyped key would otherwise rewrite nothing and say nothing. A remote deleted or changed
// after the write is the format's to skip when it serves a document.

const npmFormat = "npm"

// checkNPMExternal reads the repositories npm.externalDependencies of a virtual npm document names, in the write's transaction, and
// refuses every key that names no generic remote of the project that is not being deleted. Every key is checked on every write,
// one the stored document listed already included (Q-NPM-121).
func (s *Service) checkNPMExternal(ctx context.Context, qs *q.Queries, v *validation, project string, d *Document) error {
	keys := npmExternalKeys(d)
	if len(keys) == 0 {
		return nil
	}
	rows, err := qs.RepositoriesOfProjectByKeys(ctx, q.RepositoriesOfProjectByKeysParams{Project: project, Keys: keys})
	if err != nil {
		return err
	}
	npmExternalVerdicts(v, s.cat, keys, rows)
	return nil
}

// npmExternalKeys is npm.externalDependencies of a virtual npm document, nil for any other document and for a member the schema
// refused, which its validation has reported.
func npmExternalKeys(d *Document) []string {
	if d.Format != npmFormat || d.Class != Virtual || len(d.NPM) == 0 {
		return nil
	}
	var member struct {
		ExternalDependencies []string `json:"externalDependencies"`
	}
	if json.Unmarshal(d.NPM, &member) != nil {
		return nil
	}
	return member.ExternalDependencies
}

// npmExternalVerdicts adds a violation at /npm/externalDependencies/<i> for every key of keys that rows, the repositories of the
// project under those keys, do not hold as a remote of a format served at /files/ (generic) that is not being deleted.
func npmExternalVerdicts(v *validation, cat *catalog.Registry, keys []string, rows []q.RepositoriesOfProjectByKeysRow) {
	byKey := make(map[string]q.RepositoriesOfProjectByKeysRow, len(rows))
	for _, r := range rows {
		byKey[r.Key] = r
	}
	for i, k := range keys {
		ptr := "/npm/externalDependencies/" + strconv.Itoa(i)
		r, found := byKey[k]
		info, known := cat.Lookup(r.Format)
		switch {
		case !found:
			v.add(ptr, errs.ReasonUnknown, "the project has no repository with the key "+quoteName(k))
		case Lifecycle(r.Lifecycle) == Deleting:
			v.add(ptr, errs.ReasonUnknown, "the repository "+quoteName(k)+" is being deleted")
		case Class(r.Class) != Remote || !known || !info.ServedAtFiles():
			v.add(ptr, errs.ReasonOtherFormat, "the repository "+quoteName(k)+" is a "+r.Format+" "+r.Class+
				" repository; an external dependency is served by a generic remote repository")
		}
	}
}
