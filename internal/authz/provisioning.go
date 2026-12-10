package authz

import (
	"time"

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
// token's scope holds admin and one of its provisioning contributions still counts (ciContributes: not expired, its choice
// active at the grant version the token carries), nothing otherwise. A choice narrowed to projects gets the same set: the
// API's gate admits such a token only on operations of its projects (Q-AUTHZ-445).
func (x *Index) provisioningCapabilities(sub Subject, now time.Time) capSet {
	if sub.CI == nil || sub.Scope == nil || !sub.Scope.Admin {
		return 0
	}
	if _, ok := x.provisioned(sub, now); ok {
		return provisioningCaps
	}
	return 0
}

// provisioned is what the provisioning contributions of a CI subject that still count administer together; ok is false
// when none counts.
func (x *Index) provisioned(sub Subject, now time.Time) (p claims.Provisioning, ok bool) {
	if sub.CI == nil {
		return p, false
	}
	for _, m := range sub.CI.Contributions {
		if m.Provisioning != nil && x.ciContributes(sub.CI, m, now) {
			p, ok = p.Union(*m.Provisioning), true
		}
	}
	return p, ok
}
