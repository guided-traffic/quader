package v1

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/managed"
)

// provisioningGuard is the guard of authorization.md Q-AUTHZ-446 over the operations whose permission is a capability of the
// bundle (Q-AUTHZ-445): whatever its rights, a CI token never calls them, so none declares x-quader-ci: provisioning. The
// operations whose permission lies outside the bundle (roles:write, tokens:*, content:bypass, audit:read, …) are refused by
// the rule below the list and need no entry.
var provisioningGuard = map[string]string{
	"issueScimToken":                               "issues a credential: the SCIM token",
	"createBastionToken":                           "issues a credential: a Bastion registration's token",
	"testDownloadLink":                             "issues a credential: a download link",
	"updateServiceAccountTechnicalToken":           "changes a credential: a technical token",
	"updateProjectServiceAccountTechnicalToken":    "changes a credential: a technical token",
	"updateRepositoryServiceAccountTechnicalToken": "changes a credential: a technical token",
	"createUser":                                   "creates a local user, who has a password",
	"updateUser":                                   "changes a user: its password, its external status",
	"deleteUser":                                   "a person, not configuration",
	"disableUser":                                  "a person, not configuration",
	"enableUser":                                   "a person, not configuration",
	"patchUserGroups":                              "puts a person into groups, one of which may hold a system role",
	"removeUserAvatar":                             "a person, not configuration",
	"getProjectAvatar":                             "a person's choice of a picture, not configuration (R-API-055)",
	"setProjectAvatar":                             "a person's choice of a picture, not configuration (R-API-055)",
	"updateProjectAvatar":                          "a person's choice of a picture, not configuration (R-API-055)",
	"removeProjectAvatar":                          "a person's choice of a picture, not configuration (R-API-055)",
	"getProjectAvatarSource":                       "a person's choice of a picture, not configuration (R-API-055)",
	"getRepositoryAvatar":                          "a person's choice of a picture, not configuration (R-API-055)",
	"setRepositoryAvatar":                          "a person's choice of a picture, not configuration (R-API-055)",
	"updateRepositoryAvatar":                       "a person's choice of a picture, not configuration (R-API-055)",
	"removeRepositoryAvatar":                       "a person's choice of a picture, not configuration (R-API-055)",
	"getRepositoryAvatarSource":                    "a person's choice of a picture, not configuration (R-API-055)",
	"endUserSessions":                              "a person's sessions",
	"disconnectUserCiAccount":                      "a person's link to a CI account",
	"createCiIssuer":                               "writes a CI issuer",
	"testCiIssuer":                                 "a CI issuer's fetch",
	"replaceCiIssuer":                              "writes a CI issuer",
	"deleteCiIssuer":                               "writes a CI issuer",
	"refreshCiIssuerKeys":                          "writes a CI issuer's keys",
	"putCiProvisioning":                            "writes a provisioning choice, its own included",
	"deleteCiProvisioning":                         "writes a provisioning choice, its own included",
	"putProjectCiProvisioning":                     "writes a project's provisioning choice, its own included",
	"deleteProjectCiProvisioning":                  "writes a project's provisioning choice, its own included",
	"updateAuthSettings":                           "changes the authorization settings",
	"updateMalwareSettings":                        "switches a content check",
	"createOutboundProxy":                          "routes the installation's outbound traffic and holds a proxy's credential",
	"updateOutboundProxy":                          "routes the installation's outbound traffic and holds a proxy's credential",
	"deleteOutboundProxy":                          "routes the installation's outbound traffic",
	"createClientCertificate":                      "stores a private key every remote that names it presents to its upstream",
	"deleteClientCertificate":                      "removes a credential remotes present to their upstreams",
	"updateAgentSettings":                          "sends every assistant conversation to an endpoint and holds that endpoint's key (R-AGENT-001)",
	"testAgentEndpoint":                            "a fetch with the model endpoint's key (R-AGENT-001)",
	// The operator's levers (Q-AUTHZ-448): they run or start work on the installation instead of changing its configuration.
	"runTask":                   "starts a maintenance task: garbage collection, gc-full, secrets-reencrypt, every other one",
	"putSystemMaintenance":      "puts the installation into maintenance or takes it out",
	"rescanMalware":             "starts a malware rescan of stored content",
	"recheckDamagedBlob":        "starts a recheck of a stored blob",
	"acknowledgeStorageFinding": "settles a storage finding, the operator's triage",
	"acknowledgeBastionSign":    "settles a sign on a Bastion, the operator's triage (R-BAS-9350)",
	"putLogLevelOverride":       "raises or lowers what every replica logs, the operator's diagnosis (R-OPS-012)",
	"deleteLogLevelOverride":    "ends the operator's log-level override (R-OPS-012)",
	"putWorkerSlots":            "sets how much the running workers do at once, the operator's load lever (R-ARCH-016)",
	"putProxyOffline":           "stops or resumes every remote repository's upstream traffic, the operator's incident lever (R-REPO-031)",
}

// provisioningExtra are the operations a provisioning token is admitted on whose permission is no capability of the bundle.
var provisioningExtra = []string{"getVersion", "getJob"}

// provisioningCapability reports whether a permission is a capability of the bundle of Q-AUTHZ-445.
func provisioningCapability(permission string) bool {
	return slices.Contains(authz.ProvisioningCapabilities(), authz.Capability(permission))
}

func provisioningPrincipal(prov claims.Provisioning, admin bool) httpcaller.Principal {
	return httpcaller.Principal{
		Kind: httpcaller.KindCI, ID: "0b5c6f7e-0000-4000-8000-000000000009", Name: "gitlab/provisioning:infra",
		CI: &claims.Frozen{
			Version: claims.FrozenVersion, Issuer: "gitlab", IssuerID: "i",
			Contributions: []claims.FrozenMapping{{Ref: "ci:gitlab/provisioning:infra", ID: "m", Tier: claims.TierProvisioning, Provisioning: &prov}},
		},
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "t", Scope: &scope.Scope{Inherit: true, Admin: admin}},
	}
}

func gateCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	e, ok := errs.As(err)
	if !ok || e.Status() != http.StatusForbidden {
		t.Fatalf("the gate answers %v, want a 403", err)
	}
	return e.Code
}

// TestR_CI_040_TheGateAdmitsAProvisioningTokenOnDeclaredOperationsOnly holds the gate of Q-CI-123 over every operation of the
// document: a provisioning token whose scope holds admin passes exactly where a CI token passes and on the operations that
// declare x-quader-ci: provisioning; without admin, or without a provisioning contribution, the declaration admits nothing;
// a choice narrowed to projects passes only on its projects' operations (Q-AUTHZ-445). The declared set is the bundle's
// operations without the guard, and getVersion and getJob.
func TestR_CI_040_TheGateAdmitsAProvisioningTokenOnDeclaredOperationsOnly(t *testing.T) {
	doc := testDocument(t)
	all := provisioningPrincipal(claims.Provisioning{All: true}, true)
	noAdmin := provisioningPrincipal(claims.Provisioning{All: true}, false)
	plain := all
	plain.CI = &claims.Frozen{Version: claims.FrozenVersion, Issuer: "gitlab", IssuerID: "i"}
	web := provisioningPrincipal(claims.Provisioning{Projects: []string{"web", "team-*"}}, true)
	call := func(p httpcaller.Principal, op Operation, project string) error {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if project != "" {
			r.SetPathValue("projectKey", project)
		}
		return ciGate(r.WithContext(httpcaller.WithPrincipal(r.Context(), p)), op)
	}
	var declared, want []string
	for pattern, op := range doc.Operations() {
		q := op.Requirement
		ciAdmits := q.Public || q.Action != "" || op.CIAdmitted
		if op.CIProvisioning {
			declared = append(declared, op.ID)
		}
		if _, guarded := provisioningGuard[op.ID]; slices.Contains(provisioningExtra, op.ID) || (provisioningCapability(q.Permission) && !guarded && !ciAdmits) {
			want = append(want, op.ID)
		}
		if got := gateCode(t, call(all, op, "")); (got == "") != (ciAdmits || op.CIProvisioning) {
			t.Errorf("%s (%s): a provisioning token of every project gets %q", pattern, op.ID, got)
		}
		for name, p := range map[string]httpcaller.Principal{"without admin": noAdmin, "without a provisioning contribution": plain} {
			if got := gateCode(t, call(p, op, "web")); (got == "") != ciAdmits {
				t.Errorf("%s (%s): a CI token %s gets %q", pattern, op.ID, name, got)
			}
		}
		if !op.CIProvisioning || ciAdmits {
			continue
		}
		if strings.Contains(pattern, "{projectKey}") {
			if got := gateCode(t, call(web, op, "team-a")); got != "" {
				t.Errorf("%s (%s): a choice of web and team-* is refused %q in team-a", pattern, op.ID, got)
			}
			if got := gateCode(t, call(web, op, "shop")); got != errs.CodeCITokenRestricted {
				t.Errorf("%s (%s): a choice of web and team-* gets %q in shop, want ci_token_restricted", pattern, op.ID, got)
			}
			continue
		}
		got := gateCode(t, call(web, op, ""))
		if unbound := provisioningUnbound(op.ID); (got == "") != unbound {
			t.Errorf("%s (%s): a choice of projects gets %q on an operation of no project", pattern, op.ID, got)
		}
	}
	sort.Strings(declared)
	sort.Strings(want)
	if !slices.Equal(declared, want) {
		t.Errorf("the operations that declare x-quader-ci: provisioning differ from the bundle's without the guard:\n got %v\nwant %v", declared, want)
	}
}

// TestR_TFP_013_TheAnswerNamesTheCallersChoice: the answer to a request whose writes mark names the choice in the provider's header,
// so that a read tells the provider that its write would mark the object; no other caller's answer carries the header, and a choice
// narrowed to projects is no writer of the installation's theme, which it may read like anybody.
func TestR_TFP_013_TheAnswerNamesTheCallersChoice(t *testing.T) {
	all := provisioningPrincipal(claims.Provisioning{All: true}, true)
	web := provisioningPrincipal(claims.Provisioning{Projects: []string{"web"}}, true)
	for _, c := range []struct {
		name, header, op, project string
		caller                    httpcaller.Principal
		marks                     bool
	}{
		{name: "the provider with the choice's token", header: managed.HeaderTerraform, caller: all, op: "getSystemTheme", marks: true},
		{name: "a script of the pipeline", caller: all, op: "getSystemTheme"},
		{name: "a token without admin", header: managed.HeaderTerraform, caller: provisioningPrincipal(claims.Provisioning{All: true}, false), op: "getSystemTheme"},
		{name: "a person with the header", header: managed.HeaderTerraform, caller: httpcaller.Principal{Kind: "user", ID: "u", Name: "olga"}, op: "getSystemTheme"},
		{name: "a narrowed choice in its project", header: managed.HeaderTerraform, caller: web, op: "getProject", project: "web", marks: true},
		{name: "a narrowed choice in another project", header: managed.HeaderTerraform, caller: web, op: "getProject", project: "ops"},
		{name: "a narrowed choice at the theme", header: managed.HeaderTerraform, caller: web, op: "getSystemTheme"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if c.header != "" {
			r.Header.Set(managed.Header, c.header)
		}
		if c.project != "" {
			r.SetPathValue("projectKey", c.project)
		}
		w := httptest.NewRecorder()
		_, writes := managed.WriterFrom(markingWriter(w, r.WithContext(httpcaller.WithPrincipal(r.Context(), c.caller)), Operation{ID: c.op}).Context())
		want := ""
		if c.marks {
			want = "ci:gitlab/provisioning:infra"
		}
		if got := w.Header().Get(managed.Header); got != want || writes != c.marks {
			t.Errorf("%s: the answer names %q and its writes mark: %v; want %q", c.name, got, writes, want)
		}
	}
}

// TestR_CI_040_NoGuardedOperationDeclaresProvisioning holds the guard of Q-AUTHZ-446 over the declarations: no operation of the
// list, none whose permission is outside the bundle (a role binding, a token, content:bypass, the audit) and no write of
// the provisioning choices declares x-quader-ci: provisioning; every operation of the list exists.
func TestR_CI_040_NoGuardedOperationDeclaresProvisioning(t *testing.T) {
	doc := testDocument(t)
	seen := map[string]bool{}
	for pattern, op := range doc.Operations() {
		seen[op.ID] = true
		if !op.CIProvisioning {
			continue
		}
		if why, ok := provisioningGuard[op.ID]; ok {
			t.Errorf("%s (%s) declares x-quader-ci: provisioning but is guarded: %s", pattern, op.ID, why)
		}
		if p := op.Requirement.Permission; !provisioningCapability(p) && !slices.Contains(provisioningExtra, op.ID) {
			t.Errorf("%s (%s) declares x-quader-ci: provisioning with the permission %q outside the bundle", pattern, op.ID, p)
		}
		if strings.Contains(pattern, "/provisioning") && !strings.HasPrefix(pattern, "GET ") {
			t.Errorf("%s (%s): a write of a provisioning choice declares x-quader-ci: provisioning", pattern, op.ID)
		}
	}
	for id := range provisioningGuard {
		if !seen[id] {
			t.Errorf("the guard names %s, which is no operation", id)
		}
	}
	for _, c := range []authz.Capability{authz.RolesWrite, authz.ContentBypass, authz.ContentMetadataRead, authz.TokensRead, authz.TokensRevoke, authz.SecuritySettingsWrite, authz.AuditRead} {
		if provisioningCapability(string(c)) {
			t.Errorf("the bundle holds %s", c)
		}
	}
}

// idempotencyExempt are the creates (POST answering 201) that take no Idempotency-Key, each with the reason (R-API-014,
// Q-API-506). A create that is not listed declares x-quader-idempotency-key and the shared parameter.
var idempotencyExempt = map[string]string{
	"createScimUser":  "the SCIM protocol (RFC 7644), whose client is the identity provider and sends no Idempotency-Key",
	"createScimGroup": "the SCIM protocol (RFC 7644), whose client is the identity provider and sends no Idempotency-Key",
	// Not built yet (Q-API-506): the operations below have no create in the caller's transaction. A client that retries one
	// after an ambiguous failure reads first or meets the 409 of the name it created.
	"rotateCurrentToken":           notBuilt,
	"issueScimToken":               notBuilt,
	"connectOwnCiAccount":          notBuilt,
	"createFileLink":               notBuilt,
	"createUploadToken":            notBuilt,
	"createCiDelegation":           notBuilt,
	"createBastion":                notBuilt,
	"createMalwareRelease":         notBuilt,
	"createSignatureAnchor":        notBuilt,
	"createProjectSignatureAnchor": notBuilt,
	"createSignatureBlock":         notBuilt,
	"createSignatureRelease":       notBuilt,
	"createSigningKey":             notBuilt,
	"importSigningIdentity":        notBuilt,
	"createNextSigningKey":         notBuilt,
	"createTerraformSigningKey":    notBuilt,
	"addAnsibleVersionSignature":   notBuilt,
}

const notBuilt = "not built yet: the service has no create in the caller's transaction (Q-API-506)"

// TestR_API_014_EveryCreateTakesAnIdempotencyKey holds the declaration side of R-API-014: every create of the management API
// (a POST that answers 201) declares x-quader-idempotency-key: optional with the shared IdempotencyKey parameter, or is on the
// exempt list with its reason; nothing on the list is idempotent already.
func TestR_API_014_EveryCreateTakesAnIdempotencyKey(t *testing.T) {
	type operation struct {
		OperationID string           `yaml:"operationId"`
		Idempotency string           `yaml:"x-quader-idempotency-key"`
		Parameters  []map[string]any `yaml:"parameters"`
		Responses   map[string]any   `yaml:"responses"`
	}
	var tree struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	decodeEmbedded(t, &tree)
	seen := map[string]bool{}
	for path, item := range tree.Paths {
		node, ok := item["post"]
		if !ok {
			continue
		}
		var op operation
		if err := node.Decode(&op); err != nil {
			t.Fatal(err)
		}
		if op.Responses["201"] == nil {
			continue
		}
		seen[op.OperationID] = true
		ref := slices.ContainsFunc(op.Parameters, func(p map[string]any) bool { return p["$ref"] == "#/components/parameters/IdempotencyKey" })
		_, exempt := idempotencyExempt[op.OperationID]
		switch {
		case exempt && (op.Idempotency != "" || ref):
			t.Errorf("POST %s (%s) is exempt but declares the Idempotency-Key", path, op.OperationID)
		case !exempt && (op.Idempotency != "optional" || !ref):
			t.Errorf("POST %s (%s) creates without x-quader-idempotency-key: optional and the shared IdempotencyKey parameter", path, op.OperationID)
		}
	}
	for id := range idempotencyExempt {
		if !seen[id] {
			t.Errorf("the exempt list names %s, which is no create", id)
		}
	}
}
