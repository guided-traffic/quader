package ci

import (
	"context"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A project's provisioning choices (R-CI-041, Q-CI-141 to Q-CI-143): the pipelines an Owner of a project chooses to administer that
// project. A choice is a mapping of the project's tier whose options hold {"projects": ["<key>"]}, so the exchange, the pins, the
// issuer's availability to projects (R-CI-035), freezing, revocation, the issuance record and the audit events treat it as a
// project's mapping and a provisioning choice at once. What is its own: the routes
// GET|PUT|DELETE /api/v1/projects/{projectKey}/ci/provisioning/{issuer}/{name}, which the project's mapping routes never reach and
// which no CI token calls; that it administers its own project alone, with the role Owner and not the installation's bundle; and
// that it gives that role only while the user who last wrote it is an Owner of the project (Q-CI-141).

// ProjectChoice is a project's provisioning choice with its newest exchange and the user it acts for.
type ProjectChoice struct {
	Mapping      Mapping
	LastExchange *time.Time
	// Writer is the name of the user who last wrote the choice, "" when that user no longer exists; WriterOwns whether that user is
	// active and an Owner of the project now. The choice administers nothing while it is not (Q-CI-141).
	Writer     string
	WriterOwns bool
}

// projectChoiceProvisioning is what a project's choice administers: its own project (R-CI-041).
func projectChoiceProvisioning(project string) *claims.Provisioning {
	return &claims.Provisioning{Projects: []string{project}}
}

// ListProvisioningIn returns the project's provisioning choices of every issuer, by issuer and priority, each with its newest
// exchange and its writer.
func (s *MappingService) ListProvisioningIn(ctx context.Context, project string) ([]ProjectChoice, error) {
	all, err := s.listOfProject(ctx, project)
	if err != nil {
		return nil, err
	}
	var ms []Mapping
	var ids []string
	for _, m := range all {
		if m.ProjectChoice() {
			ms, ids = append(ms, m), append(ids, m.ID)
		}
	}
	out := make([]ProjectChoice, 0, len(ms))
	if len(ms) == 0 {
		return out, nil
	}
	last := map[string]time.Time{}
	type writer struct {
		name string
		owns bool
	}
	writers := map[string]writer{}
	err = s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		ls, err := qs.CiProvisioningLastExchanges(ctx, ids)
		if err != nil {
			return err
		}
		for _, l := range ls {
			last[l.MappingID] = time.UnixMicro(l.IssuedUs).UTC()
		}
		ws, err := qs.CiProvisioningWriters(ctx, ids)
		if err != nil {
			return err
		}
		for _, w := range ws {
			writers[w.MappingID] = writer{name: w.Name, owns: w.Owner}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		c := ProjectChoice{Mapping: m, Writer: writers[m.ID].name, WriterOwns: writers[m.ID].owns}
		if at, ok := last[m.ID]; ok {
			c.LastExchange = &at
		}
		out = append(out, c)
	}
	return out, nil
}

// GetProvisioningIn returns one provisioning choice of the project; 404 when the project has none of the issuer and name, also
// where a mapping of the project has the name.
func (s *MappingService) GetProvisioningIn(ctx context.Context, project, issuer, name string) (Mapping, error) {
	return s.getAt(ctx, issuer, ProjectTier(project), name, true)
}

// PutProvisioningIn creates the project's choice where the issuer's tier of the project has no mapping of the name and replaces
// it where it has a choice of the name, under the rules of PutProvisioning (If-Match, 428, 412). A mapping of the name that is
// no choice is 409: the two share the tier's names and are addressed apart. What the choice administers is its project:
// in.Options.Provisioning, when the body names one, must be exactly that (422 invalid_value, reason own_project, otherwise), and the service sets it.
// The caller is an Owner of the project, which the handler checked: the choice acts with its writer's role (Q-CI-141).
func (s *MappingService) PutProvisioningIn(ctx context.Context, caller Actor, project, issuer, name string, ifMatch bool, expected int64, in MappingInput) (res MappingResult, created bool, err error) {
	if _, err := projectCreate(project, nil, MappingInput{Issuer: issuer}); err != nil {
		return MappingResult{}, false, err
	}
	if in.Name == "" {
		in.Name = name
	}
	fields := s.shapeFields(in)
	if in.Name != name {
		fields = append(fields, field("/name", errs.ReasonFixedValue, "A provisioning choice is named by its path."))
	}
	if in.Issuer != "" && in.Issuer != issuer {
		fields = append(fields, field("/issuer", errs.ReasonFixedValue, "A provisioning choice belongs to the issuer of the path."))
	}
	if p := in.Options.Provisioning; p != nil && (p.All || len(p.Projects) != 1 || p.Projects[0] != project) {
		fields = append(fields, errs.InvalidValue("/provisioning", errs.ReasonOwnProject, fmt.Sprintf("A project's provisioning choice administers its own project: {\"projects\": [%q]}, or leave provisioning out.", project)))
	}
	if err := mappingViolation(uniqueFields(fields)); err != nil {
		return MappingResult{}, false, err
	}
	in.Options.Provisioning = projectChoiceProvisioning(project)
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		ids, err := qs.CiProjectLock(ctx, project)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return projectNotFound(project)
		}
		lock, err := lockIssuer(ctx, qs, issuer, errs.AnyRevision)
		if err != nil {
			return err
		}
		is, _, err := loadByID(ctx, qs, lock.ID)
		if err != nil {
			return err
		}
		tr := projectChoiceTier(project)
		before, exists, err := mappingByName(ctx, qs, is.Name, tr.tier, name)
		switch {
		case err != nil:
			return err
		case exists && !before.ProjectChoice():
			return errs.E(errs.Conflict, errs.CodeAlreadyExists,
				fmt.Sprintf("A mapping of the project named %q exists on the CI issuer %q: a provisioning choice takes another name.", name, is.Name))
		case !exists && ifMatch:
			return errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed,
				fmt.Sprintf("The project has no provisioning choice %q of the CI issuer %q that If-Match could name: send none to create it.", name, is.Name))
		case !exists:
			if err := availableTo(is, tr); err != nil {
				return err
			}
			created = true
			res, err = s.createTx(ctx, tx, qs, caller, is, tr, ids[0], in)
			return err
		case !ifMatch:
			return errs.E(errs.PreconditionRequired, errs.CodePreconditionRequired,
				"The provisioning choice exists: replacing it requires the If-Match header with the ETag you loaded, or * to overwrite deliberately.")
		case expected != errs.AnyRevision && expected != before.Version:
			return errs.Stale("The provisioning choice", before.Version)
		}
		res, err = s.replaceTx(ctx, tx, qs, caller, is, before, nil, in)
		return err
	})
	if err != nil {
		return MappingResult{}, false, err
	}
	return res, created, nil
}

// DeleteProvisioningIn deletes the project's choice, ends its tokens within the revocation bound (R-CI-017, Q-CI-128) and deletes
// its principal, in one transaction; expected is optional (errs.AnyRevision).
func (s *MappingService) DeleteProvisioningIn(ctx context.Context, caller Actor, project, issuer, name string, expected int64) error {
	return s.deleteOf(ctx, caller, issuer, ProjectTier(project), name, nil, true, expected)
}
