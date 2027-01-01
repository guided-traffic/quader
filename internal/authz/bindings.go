package authz

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// codeAutoJoinAdminConflict is a code of the identity area that the
// role-binding rules answer with; the identity area registers it.
const codeAutoJoinAdminConflict = "auto_join_admin_conflict"

func roleProblem(pointer string, reason errs.Reason, detail string) error {
	return problemError([]ProblemField{field(pointer, reason, detail)})
}

// unknownRole refuses a role that is no system role with the roles there are, so that a screen offers them (R-API-009).
func unknownRole(role Role) error {
	return problemError([]ProblemField{errs.NotOneOf("/role", Roles()...).Saying(fmt.Sprintf("%q is not a system role.", role))})
}

// bindable resolves the principal of a role binding and applies the rules of
// R-AUTHZ-010: a role is bound to users, groups and service accounts only.
func (s *Service) bindable(ctx context.Context, role Role, ref string) (Ref, string, error) {
	if !role.Valid() {
		return Ref{}, "", unknownRole(role)
	}
	r, err := ParseRef(ref)
	if err != nil {
		return Ref{}, "", roleProblem("/principal", errs.ReasonUnknown, err.Error())
	}
	switch r.Kind {
	case principal.KindBastion:
		return Ref{}, "", principal.BastionNotAllowed("bound to a role")
	case principal.KindCI:
		return Ref{}, "", roleProblem("/principal", errs.ReasonRoleNotAllowed,
			"System roles are bound to users, groups and service accounts only.")
	}
	if r.IsLevelPrincipal() {
		return Ref{}, "", principal.LevelPrincipalNotAllowed("bound to a role")
	}
	id, err := s.principalID(ctx, r)
	if err != nil {
		if errors.Is(err, principal.ErrNotFound) {
			return Ref{}, "", roleProblem("/principal", errs.ReasonUnknown, fmt.Sprintf("No principal %s exists.", ref))
		}
		return Ref{}, "", err
	}
	if r.Kind == principal.KindServiceAccount {
		// A project service account is granted by its project's policies only; no
		// system role ever reaches it (Q-AUTHZ-175).
		project, perr := s.accountProject(ctx, id)
		if perr != nil {
			return Ref{}, "", perr
		}
		if project != "" {
			return Ref{}, "", roleProblem("/principal", errs.ReasonRoleNotAllowed,
				"The service account belongs to a project and takes no system role.")
		}
	}
	return r, id, nil
}

// Bound is the answer of a bind: the binding as it is stored, and whether the bind made it (201) or found it (200).
type Bound struct {
	Binding
	Created bool
}

// BindRole binds a role to a principal (R-AUTHZ-022). It is idempotent: the
// result says whether the binding is new (201) or existed (200), and carries the
// stored binding, read in the transaction of the write: a bind whose binding
// cannot be read stores nothing and fails. A binding that
// exists keeps its source, so binding one that authz.role_bindings declares
// answers 200 and leaves it to the configuration (Q-AUTHZ-171). Binding a role
// to an auto-join group is refused with 409 auto_join_admin_conflict. The second
// result is the epoch to return in Quader-Authz-Epoch: the epoch the write
// produced, or the current one when nothing changed.
func (s *Service) BindRole(ctx context.Context, actor Subject, role Role, ref string) (bound Bound, epoch int64, err error) {
	r, id, err := s.bindable(ctx, role, ref)
	if err != nil {
		return Bound{}, 0, err
	}
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		if r.Kind == principal.KindGroup {
			// The lock that turning on auto-join takes too, so the two checks of
			// each other cannot both pass (R-AUTH-019).
			_, err := postgres.TakeRows(ctx, postgres.AccountWait(), func() ([]q.IdentityLockGroupRow, error) { return qs.IdentityLockGroup(ctx, id) })
			if err != nil {
				return err
			}
			auto, err := qs.AuthzGroupAutoJoin(ctx, id)
			if err != nil {
				return err
			}
			if len(auto) == 1 && auto[0] {
				return errs.E(errs.Conflict, codeAutoJoinAdminConflict,
					fmt.Sprintf("The group %s is an auto-join group and takes no system role.", r.Name))
			}
		}
		if bound, err = bind(ctx, qs, actor, role, id); err != nil {
			return err
		}
		if !bound.Created {
			return s.currentEpoch(ctx, qs, &epoch)
		}
		if err := s.o.Changes.Notify(tx, AreaAuthz, payloadVersion, changePayload{Type: "role_binding", ID: id}); err != nil {
			return err
		}
		afterEpoch(tx, &epoch, func(ctx context.Context, tx meta.Tx, epoch int64) error {
			return s.o.Recorder.RecordTx(ctx, tx, bindingEvent(EventRoleBound, actor, role, r, id, epoch, false))
		})
		return nil
	})
	if err != nil {
		return Bound{}, 0, err
	}
	return bound, epoch, nil
}

// bind inserts the binding unless it exists, and reads it back. Nothing holds a binding that exists, so an unbind can remove it between
// the two statements: the insert then runs again and makes it. A binding of this transaction's own is always found.
func bind(ctx context.Context, qs *q.Queries, actor Subject, role Role, id string) (Bound, error) {
	for {
		n, err := qs.AuthzInsertBinding(ctx, q.AuthzInsertBindingParams{Role: string(role), PrincipalID: id, Actor: actorID(actor)})
		if err != nil {
			return Bound{}, bindingWriteError(err)
		}
		rows, err := qs.AuthzListBindings(ctx, q.AuthzListBindingsParams{Role: string(role), PrincipalID: id})
		if err != nil {
			return Bound{}, err
		}
		if len(rows) == 1 {
			return Bound{Binding: bindingOf(rows[0]), Created: n == 1}, nil
		}
	}
}

// bindingOf is the binding of a stored row.
func bindingOf(r q.AuthzListBindingsRow) Binding {
	return Binding{
		Role: Role(r.Role), Principal: refOfRow(r.PrincipalKind, r.PrincipalName),
		GrantedAt: time.UnixMicro(r.GrantedUs).UTC(), GrantedBy: refOfRow(r.GrantedByKind, r.GrantedByName),
		Source: r.Source,
	}
}

// bindingWriteError turns the refusal of the integrity trigger for a project service
// account into the answer of the validation: role_not_allowed (Q-AUTHZ-175), and the
// one for the SCIM connector into 409 managed_by_config (Q-AUTH-660).
func bindingWriteError(err error) error {
	if postgres.IsState(err, stateSCIMConnector) {
		return scimConnectorNotGrantable()
	}
	if postgres.IsState(err, stateAccountOutsideProject) {
		return roleProblem("/principal", errs.ReasonRoleNotAllowed, "The service account belongs to a project and takes no system role.")
	}
	return err
}

// BindAdmin binds the system role admin to a principal inside the transaction
// that creates it (R-AUTH-015 `service-account create --admin`). It writes the
// binding, notifies the area authz and records role.bound in tx, exactly as
// [Service.BindRole] does (R-AUTHZ-028); a binding that exists is left as it is.
// grantedBy is the creating principal's ID, empty for the admin command.
// *Service implements principal.AdminBinder.
func (s *Service) BindAdmin(ctx context.Context, tx meta.Tx, principalID, grantedBy string) error {
	qs, err := queriesOf(tx)
	if err != nil {
		return err
	}
	rows, err := qs.IdentityPrincipalByID(ctx, principalID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return roleProblem("/principal", errs.ReasonUnknown, "The principal does not exist.")
	}
	ref, err := ParseRef(refOfRow(rows[0].Kind, rows[0].Name))
	if err != nil {
		return err
	}
	n, err := qs.AuthzInsertBinding(ctx, q.AuthzInsertBindingParams{Role: string(RoleAdmin), PrincipalID: principalID, Actor: grantedBy})
	if err != nil || n == 0 {
		return bindingWriteError(err)
	}
	if err := s.o.Changes.Notify(tx, AreaAuthz, payloadVersion, changePayload{Type: "role_binding", ID: principalID}); err != nil {
		return err
	}
	var epoch int64
	afterEpoch(tx, &epoch, func(ctx context.Context, tx meta.Tx, epoch int64) error {
		ev := bindingEvent(EventRoleBound, Subject{ID: grantedBy}, RoleAdmin, ref, principalID, epoch, false)
		if grantedBy == "" {
			ev.Actor = audit.Actor{Kind: "admin-cli"}
		}
		return s.o.Recorder.RecordTx(ctx, tx, ev)
	})
	return nil
}

// UnbindRole removes a role binding. It answers 404 for a binding that does not
// exist, 409 role_binding_managed_by_configuration for one that
// authz.role_bindings declares (R-AUTHZ-010, Q-AUTHZ-170). The last binding of
// the role admin is removed like any other: an installation may run without an
// administrator (Q-AUTHZ-360).
func (s *Service) UnbindRole(ctx context.Context, actor Subject, role Role, ref string) (int64, error) {
	r, id, err := s.bindable(ctx, role, ref)
	if err != nil {
		return 0, err
	}
	var epoch int64
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		n, err := qs.AuthzDeleteAPIBinding(ctx, q.AuthzDeleteAPIBindingParams{Role: string(role), PrincipalID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return notUnbound(ctx, qs, role, id, ref)
		}
		if err := s.o.Changes.Notify(tx, AreaAuthz, payloadVersion, changePayload{Type: "role_binding", ID: id}); err != nil {
			return err
		}
		afterEpoch(tx, &epoch, func(ctx context.Context, tx meta.Tx, epoch int64) error {
			return s.o.Recorder.RecordTx(ctx, tx, bindingEvent(EventRoleUnbound, actor, role, r, id, epoch, true))
		})
		return nil
	})
	return epoch, err
}

// notUnbound is the refusal of an unbind that removed no row: the binding is
// kept by the configuration (409), or it does not exist (404).
func notUnbound(ctx context.Context, qs *q.Queries, role Role, id, ref string) error {
	src, err := qs.AuthzBindingSource(ctx, q.AuthzBindingSourceParams{Role: string(role), PrincipalID: id})
	if err != nil {
		return err
	}
	if len(src) == 1 && src[0] == SourceConfiguration {
		return errs.E(errs.Conflict, errs.CodeRoleBindingManagedByConfiguration,
			fmt.Sprintf("The binding of %s to %s is declared in config.authz.role_bindings of the Helm configuration; remove it there.", role, ref))
	}
	return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The role %s is not bound to %s.", role, ref))
}

func (s *Service) currentEpoch(ctx context.Context, qs *q.Queries, out *int64) error {
	rows, err := qs.ListClusterEpochs(ctx, []string{AreaAuthz})
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return errNoEpochRow
	}
	*out = rows[0].Epoch
	return nil
}

// ListBindings lists the role bindings, optionally of one role and one
// principal (R-AUTHZ-022).
func (s *Service) ListBindings(ctx context.Context, role Role, ref string) ([]Binding, error) {
	var pid string
	if ref != "" {
		r, err := ParseRef(ref)
		if err != nil {
			return nil, roleProblem("/principal", errs.ReasonUnknown, err.Error())
		}
		if r.Kind == principal.KindBastion {
			return []Binding{}, nil // a Bastion registration holds no binding (R-BAS-004)
		}
		if pid, err = s.principalID(ctx, r); err != nil {
			if errors.Is(err, principal.ErrNotFound) {
				return []Binding{}, nil
			}
			return nil, err
		}
	}
	if role != "" && !role.Valid() {
		return nil, unknownRole(role)
	}
	var out []Binding
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		rows, err := qs.AuthzListBindings(ctx, q.AuthzListBindingsParams{Role: string(role), PrincipalID: pid})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, bindingOf(r))
		}
		return nil
	})
	if out == nil {
		out = []Binding{}
	}
	return out, err
}

func bindingEvent(name string, actor Subject, role Role, ref Ref, id string, epoch int64, journal bool) audit.Event {
	ev := audit.Event{
		Type: name, Actor: actorOf(actor), Outcome: audit.Success,
		Subject: audit.Subject{Kind: "role_binding", ID: id, Name: string(role) + "/" + ref.String()},
		Details: mustJSON(map[string]any{"role": string(role), "principal": ref.String(), "principalId": id, "epoch": epoch}),
	}
	if journal {
		ev.Journal = mustJSON(map[string]any{"role": string(role), "principalId": id, "principal": ref.String()})
	}
	return ev
}
