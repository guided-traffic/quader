package v1

import (
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
)

// roleCaller is an Access of a caller bound to one system role: it holds the role's capabilities of the table of R-AUTHZ-010
// (authz.RoleCapabilities) and is a member of no project.
func roleCaller(r authz.Role) projectCaller {
	caps := map[string]bool{}
	for _, c := range authz.RoleCapabilities(r) {
		caps[string(c)] = true
	}
	return projectCaller{caps: caps}
}

// declared is the operation of the embedded document with the operationId.
func declared(t *testing.T, id string) Operation {
	t.Helper()
	for _, op := range testDocument(t).Operations() {
		if op.ID == id {
			return op
		}
	}
	t.Fatalf("the document has no operation %s", id)
	return Operation{}
}

// roleAsks sends a request as a caller bound to the role through the shared authorization step. The services behind these
// operations are not wired here: an admitted caller reaches the handler, which answers 503, a refused one gets the step's 403.
func roleAsks(t *testing.T, r authz.Role, method, path, body string, hdr map[string]string) int {
	t.Helper()
	s := newSetup(t, func(o *Options) { o.Access = roleCaller(r) }, authed)
	return s.do(method, path, body, hdr).Code
}

// TestR_API_084_TheRegistryPresetsAreReadWithTheConfigurationAndReplacedWithItsWrite: both operations of the installation's registry
// presets are in the document with their declarations, the write under If-Match; the auditor reads the list and is refused its
// replacement, a repository-admin replaces it (R-API-084, Q-API-383). The role table, the document and the shared step; no service.
func TestR_API_084_TheRegistryPresetsAreReadWithTheConfigurationAndReplacedWithItsWrite(t *testing.T) {
	const path = "/api/v1/settings/registry-presets"
	t.Run("R-API-084 the document declares repositories:read-config for the read and repositories:write-config with If-Match for the write", func(t *testing.T) {
		get, put := declared(t, "getRegistryPresets"), declared(t, "setRegistryPresets")
		if get.Pattern != "GET "+path || get.Requirement.Permission != "repositories:read-config" || get.RecentAuth {
			t.Errorf("getRegistryPresets: %s %+v recent %v", get.Pattern, get.Requirement, get.RecentAuth)
		}
		if put.Pattern != "PUT "+path || put.Requirement.Permission != "repositories:write-config" || !put.IfMatchRequired || put.RecentAuth {
			t.Errorf("setRegistryPresets: %s %+v If-Match %v recent %v", put.Pattern, put.Requirement, put.IfMatchRequired, put.RecentAuth)
		}
	})
	body, ifMatch := `{"presets":[]}`, map[string]string{"Content-Type": "application/json", "If-Match": `"1"`}
	t.Run("R-API-084 the auditor reads the list and is refused its replacement", func(t *testing.T) {
		if got := roleAsks(t, authz.RoleAuditor, http.MethodGet, path, "", nil); got != http.StatusServiceUnavailable {
			t.Errorf("the auditor's read: %d, want the handler's 503", got)
		}
		if got := roleAsks(t, authz.RoleAuditor, http.MethodPut, path, body, ifMatch); got != http.StatusForbidden {
			t.Errorf("the auditor's replacement: %d, want 403", got)
		}
	})
	t.Run("R-API-084 a repository-admin replaces the list", func(t *testing.T) {
		if got := roleAsks(t, authz.RoleRepositoryAdmin, http.MethodPut, path, body, ifMatch); got != http.StatusServiceUnavailable {
			t.Errorf("the repository-admin's replacement: %d, want the handler's 503", got)
		}
	})
}

// TestR_AUTHZ_040_TheCapabilitiesOfTheDownloadLimitsAndTheUsage: limits:read and usage:read are held by admin, security-admin and
// the auditor, limits:write by admin alone, and no other role holds one; the auditor reads the usage and is refused the limits'
// settings, a security-admin is refused a new profile, and a caller with no role, a project's Owner included, reads no usage of
// others (R-AUTHZ-040, Q-AUTHZ-298). The role table, the document and the shared step; no service.
func TestR_AUTHZ_040_TheCapabilitiesOfTheDownloadLimitsAndTheUsage(t *testing.T) {
	t.Run("R-AUTHZ-040 the roles that hold each capability", func(t *testing.T) {
		for c, holders := range map[authz.Capability][]authz.Role{
			authz.LimitsRead:  {authz.RoleAdmin, authz.RoleSecurityAdmin, authz.RoleAuditor},
			authz.LimitsWrite: {authz.RoleAdmin},
			authz.UsageRead:   {authz.RoleAdmin, authz.RoleSecurityAdmin, authz.RoleAuditor},
		} {
			for _, r := range authz.Roles() {
				if holds := slices.Contains(authz.RoleCapabilities(r), c); holds != slices.Contains(holders, r) {
					t.Errorf("%s holds %s: %v", r, c, holds)
				}
			}
		}
	})
	t.Run("R-AUTHZ-040 the auditor reads the usage and is refused the limits' settings", func(t *testing.T) {
		if got := roleAsks(t, authz.RoleAuditor, http.MethodGet, "/api/v1/usage", "", nil); got != http.StatusServiceUnavailable {
			t.Errorf("the auditor's read of the usage: %d, want the handler's 503", got)
		}
		patch := map[string]string{"Content-Type": "application/merge-patch+json", "If-Match": "*"}
		if got := roleAsks(t, authz.RoleAuditor, http.MethodPatch, "/api/v1/limits/settings", `{"mode":"audit"}`, patch); got != http.StatusForbidden {
			t.Errorf("the auditor's change of the settings: %d, want 403", got)
		}
	})
	t.Run("R-AUTHZ-040 a security-admin reads the usage and is refused a new profile", func(t *testing.T) {
		if got := roleAsks(t, authz.RoleSecurityAdmin, http.MethodGet, "/api/v1/usage", "", nil); got != http.StatusServiceUnavailable {
			t.Errorf("the security-admin's read of the usage: %d, want the handler's 503", got)
		}
		body := `{"key":"partners","name":"Partners","description":"","figures":{}}`
		if got := roleAsks(t, authz.RoleSecurityAdmin, http.MethodPost, "/api/v1/limits/profiles", body, map[string]string{"Content-Type": "application/json"}); got != http.StatusForbidden {
			t.Errorf("the security-admin's new profile: %d, want 403", got)
		}
	})
	t.Run("R-AUTHZ-040 an Owner of a project holds none of them", func(t *testing.T) {
		s := newSetup(t, func(o *Options) {
			o.Access = projectCaller{members: map[string]authz.ProjectRole{"web": authz.ProjectRoleOwner}, owns: map[string]bool{"web": true}}
		}, authed)
		if got := s.get("/api/v1/usage").Code; got != http.StatusForbidden {
			t.Errorf("an Owner's read of every subject's usage: %d, want 403", got)
		}
	})
}
