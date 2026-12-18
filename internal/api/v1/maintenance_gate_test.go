package v1

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// maintenanceAllowed is the list of R-OPS-024 "still allowed" as the document declares it: credentials and sessions, the CI token
// exchange, the invalidation of a remote cache, the switch itself, and the operations that only evaluate. A new write is refused in
// maintenance mode until it is added here and in the document on purpose.
var maintenanceAllowed = []string{
	"bastionCheck", "bastionDownloads", "checkExposure", "checkPermissions", "ciConditionFromPick", "createBastionToken", "createProjectServiceAccountTechnicalToken",
	"createProjectServiceAccountTechnicalTokenSecret", "createRepositoryServiceAccountTechnicalToken", "createRepositoryServiceAccountTechnicalTokenSecret",
	"createServiceAccountTechnicalToken", "createServiceAccountTechnicalTokenSecret", "createToken", "deleteProjectServiceAccountTechnicalToken",
	"deleteRepositoryServiceAccountTechnicalToken", "deleteServiceAccountTechnicalToken", "disconnectOwnCiAccount",
	"disconnectUserCiAccount", "endOwnSession", "endOwnSessions", "endUserSessions", "evaluateCiMappings",
	"evaluateProjectCiMappings", "exchangeCiToken", "explainPermissions", "invalidateRepositoryCache", "issueScimToken", "projectCiConditionFromPick", "putSystemMaintenance", "revokeBastionToken",
	"revokeCiIssuances", "revokeCurrentToken", "revokeOwnTokens", "revokeProjectServiceAccountTokens", "revokeServiceAccountTokens",
	"revokeToken", "revokeTokenByValue", "revokeUserTokens", "rotateCurrentToken", "rotateToken", "testRepositoryUpstream", "testUpstream",
	"validatePermissionPolicy", "validateTokenScope",
	// R-REPO-014: a read of several repositories, a POST only for its body.
	"batchGetRepositories",
	// R-AUTH-049: the Ollama keys are credentials like the tokens.
	"createOllamaKey", "revokeOllamaKey",
	// The command-line login: a sign-in of a tool, which reading needs in the read-only mode too (R-AUTH-034, R-AUTH-036).
	"authorizeDevice", "exchangeDeviceCode", "verifyDeviceCode", "approveCliLogin", "denyCliLogin", "exchangeAuthorizationCode",
	// R-OPS-024: the log-level override is a diagnosis the read-only mode needs most (R-OPS-012).
	"putLogLevelOverride", "deleteLogLevelOverride",
	// R-REPO-031: the global offline switch is an incident's lever, which does not wait for the maintenance to end.
	"putProxyOffline",
	// R-OPS-047: the flush of every cache changes no stored data and is a diagnosis as well.
	"flushCaches",
	// R-OPS-024: support bundles are a diagnosis too (R-OPS-027).
	"createSupportBundle", "deleteSupportBundle",
	// R-AGENT-001: the model endpoint's test only evaluates, as the test of an upstream does.
	"testAgentEndpoint",
}

func TestR_OPS_024_OperationsAllowedInMaintenanceMode(t *testing.T) {
	doc := testDocument(t)
	var got []string
	writes := 0
	for pattern, op := range doc.ops {
		method, _, _ := strings.Cut(pattern, " ")
		if refusedInMaintenance(method) {
			writes++
		}
		if op.MaintenanceAllowed {
			got = append(got, op.ID)
			if !refusedInMaintenance(method) {
				t.Errorf("%s declares x-quader-maintenance on a method that is never refused", pattern)
			}
		}
	}
	slices.Sort(got)
	want := slices.Clone(maintenanceAllowed)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("operations allowed in maintenance mode:\n got %v\nwant %v", got, want)
	}
	if writes < 100 || len(got) >= writes/2 {
		t.Errorf("%d of %d writes are allowed: the default must be the refusal", len(got), writes)
	}
}

func TestR_OPS_024_RefusedMethods(t *testing.T) {
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		if refusedInMaintenance(m) {
			t.Errorf("%s is refused", m)
		}
	}
	for _, m := range []string{http.MethodPut, http.MethodPost, http.MethodPatch, http.MethodDelete} {
		if !refusedInMaintenance(m) {
			t.Errorf("%s is allowed", m)
		}
	}
}

func TestR_OPS_024_MaintenanceDeclarationIsValidated(t *testing.T) {
	for name, tc := range map[string]struct {
		op     map[string]any
		method string
		ok     bool
	}{
		"absent":      {map[string]any{}, "post", true},
		"allowed":     {map[string]any{"x-quader-maintenance": "allowed"}, "post", true},
		"other word":  {map[string]any{"x-quader-maintenance": "refused"}, "post", false},
		"boolean":     {map[string]any{"x-quader-maintenance": true}, "post", false},
		"on a read":   {map[string]any{"x-quader-maintenance": "allowed"}, "get", false},
		"on a delete": {map[string]any{"x-quader-maintenance": "allowed"}, "delete", true},
	} {
		if _, err := parseMaintenanceAllowed(tc.op, tc.method); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
