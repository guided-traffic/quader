package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// staleSessions resolves every cookie to a session without a recent
// authentication: the zero Info was never authenticated on this replica.
type staleSessions struct{ SessionService }

func (staleSessions) Validate(context.Context, string) (session.Info, error) {
	return session.Info{}, nil
}

func sessionCaller(*http.Request) (httpcaller.Principal, error) {
	return httpcaller.Principal{
		Kind: httpcaller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "alice",
		Credential: httpcaller.Credential{Method: httpcaller.MethodSession},
	}, nil
}

func tokenCaller(*http.Request) (httpcaller.Principal, error) {
	return httpcaller.Principal{
		Kind: httpcaller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "alice",
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11"},
	}, nil
}

// recentAuthOperations is the table of R-API-007 as far as the operations exist
// in this build. The configuration-as-code row joins when its operation does; the CI identity
// rows are the issuer and mapping writes.
var recentAuthOperations = []string{
	"addPackageOwner", "bindRole", "createBastionToken", "createCiIssuer", "createCiMapping", "createProjectCiMapping",
	"createExposureRule", "createPermissionPolicy", "createProjectPermissionPolicy", "createProjectServiceAccountTechnicalToken",
	"createProjectServiceAccountTechnicalTokenSecret", "createRepositoryServiceAccountTechnicalToken", "createRepositoryServiceAccountTechnicalTokenSecret",
	"createServiceAccountTechnicalToken", "createServiceAccountTechnicalTokenSecret", "createToken",
	// R-AUTH-049: an Ollama key is a credential with the owner's rights, like a personal token.
	"createOllamaKey",
	// R-AUTH-039: the SCIM connector's token from the settings page.
	"issueScimToken",
	// R-CI-023: the delegations of CI mappings.
	"createCiDelegation", "replaceCiDelegation", "deleteCiDelegation",
	"deleteCiIssuer", "deleteCiMapping", "deleteProjectCiMapping", "deleteProjectPermissionPolicy", "putCiEveryJob", "deleteCiEveryJob",
	// R-CI-040: the provisioning choices.
	"putCiProvisioning", "deleteCiProvisioning",
	// R-CI-041: a project's provisioning choices.
	"putProjectCiProvisioning", "deleteProjectCiProvisioning",
	"deleteExposureRule", "deletePermissionPolicy", "deleteProject", "deleteRepository", "batchDeleteRepositories", "moveRepository", "patchExposureRule", "patchPermissionPolicy", "patchProjectPermissionPolicy",
	"putRepositoryClaims", "removePackageOwner", "removeProjectMember", "replaceCiIssuer", "replaceCiMapping", "replaceProjectCiMapping", "replaceExposureRule",
	"replacePermissionPolicy", "replaceProjectPermissionPolicy", "replaceProject", "rotateToken", "setProjectMember", "unbindRole", "updateAuthSettings",
	"setProjectVisibility", "updateVisibilitySettings", "updateLimitSettings",
	// R-SIG-019: the switch for project trust anchors, R-AUTHZ-037's rule.
	"updateSignatureSettings",
	// R-SIG-055: every write of Quader's signing identity.
	"createSigningKey", "uploadSigningCertificate", "importSigningIdentity", "discardSigningKey", "removeSigningIdentity", "retireSigningIdentity",
	// R-SIG-021: what makes a signer count as verified, or count again.
	"createSignatureAnchor", "updateSignatureAnchor", "createProjectSignatureAnchor", "updateProjectSignatureAnchor", "deleteSignatureBlock",
	// R-REPO-037: the proxy the remotes' traffic goes through.
	"createOutboundProxy", "updateOutboundProxy",
	// R-REPO-080, R-TF-021: the next key a repository's clients trust.
	"createNextSigningKey", "createTerraformSigningKey",
	// R-REPO-080: a withheld key signs, or is announced, again.
	"reinstateSigningKey",
	// R-MAL-019, R-STOR-014, R-AGENT-001: what lets unchecked content through, and where a download or the assistant's requests go.
	"updateMalwareSettings", "updateDownloadLinkSettings", "updateAgentSettings",
	// R-STOR-022, R-STOR-023: whether and how long deletions are kept, and emptying the trash can for the installation.
	"putStorageSettings", "purgeTrash",
	// R-BAS-134: a project whose repositories may be distributed through a Bastion.
	"allowBastionProject",
	// R-REPO-073: the address and the account of a well-known repository; raising its level asks inside the write.
	"setUpstreamRepositoryAddress", "resetUpstreamRepositoryAddress", "setUpstreamRepositoryAccount", "removeUpstreamRepositoryAccount",
	// The writes that widen what a principal may do through a group, an identity link, an enabled account or a new project's
	// owners (rightsWidening of recent_auth_membership_test.go).
	"patchGroupMembers", "patchUserGroups", "updateGroup", "deleteGroup", "updateUser", "enableUser", "enableServiceAccount",
	"enableProjectServiceAccount", "enableRepositoryServiceAccount", "updateRepositoryServiceAccount", "createProject",
	// R-AUTH-034, R-AUTH-036: the decision of a command-line login, whose approval mints a token of the approver.
	"approveCliLogin", "denyCliLogin",
	// R-API-088: making a link and showing it again hand out a credential that reads a file.
	"createFileLink", "revealFileLink",
}

func TestR_API_007_DocumentDeclaresRecentAuth(t *testing.T) {
	sort.Strings(recentAuthOperations)
	doc := testDocument(t)
	t.Run("R-API-007 exactly the operations of the table declare x-quader-recent-auth", func(t *testing.T) {
		var got []string
		for _, op := range doc.Operations() {
			if op.RecentAuth {
				got = append(got, op.ID)
			}
		}
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(recentAuthOperations, ",") {
			t.Fatalf("declared:\n%v\nwant:\n%v", got, recentAuthOperations)
		}
	})
	t.Run("R-API-007 x-quader-recent-auth: false is refused at load", func(t *testing.T) {
		raw := strings.Replace(string(EmbeddedYAML()), "x-quader-recent-auth: true", "x-quader-recent-auth: false", 1)
		if _, err := LoadDocument([]byte(raw)); err == nil || !strings.Contains(err.Error(), "x-quader-recent-auth") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestR_API_007_SharedStepEnforcesRecentAuth(t *testing.T) {
	withSessions := func(o *Options) { o.Auth.Sessions = staleSessions{} }
	call := func(s setup, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, req)
		return w
	}
	problemCode := func(t *testing.T, w *httptest.ResponseRecorder) string {
		t.Helper()
		var p struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatalf("body %q: %v", w.Body.String(), err)
		}
		return p.Code
	}
	cases := []struct{ name, method, path string }{
		{"creating a token", "POST", "/api/v1/tokens"},
		{"changing authentication settings", "PATCH", "/api/v1/settings/auth"},
		{"deleting a permission policy", "DELETE", "/api/v1/permission-policies/p"},
		{"binding a role", "PUT", "/api/v1/role-bindings/admin/user:alice"},
		{"deleting a repository", "DELETE", "/api/v1/projects/it/repositories/npm-old"},
		{"deleting an exposure rule", "DELETE", "/api/v1/endpoints/default/exposure-rules/r"},
	}
	for _, tc := range cases {
		t.Run("R-API-007 a session without a recent sign-in is refused on "+tc.name, func(t *testing.T) {
			s := newSetup(t, withSessions, sessionCaller)
			w := call(s, tc.method, tc.path, "{}")
			if w.Code != 401 || problemCode(t, w) != "reauthentication_required" {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
		t.Run("R-API-007 a token is not asked on "+tc.name, func(t *testing.T) {
			s := newSetup(t, withSessions, tokenCaller)
			if w := call(s, tc.method, tc.path, "{}"); w.Code == 401 {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	t.Run("R-API-007 the permission is decided first: a caller who may not act gets 403", func(t *testing.T) {
		s := newSetup(t, func(o *Options) {
			withSessions(o)
			o.Access = accessFunc(func(context.Context, string) error { return errs.E(errs.Forbidden, errs.CodeForbidden, "no") })
		}, sessionCaller)
		if w := call(s, "DELETE", "/api/v1/projects/it/repositories/npm-old", ""); w.Code != 403 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})
	t.Run("R-API-007 an operation that does not declare it is not asked", func(t *testing.T) {
		s := newSetup(t, withSessions, sessionCaller)
		if w := call(s, "GET", "/api/v1/tokens", ""); w.Code == 401 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})
	t.Run("R-API-007 a replica without a session store refuses with 503, not an unchecked pass", func(t *testing.T) {
		s := newSetup(t, nil, sessionCaller)
		if w := call(s, "POST", "/api/v1/tokens", "{}"); w.Code != 503 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})
}
