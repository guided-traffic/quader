package ci

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reads of the mappings: the lists in evaluation order, one mapping, the project's forms and the mapping
// set a replica evaluates (R-CI-009, R-CI-019, Q-CI-26).

func mappingNotFound(issuer, name string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The CI mapping %q of the issuer %q does not exist.", name, issuer))
}

func projectNotFound(key string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The project %q does not exist or is not visible to the caller.", key))
}

// lockProject takes the row of the project key, before the issuer's, and answers its id; 404 for one that does not exist.
func lockProject(ctx context.Context, qs *q.Queries, key string) (string, error) {
	ids, err := postgres.TakeRows(ctx, postgres.ProjectWait(key), func() ([]string, error) { return qs.CiProjectLock(ctx, key) })
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", projectNotFound(key)
	}
	return ids[0], nil
}

// readMappings converts rows and fills each mapping's policies from the principal lists of the policies
// (R-CI-013) and the names of its groups and service accounts from their IDs, in the order of the rows. A group or an
// account that no longer exists drops out of the mapping's list (R-CI-013, R-AUTHZ-002, Q-CI-101).
func readMappings(ctx context.Context, qs *q.Queries, rows []q.CiMappingListRow) ([]Mapping, error) {
	out := make([]Mapping, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		m, err := toMapping(r)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
		ids = append(ids, r.PrincipalID)
	}
	if len(out) == 0 {
		return out, nil
	}
	if err := markSuspended(ctx, qs, out); err != nil {
		return nil, err
	}
	binds, err := qs.CiMappingPolicyBindings(ctx, ids)
	if err != nil {
		return nil, err
	}
	byPrincipal := map[string][]q.CiMappingPolicyBindingsRow{}
	for _, b := range binds {
		byPrincipal[b.PrincipalID] = append(byPrincipal[b.PrincipalID], b)
	}
	for i := range out {
		var names []string
		for _, b := range byPrincipal[out[i].PrincipalID] {
			for _, a := range b.Actions {
				out[i].policyActions = append(out[i].policyActions, claims.Action(a))
			}
			// A project's mapping shows the project's own policies only: it manages no other (Q-CI-26).
			if out[i].Project == "" {
				names = append(names, b.Policy)
			} else if b.Project == out[i].Project {
				names = append(names, strings.TrimPrefix(b.Policy, out[i].Project+"/"))
			}
		}
		sort.Strings(names)
		out[i].Grants.Policies = names
	}
	if err := fillGroupNames(ctx, qs, out); err != nil {
		return nil, err
	}
	return out, fillServiceAccountNames(ctx, qs, out)
}

// fillUnconfirmed sets the note of R-CI-032 on mappings read for the management API: the case of the mapping's issuer
// when the mapping writes inline, through its policies or through its groups. It reads the issuers once each and the
// groups' actions only of a mapping on an issuer without a protection claim that lists groups.
func fillUnconfirmed(ctx context.Context, qs *q.Queries, ms []Mapping) error {
	issuers := map[string]Issuer{}
	for i := range ms {
		is, ok := issuers[ms[i].IssuerID]
		if !ok {
			found, exists, err := loadByID(ctx, qs, ms[i].IssuerID)
			if err != nil {
				return err
			}
			if !exists {
				continue
			}
			is, issuers[ms[i].IssuerID] = found, found
		}
		facts := is.FactsOf(ms[i])
		if facts.Roles.Unconfirmed() == claims.Confirmed {
			continue
		}
		actions := ms[i].policyActions
		if len(ms[i].GroupIDs) > 0 {
			acts, err := qs.CiGroupActions(ctx, ms[i].GroupIDs)
			if err != nil {
				return err
			}
			for _, a := range acts {
				actions = append(actions, claims.Action(a))
			}
		}
		ms[i].Unconfirmed = claims.Unconfirmed(facts, claims.SaveInput{Match: ms[i].Match, Grants: ms[i].Grants, PolicyActions: actions})
	}
	return nil
}

// markSuspended sets Suspended on the project-tier mappings whose issuer is not available to projects (R-CI-035), with one
// query, and only when the rows hold a project's mapping.
func markSuspended(ctx context.Context, qs *q.Queries, ms []Mapping) error {
	var issuers []string
	for _, m := range ms {
		if m.Project != "" {
			issuers = append(issuers, m.IssuerID)
		}
	}
	if len(issuers) == 0 {
		return nil
	}
	off, err := qs.CiIssuersNotAvailable(ctx, issuers)
	if err != nil {
		return err
	}
	for i := range ms {
		ms[i].Suspended = ms[i].Project != "" && slices.Contains(off, ms[i].IssuerID)
	}
	return nil
}

// fillGroupNames sets Grants.Groups to the names of the groups of GroupIDs that exist and drops the others from
// GroupIDs, keeping the stored order.
func fillGroupNames(ctx context.Context, qs *q.Queries, ms []Mapping) error {
	var ids []string
	for _, m := range ms {
		ids = append(ids, m.GroupIDs...)
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := qs.CiGroupsByID(ctx, ids)
	if err != nil {
		return err
	}
	byID := make(map[string]string, len(rows))
	for _, r := range rows {
		byID[r.ID] = r.Name
	}
	for i := range ms {
		var kept, names []string
		for _, id := range ms[i].GroupIDs {
			if name, ok := byID[id]; ok {
				kept, names = append(kept, id), append(names, name)
			}
		}
		ms[i].GroupIDs, ms[i].Grants.Groups = kept, names
	}
	return nil
}

// fillServiceAccountNames sets Grants.ServiceAccounts to the names of the service accounts of ServiceAccountIDs that exist
// and drops the others from ServiceAccountIDs, keeping the stored order (R-CI-024, Q-CI-101), as fillGroupNames does for
// the groups. No query when no mapping names an account.
func fillServiceAccountNames(ctx context.Context, qs *q.Queries, ms []Mapping) error {
	var ids []string
	for _, m := range ms {
		ids = append(ids, m.ServiceAccountIDs...)
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := qs.CiServiceAccountsByID(ctx, ids)
	if err != nil {
		return err
	}
	byID := make(map[string]string, len(rows))
	for _, r := range rows {
		byID[r.ID] = r.Name
	}
	for i := range ms {
		var kept, names []string
		for _, id := range ms[i].ServiceAccountIDs {
			if name, ok := byID[id]; ok {
				kept, names = append(kept, id), append(names, name)
			}
		}
		ms[i].ServiceAccountIDs, ms[i].Grants.ServiceAccounts = kept, names
	}
	return nil
}

func listRows[R ~struct {
	ID, IssuerID, Issuer, PrincipalID, Tier, ProjectID, DelegationID, Name string
	Priority                                                               int32
	Enabled                                                                bool
	Match, Grants                                                          json.RawMessage
	MaxTtlSecs                                                             int64
	Options, Labels                                                        json.RawMessage
	Description                                                            string
	Version, GrantVersion                                                  int64
	CreatedBy                                                              string
	CreatedUs, UpdatedUs                                                   int64
},
](rows []R) []q.CiMappingListRow {
	out := make([]q.CiMappingListRow, len(rows))
	for i, r := range rows {
		out[i] = q.CiMappingListRow(r)
	}
	return out
}

// issuerID reads the ID of an issuer by name inside a read; ok is false when there is none.
func issuerIDByName(ctx context.Context, qs *q.Queries, name string) (string, bool, error) {
	rows, err := qs.CiIssuerAudiences(ctx, name)
	if err != nil || len(rows) == 0 {
		return "", false, err
	}
	return rows[0].ID, true, nil
}

// List returns the issuer's mappings in evaluation order (tier, priority).
func (s *MappingService) List(ctx context.Context, issuer string) ([]Mapping, error) {
	var out []Mapping
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		if _, ok, err := issuerIDByName(ctx, qs, issuer); err != nil || !ok {
			if err == nil {
				err = notFound(issuer)
			}
			return err
		}
		rows, err := qs.CiMappingList(ctx, issuer)
		if err != nil {
			return err
		}
		if out, err = readMappings(ctx, qs, listRows(rows)); err != nil {
			return err
		}
		return fillUnconfirmed(ctx, qs, out)
	})
	return out, err
}

// Get returns one mapping of the issuer's system tier.
func (s *MappingService) Get(ctx context.Context, issuer, name string) (Mapping, error) {
	return s.get(ctx, issuer, TierSystem, name)
}

// get reads the mapping name of the tier of the issuer; in a project's tier a provisioning choice is not found (getAt).
func (s *MappingService) get(ctx context.Context, issuer, tier, name string) (Mapping, error) {
	return s.getAt(ctx, issuer, tier, name, false)
}

// getAt reads the mapping name of the tier of the issuer; in a project's tier choice addresses the project's provisioning
// choice (R-CI-041) and its absence every other mapping, as lockMappingOf does.
func (s *MappingService) getAt(ctx context.Context, issuer, tier, name string, choice bool) (Mapping, error) {
	var out Mapping
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := qs.CiMappingByName(ctx, q.CiMappingByNameParams{Issuer: issuer, Tier: tier, Name: name})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if _, ok, err := issuerIDByName(ctx, qs, issuer); err != nil {
				return err
			} else if !ok {
				return notFound(issuer)
			}
			return mappingOfTierNotFound(issuer, tier, name)
		}
		ms, err := readMappings(ctx, qs, listRows(rows[:1]))
		if err != nil {
			return err
		}
		if ms[0].Project != "" && ms[0].ProjectChoice() != choice {
			return mappingOfAddressNotFound(issuer, tier, name, choice)
		}
		if err := fillUnconfirmed(ctx, qs, ms); err != nil {
			return err
		}
		out = ms[0]
		return nil
	})
	return out, err
}

// ListIn returns the project's mappings of every issuer, ordered by issuer, priority (Q-CI-26), without its provisioning choices,
// which ListProvisioningIn lists (R-CI-041).
func (s *MappingService) ListIn(ctx context.Context, project string) ([]Mapping, error) {
	all, err := s.listOfProject(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]Mapping, 0, len(all))
	for _, m := range all {
		if !m.ProjectChoice() {
			out = append(out, m)
		}
	}
	return out, nil
}

// listOfProject returns every mapping of the project's tier, its provisioning choices among them.
func (s *MappingService) listOfProject(ctx context.Context, project string) ([]Mapping, error) {
	var out []Mapping
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		if ids, err := qs.CiProjectID(ctx, project); err != nil || len(ids) == 0 {
			if err == nil {
				err = projectNotFound(project)
			}
			return err
		}
		rows, err := qs.CiMappingListOfProject(ctx, project)
		if err != nil {
			return err
		}
		if out, err = readMappings(ctx, qs, listRows(rows)); err != nil {
			return err
		}
		return fillUnconfirmed(ctx, qs, out)
	})
	return out, err
}

// GetIn returns one mapping of the project's tier; a mapping of another tier is 404, as one that does not exist.
func (s *MappingService) GetIn(ctx context.Context, project, issuer, name string) (Mapping, error) {
	return s.get(ctx, issuer, ProjectTier(project), name)
}

// CountIn returns the number of CI mappings of a project; the project service refuses to delete a
// project with any (409 project_not_empty).
func (s *MappingService) CountIn(ctx context.Context, project string) (int, error) {
	n := 0
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		ids, err := qs.CiProjectID(ctx, project)
		if err != nil || len(ids) == 0 {
			if err == nil {
				err = projectNotFound(project)
			}
			return err
		}
		c, err := qs.CiMappingCountOfProject(ctx, ids[0])
		n = int(c)
		return err
	})
	return n, err
}

// loadSet reads the mapping set of an issuer: the issuer's versions first, then the mappings, so a write
// that lands between the two statements leaves the set newer than its label, never older (Q-CI-15).
func (s *MappingService) loadSet(ctx context.Context, issuerID string) (MappingSet, error) {
	var set MappingSet
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		vs, err := qs.CiMappingVersions(ctx, issuerID)
		if err != nil {
			return err
		}
		if len(vs) == 0 {
			return notFound(issuerID)
		}
		rows, err := qs.CiMappingsOfIssuerID(ctx, issuerID)
		if err != nil {
			return err
		}
		ms, err := readMappings(ctx, qs, listRows(rows))
		if err != nil {
			return err
		}
		set = newMappingSet(issuerID, vs[0].Version, vs[0].MappingsVersion, ms)
		return nil
	})
	return set, err
}

// Set returns the issuer's mapping set from the in-process copy with the versions it was read at, in evaluation
// order and with every condition compiled (Q-CI-49). The slice is shared: a caller never changes it.
func (s *MappingService) Set(ctx context.Context, issuerID string) (MappingSet, error) {
	return s.sets.Load(ctx, issuerID, func(ctx context.Context) (MappingSet, error) { return s.loadSet(ctx, issuerID) })
}

// SetTx reads the mapping set from PostgreSQL in the exchange's transaction, every mapping row FOR
// SHARE, and refreshes the copy (R-CI-007). The caller holds the issuer row FOR SHARE (LockShareTx), so no
// mapping write commits between the versions and the rows.
func (s *MappingService) SetTx(ctx context.Context, tx meta.Tx, issuerID string) (MappingSet, error) {
	qs, err := queriesOf(tx)
	if err != nil {
		return MappingSet{}, err
	}
	vs, err := qs.CiMappingVersions(ctx, issuerID)
	if err != nil {
		return MappingSet{}, err
	}
	if len(vs) == 0 {
		return MappingSet{}, notFound(issuerID)
	}
	rows, err := qs.CiMappingsOfIssuerIDShare(ctx, issuerID)
	if err != nil {
		return MappingSet{}, err
	}
	ms, err := readMappings(ctx, qs, listRows(rows))
	if err != nil {
		return MappingSet{}, err
	}
	set := newMappingSet(issuerID, vs[0].Version, vs[0].MappingsVersion, ms)
	s.sets.Set(issuerID, set)
	return set, nil
}
