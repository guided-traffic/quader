package authz

import (
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// provisioningCaps is the bundle of a provisioning token (Q-AUTHZ-445): the capabilities of the role admin that administer
// the configuration, without content (content:bypass, content:metadata-read), credentials (tokens:read, tokens:revoke),
// roles (roles:write), the security settings, the audit, usage and the triage of findings. What a CI token never does
// whatever it holds (Q-AUTHZ-446) is the API's guard, not this set: no capability added here opens it.
var provisioningCaps = capsOf(
	ProjectsRead, ProjectsWrite, RepositoriesRead, RepositoriesWrite, PoliciesRead, PoliciesWrite, CIRead, CIWrite,
	IdentitiesRead, IdentitiesWrite, LimitsRead, LimitsWrite, EndpointsRead, EndpointsWrite, WebhooksRead, WebhooksWrite,
	SettingsRead, SettingsWrite, RolesRead,
)

// ProvisioningCapabilities lists the bundle of a provisioning token (Q-AUTHZ-445) in the table's order.
func ProvisioningCapabilities() []Capability { return provisioningCaps.list() }

// provisioningCapabilities is what a CI subject exercises as capabilities (ci-federation.md R-CI-040): the bundle while its
// token's scope holds admin and one of its contributions of the installation's provisioning tier still counts (ciContributes: not
// expired, its choice active at the grant version the token carries), nothing otherwise. A choice narrowed to projects gets the
// same set: the API's gate admits such a token only on operations of its projects (Q-AUTHZ-445). A project's choice (R-CI-041)
// gives no capability: it gives the role Owner in its project (ciProvisionedRole).
func (x *Index) provisioningCapabilities(sub Subject, now time.Time) capSet {
	if sub.CI == nil || sub.Scope == nil || !sub.Scope.Admin {
		return 0
	}
	if _, ok := x.provisioned(sub, now); ok {
		return provisioningCaps
	}
	return 0
}

// provisioned is what the contributions of the installation's provisioning tier of a CI subject that still count administer
// together; ok is false when none counts.
func (x *Index) provisioned(sub Subject, now time.Time) (p claims.Provisioning, ok bool) {
	if sub.CI == nil {
		return p, false
	}
	for _, m := range sub.CI.Contributions {
		if m.Tier == claims.TierProvisioning && m.Provisioning != nil && x.ciContributes(sub.CI, m, now) {
			p, ok = p.Union(*m.Provisioning), true
		}
	}
	return p, ok
}

// ciProvisionedRole is the role a CI subject holds in the project (ci-federation.md R-CI-041, Q-CI-141): ProjectRoleOwner while its
// token's scope holds admin and a contribution of a project's provisioning choice of that project still counts and was last written
// by a user who is, at this request, active and an Owner of the project, directly or through a group; ProjectRoleNone otherwise.
// The writer's status and groups are the stage's read at the request (Subject.CIPrincipals, Q-AUTH-666), the memberships the
// index's: whoever stops being an Owner, is disabled or is deleted ends what the choice gives within the revocation bound, with
// nothing to clean up.
func (x *Index) ciProvisionedRole(sub Subject, project string, now time.Time) ProjectRole {
	if sub.CI == nil || sub.Scope == nil || !sub.Scope.Admin || x == nil {
		return ProjectRoleNone
	}
	p := x.projects[project]
	if p == nil {
		return ProjectRoleNone
	}
	for _, m := range sub.CI.Contributions {
		if m.Provisioning == nil || m.Project == nil || m.Project.Key != project || !x.ciContributes(sub.CI, m, now) {
			continue
		}
		if x.writerOwns(sub, p, m.Writer) {
			return ProjectRoleOwner
		}
	}
	return ProjectRoleNone
}

// ciProvisionedProjects are the projects in which a CI subject holds the role Owner through a project's provisioning choice
// (ciProvisionedRole), by key, each once.
func (x *Index) ciProvisionedProjects(sub Subject, now time.Time) []string {
	if sub.CI == nil {
		return nil
	}
	var out []string
	for _, m := range sub.CI.Contributions {
		if m.Project == nil || m.Provisioning == nil || slices.Contains(out, m.Project.Key) {
			continue
		}
		if x.ciProvisionedRole(sub, m.Project.Key, now) == ProjectRoleOwner {
			out = append(out, m.Project.Key)
		}
	}
	return out
}

// writerOwns reports whether the user of the ID is, as the stage read it at the request, an active user whose role in the
// project, of its own or through one of its groups, is Owner.
func (x *Index) writerOwns(sub Subject, p *projectInfo, writer string) bool {
	if writer == "" {
		return false
	}
	w, ok := sub.ciPrincipal(writer)
	if !ok || !w.Active || w.Kind != principal.KindUser {
		return false
	}
	return p.roleOf(Subject{Kind: principal.KindUser, ID: w.ID, Groups: w.Groups}) == ProjectRoleOwner
}
