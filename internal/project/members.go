package project

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The members of a project (R-AUTHZ-026, Q-AUTHZ-207, Q-AUTHZ-208). A member is a user or a
// group with one of the four roles; the grant index reads the rows (authz.Index) and decides the role's
// actions from them, so a write here changes what a member may do on every replica within the bound of
// R-AUTHZ-028, through the change area authz this file notifies in the transaction of the write.
//
// Every write runs under the project's row lock (ProjectLock), so two writes of one project's members run one
// after the other. No write is refused because it leaves the project without an Owner: an administrator of
// Quader, or the local administrator switched on in the values, assigns a new one (Q-AUTHZ-360).

// parseMemberRef reads the reference of a member, "user:<name>" or "group:<name>". A reference that does
// not parse is 422 validation_failed with invalid_principal; a kind that is never a member (a service
// account, a CI mapping, a Bastion registration, anonymous, authenticated) is 422 validation_failed with
// principal_not_allowed at /principalRef (R-AUTHZ-026, Q-AUTHZ-215, R-BAS-004; the code of a violation lives in
// errors[], Q-API-136).
func parseMemberRef(ref string) (PrincipalKind, string, error) {
	r, err := authz.ParseRef(ref)
	if err != nil {
		return "", "", errs.E(errs.Invalid, errs.CodeValidation, err.Error(), errs.WithFields(errs.InvalidValue("/principalRef", errs.ReasonPrincipal, err.Error())))
	}
	switch r.Kind {
	case principal.KindUser:
		return KindUser, r.Name, nil
	case principal.KindGroup:
		return KindGroup, r.Name, nil
	case principal.KindBastion:
		return "", "", principalNotAllowed(ref, errs.ReasonNotAMember, "a Bastion registration holds no grant, role, ownership or membership") // R-BAS-004
	}
	if r.IsLevelPrincipal() {
		return "", "", principalNotAllowed(ref, errs.ReasonNotAMember, "a visibility level opens content to everyone or to every internal user; a membership does not")
	}
	return "", "", principalNotAllowed(ref, errs.ReasonNotAMember, "only users and groups are members of a project; a service account or a CI mapping reaches it through its policies")
}

func principalNotAllowed(ref string, reason errs.Reason, why string) error {
	detail := fmt.Sprintf("%s cannot be a member of a project: %s.", ref, why)
	return errs.E(errs.Invalid, errs.CodeValidation, detail, errs.WithFields(errs.InvalidValue("/principalRef", reason, detail)))
}

// memberPrincipal reads the user or group a member reference names, in the writer's transaction: 404 for a
// principal that does not exist, 422 principal_not_allowed for an auto-join group, which every user is in,
// so that it would make every user a member (Q-AUTHZ-200).
func memberPrincipal(ctx context.Context, qs *q.Queries, ref string) (PrincipalRef, error) {
	kind, name, err := parseMemberRef(ref)
	if err != nil {
		return PrincipalRef{}, err
	}
	rows, err := qs.ProjectPrincipalByRef(ctx, q.ProjectPrincipalByRefParams{Kind: string(kind), Name: name})
	if err != nil {
		return PrincipalRef{}, err
	}
	if len(rows) == 0 {
		return PrincipalRef{}, errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The principal %s does not exist.", ref))
	}
	autoJoin := rows[0].AutoJoin
	if kind == KindGroup {
		// Under the group's row lock, so that turning the flag on, which takes the lock and then looks for
		// memberships, and this write run one after the other.
		flags, err := postgres.TakeRows(ctx, postgres.AccountWait(), func() ([]bool, error) {
			return qs.ProjectGroupAutoJoinShare(ctx, rows[0].ID)
		})
		if err != nil {
			return PrincipalRef{}, err
		}
		autoJoin = len(flags) > 0 && flags[0]
	}
	if autoJoin {
		return PrincipalRef{}, principalNotAllowed(ref, errs.ReasonAutoJoin, "it is an auto-join group, which every user is in")
	}
	return PrincipalRef{Kind: kind, Name: rows[0].Name, ID: rows[0].ID}, nil
}

// lockProject takes the project's row lock and returns its ID; 404 for a project that does not exist.
func lockProject(ctx context.Context, qs *q.Queries, key string) (string, error) {
	ids, err := postgres.TakeRows(ctx, postgres.ProjectWait(key), func() ([]string, error) { return qs.ProjectLock(ctx, key) })
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", notFound(key)
	}
	return ids[0], nil
}

// roleOfRow reads the stored role of a principal in the project; ProjectRoleNone when it is no member.
func roleOfRow(ctx context.Context, qs *q.Queries, projectID, principalID string) (Role, error) {
	rows, err := qs.ProjectMemberRole(ctx, q.ProjectMemberRoleParams{ProjectID: projectID, PrincipalID: principalID})
	if err != nil || len(rows) == 0 {
		return authz.ProjectRoleNone, err
	}
	r, _ := authz.ParseProjectRole(rows[0])
	return r, nil
}

func validRole(role Role) error {
	if role.Valid() {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeValidation, "The role is reader, developer, maintainer or owner.",
		errs.WithFields(errs.NotOneOf("/role", RoleReader.String(), RoleDeveloper.String(), RoleMaintainer.String(), RoleOwner.String())))
}

// MemberQuery asks for a page of a project's members ([Service.Members]).
type MemberQuery struct {
	// Text keeps the members whose name or display name holds it, in any case; empty for every member.
	Text string
	// After is the place of the last member of the previous page, nil for the first page.
	After *MemberPlace
	// Limit is the number of members to read.
	Limit int
}

// MemberPlace is where a member stands in the list ([Member.Place]): how its name matches the text, its kind, and the name the
// list is ordered by.
type MemberPlace struct {
	Rank int32
	Kind PrincipalKind
	Key  string
}

// Members implements [Service].
func (s *service) Members(ctx context.Context, key string, query MemberQuery) ([]Member, error) {
	text := textfold.Fold(query.Text)
	page := q.ProjectMemberPageParams{
		Text: text, TextPattern: textfold.Pattern(text), WordStart: textfold.WordStart(text), AfterRank: -1,
		MaxRows: int32(query.Limit), //nolint:gosec // at most the largest page and one more (R-API-010)
	}
	if query.After != nil {
		page.AfterRank, page.AfterKind, page.AfterKey = query.After.Rank, string(query.After.Kind), query.After.Key
	}
	var out []Member
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		ids, err := qs.CiProjectID(ctx, key)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return notFound(key)
		}
		page.ProjectID = ids[0]
		rows, err := qs.ProjectMemberPage(ctx, page)
		if err != nil {
			return err
		}
		out = make([]Member, 0, len(rows))
		for _, r := range rows {
			if m, ok := memberOf(key, r.PrincipalKind, r.PrincipalName, r.PrincipalID, r.Role); ok {
				m.DisplayName, m.AvatarSHA256 = r.DisplayName, r.AvatarSha256
				m.Place = MemberPlace{Rank: r.Rank, Kind: m.Principal.Kind, Key: r.ListKey}
				out = append(out, m)
			}
		}
		return nil
	})
	return out, err
}

// AddMember implements [Service]: the idempotent PUT of a membership. A principal that is no member is
// added (created), a member's role is set; the same role changes nothing, records no event and answers the
// current epoch (Q-AUTHZ-193).
func (s *service) AddMember(ctx context.Context, actor authz.Subject, key, ref string, role Role) (Member, bool, int64, error) {
	return s.putMember(ctx, actor, key, ref, role, true)
}

// SetRole implements [Service]: like AddMember for a principal that is a member already; 404 otherwise.
func (s *service) SetRole(ctx context.Context, actor authz.Subject, key, ref string, role Role) (Member, int64, error) {
	m, _, epoch, err := s.putMember(ctx, actor, key, ref, role, false)
	return m, epoch, err
}

func (s *service) putMember(ctx context.Context, actor authz.Subject, key, ref string, role Role, mayAdd bool) (Member, bool, int64, error) {
	if err := refuseUpstream(key, "it has no members; its repositories are read by their levels and by global policies."); err != nil {
		return Member{}, false, 0, err
	}
	if err := validRole(role); err != nil {
		return Member{}, false, 0, err
	}
	var out Member
	var created bool
	var epoch int64
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		projectID, err := lockProject(ctx, qs, key)
		if err != nil {
			return err
		}
		pr, err := memberPrincipal(ctx, qs, ref)
		if err != nil {
			return err
		}
		out = Member{Project: key, Principal: pr, Role: role}
		before, err := roleOfRow(ctx, qs, projectID, pr.ID)
		if err != nil {
			return err
		}
		switch {
		case before == role:
			// A pipeline's write of the role the member has still declares it (R-TFP-013).
			if err := managed.MarkTx(ctx, qs, managed.Member(projectID, pr.ID)); err != nil {
				return err
			}
			epoch, err = epochOf(ctx, qs)
			return err
		case before == authz.ProjectRoleNone && !mayAdd:
			return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("%s is no member of the project %q.", ref, key))
		case before == authz.ProjectRoleNone:
			created = true
			if _, err := qs.ProjectMemberAdd(ctx, q.ProjectMemberAddParams{ProjectID: projectID, PrincipalID: pr.ID, Role: role.String()}); err != nil {
				return err
			}
		default:
			if _, err := qs.ProjectMemberSetRole(ctx, q.ProjectMemberSetRoleParams{ProjectID: projectID, PrincipalID: pr.ID, Role: role.String()}); err != nil {
				return err
			}
		}
		if err := managed.MarkTx(ctx, qs, managed.Member(projectID, pr.ID)); err != nil {
			return err
		}
		if err := s.notifyAuthz(tx, "project", projectID); err != nil {
			return err
		}
		afterEpoch(tx, &epoch, func(ctx context.Context, tx meta.Tx, epoch int64) error {
			if created {
				return s.o.Recorder.RecordTx(ctx, tx, memberEvent(audit.EventProjectMemberAdded, actor, key, projectID, pr, epoch, authz.ProjectRoleNone, role))
			}
			return s.o.Recorder.RecordTx(ctx, tx, memberEvent(audit.EventProjectMemberChanged, actor, key, projectID, pr, epoch, before, role))
		})
		return nil
	})
	if err != nil {
		return Member{}, false, 0, err
	}
	return out, created, epoch, nil
}

// RemoveMember implements [Service].
func (s *service) RemoveMember(ctx context.Context, actor authz.Subject, key, ref string) (int64, error) {
	var epoch int64
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		projectID, err := lockProject(ctx, qs, key)
		if err != nil {
			return err
		}
		kind, name, err := parseMemberRef(ref)
		if err != nil {
			return err
		}
		rows, err := qs.ProjectPrincipalByRef(ctx, q.ProjectPrincipalByRefParams{Kind: string(kind), Name: name})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The principal %s does not exist.", ref))
		}
		pr := PrincipalRef{Kind: kind, Name: rows[0].Name, ID: rows[0].ID}
		before, err := roleOfRow(ctx, qs, projectID, pr.ID)
		if err != nil {
			return err
		}
		if before == authz.ProjectRoleNone {
			return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("%s is no member of the project %q.", ref, key))
		}
		if _, err := qs.ProjectMemberRemove(ctx, q.ProjectMemberRemoveParams{ProjectID: projectID, PrincipalID: pr.ID}); err != nil {
			return err
		}
		if err := s.notifyAuthz(tx, "project", projectID); err != nil {
			return err
		}
		afterEpoch(tx, &epoch, func(ctx context.Context, tx meta.Tx, epoch int64) error {
			return s.o.Recorder.RecordTx(ctx, tx, memberEvent(audit.EventProjectMemberRemoved, actor, key, projectID, pr, epoch, before, authz.ProjectRoleNone))
		})
		return nil
	})
	if err != nil {
		return 0, err
	}
	return epoch, nil
}

// memberEvent builds the event of a membership write (R-AUTHZ-029). An addition records the role, a
// removal the role it had, a change the role before and after; a change and a removal carry the journal
// entry of R-AUTHZ-031: the project and the principal by ID and reference, the roles of a change.
func memberEvent(name string, actor authz.Subject, key, projectID string, pr PrincipalRef, epoch int64, before, after Role) audit.Event {
	details := map[string]any{"epoch": epoch, "project": key, "projectId": projectID, "principal": pr.String(), "principalId": pr.ID}
	journal := map[string]any{"projectId": projectID, "project": key, "principalId": pr.ID, "principal": pr.String()}
	switch name {
	case audit.EventProjectMemberAdded:
		details["role"] = after.String()
	case audit.EventProjectMemberRemoved:
		details["role"] = before.String()
	default:
		details["before"], details["after"] = before.String(), after.String()
		journal["before"], journal["after"] = before.String(), after.String()
	}
	ev := audit.Event{
		Type: name, Actor: actorOf(actor), Outcome: audit.Success, Project: key,
		Subject: audit.Subject{Kind: string(pr.Kind), ID: pr.ID, Name: pr.Name},
		Details: mustJSON(details),
	}
	if name != audit.EventProjectMemberAdded {
		ev.Journal = mustJSON(journal)
	}
	return ev
}
