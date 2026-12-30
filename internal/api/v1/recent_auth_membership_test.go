package v1

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// rightsFamilies are the capabilities that decide who may do what and what is trusted: every write an operation guarded by one of
// them declares is classified below, as widening or not, so an operation of this kind cannot be added without the question being
// answered.
var rightsFamilies = map[string]bool{
	"identities:write": true, "roles:write": true, "policies:write": true, "projects:write": true, "ci:write": true,
	"security-settings:write": true, "endpoints:write": true,
}

// rightsPaths are the paths whose writes are classified too, because their capability guards much that decides nothing of the kind:
// an outbound proxy names the host every remote's traffic goes through (`settings:write`).
var rightsPaths = []string{"/api/v1/system/outbound-proxies"}

// classifiedWrite reports whether an operation is a write that must stand in rightsWidening or rightsNotWidening.
func classifiedWrite(op Operation) bool {
	method, path, _ := strings.Cut(op.Pattern, " ")
	if method == http.MethodGet {
		return false
	}
	for _, p := range rightsPaths {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return rightsFamilies[op.Requirement.Permission]
}

// rightsWidening are the writes that hand a principal more than it had (a role, a group that may carry a role or a project
// membership, a system capability, a token, an account that acts again, a project's ownership, a package's ownership), those that
// make Quader or its clients trust a signer or a key they did not trust, or name the host the remotes' traffic goes through, and those
// that open the installation (a gate, an address, an endpoint) or remove what only the trash can still holds. Each asks a session for
// a recent sign-in (R-API-007: a stolen or forgotten-open session must not be enough to widen permissions or trust).
var rightsWidening = map[string]string{
	"bindRole":                                           "binds a system role",
	"patchGroupMembers":                                  "adds a member to a group that may carry a role or a project membership",
	"patchUserGroups":                                    "adds a user to a group that may carry a role or a project membership",
	"updateGroup":                                        "a rename or a return to synchronization lets the identity provider fill the group; membersExternal off widens",
	"updateUser":                                         "a pending link hands the account to the next login that claims it; clearing external widens",
	"enableUser":                                         "the user's kept tokens and roles act again",
	"enableServiceAccount":                               "the account's kept tokens act again",
	"enableProjectServiceAccount":                        "the account's kept tokens act again",
	"enableRepositoryServiceAccount":                     "the account's kept tokens act again",
	"updateRepositoryServiceAccount":                     "an added action widens what the account's tokens may do",
	"createProject":                                      "names the first Owners and the level",
	"replaceProject":                                     "changes the project as its Owner",
	"setProjectMember":                                   "adds a member or raises a member's role",
	"setProjectVisibility":                               "raises the level of who reads the project",
	"createPermissionPolicy":                             "a policy grants or denies",
	"replacePermissionPolicy":                            "a policy grants or denies",
	"patchPermissionPolicy":                              "a policy grants or denies",
	"deletePermissionPolicy":                             "a deleted deny widens",
	"createProjectPermissionPolicy":                      "a policy grants or denies",
	"replaceProjectPermissionPolicy":                     "a policy grants or denies",
	"patchProjectPermissionPolicy":                       "a policy grants or denies",
	"deleteProjectPermissionPolicy":                      "a deleted deny widens",
	"createCiIssuer":                                     "admits the tokens of an issuer",
	"replaceCiIssuer":                                    "changes which tokens an issuer admits",
	"createCiMapping":                                    "hands CI tokens rights",
	"replaceCiMapping":                                   "changes the rights CI tokens get",
	"putCiEveryJob":                                      "hands every job of an issuer read",
	"putCiProvisioning":                                  "hands a pipeline the administration of the configuration",
	"putProjectCiProvisioning":                           "hands a pipeline the administration of the project",
	"createCiDelegation":                                 "lets a user or a group hand CI tokens rights",
	"replaceCiDelegation":                                "changes who may hand CI tokens rights, and how far",
	"createProjectCiMapping":                             "hands CI tokens rights in the project",
	"replaceProjectCiMapping":                            "changes the rights CI tokens get in the project",
	"addPackageOwner":                                    "hands a package's ownership",
	"createToken":                                        "mints a personal token",
	"createOllamaKey":                                    "registers a credential with the owner's rights",
	"rotateToken":                                        "mints the successor of a token",
	"createServiceAccountTechnicalToken":                 "mints a service account's token",
	"createServiceAccountTechnicalTokenSecret":           "mints a service account's token secret",
	"createProjectServiceAccountTechnicalToken":          "mints a service account's token",
	"createProjectServiceAccountTechnicalTokenSecret":    "mints a service account's token secret",
	"createRepositoryServiceAccountTechnicalToken":       "mints a service account's token",
	"createRepositoryServiceAccountTechnicalTokenSecret": "mints a service account's token secret",
	"createBastionToken":                                 "mints a Bastion's token",
	"updateVisibilitySettings":                           "admits public content and raises the levels projects may have",
	"updateSignatureSettings":                            "lets project Owners add trust anchors",
	"createSignatureAnchor":                              "a signer the installation did not trust counts as verified",
	"updateSignatureAnchor":                              "switches an anchor on or gives it other material",
	"createProjectSignatureAnchor":                       "a signer the project did not trust counts as verified",
	"updateProjectSignatureAnchor":                       "switches an anchor on or gives it other material",
	"deleteSignatureBlock":                               "a blocked signer counts again",
	"createSigningKey":                                   "makes the key Quader signs with next",
	"uploadSigningCertificate":                           "makes a signing identity current or announced",
	"importSigningIdentity":                              "makes a key the caller holds Quader's signing identity",
	"createOutboundProxy":                                "names a host the remotes' traffic goes through",
	"updateOutboundProxy":                                "changes the host the remotes' traffic goes through",
	"createNextSigningKey":                               "hands a repository's clients a key to trust, which the caller may hold",
	"createTerraformSigningKey":                          "hands a repository's clients a key to trust, which the caller may hold",
	"reinstateSigningKey":                                "a withheld key signs, or is announced, again",
	"deleteGroup":                                        "deleting a group that marks its members external makes them internal",
	"createExposureRule":                                 "exposes a repository's packages on an endpoint",
	"replaceExposureRule":                                "changes what an endpoint exposes",
	"patchExposureRule":                                  "changes what an endpoint exposes",
	"deleteExposureRule":                                 "takes exposure; R-EP-016 asks for every write of a rule",
	"allowBastionProject":                                "lets a project's repositories out through a Bastion",
	"updateMalwareSettings":                              "lets artifacts no scan has checked be downloaded",
	"updateDownloadLinkSettings":                         "names the address the clients fetch signed links from",
	"updateAgentSettings":                                "names the endpoint the assistant's requests go to, and who may use it",
	"putStorageSettings":                                 "keeps deletions for a shorter time, or not at all",
	"purgeTrash":                                         "removes every deleted file of the installation for good",
}

// rightsNotWidening are the other writes of rightsFamilies and rightsPaths, each with the reason it hands nobody anything, and those
// beside them that ask for no recent sign-in on purpose (Q-API-1400, Q-API-1401).
var rightsNotWidening = map[string]string{
	"testCiIssuer":                                 "fetches an unsaved issuer's keys and stores nothing",
	"unbindRole":                                   "takes a role",
	"removeProjectMember":                          "takes a membership",
	"deleteProject":                                "takes the project",
	"deleteCiIssuer":                               "takes an issuer",
	"deleteCiMapping":                              "takes a mapping",
	"deleteCiEveryJob":                             "takes the every-job mapping",
	"deleteCiProvisioning":                         "takes a provisioning choice",
	"deleteProjectCiProvisioning":                  "takes a project's provisioning choice",
	"deleteCiDelegation":                           "takes a delegation and its mappings",
	"deleteProjectCiMapping":                       "takes a mapping",
	"refreshCiIssuerKeys":                          "reads the keys of the configured issuer again",
	"createUser":                                   "a new user holds only what auto-join groups give, which carry no administration role and no project membership",
	"createGroup":                                  "a new group carries no role binding and no project membership",
	"createServiceAccount":                         "a new account holds nothing and has no token",
	"createProjectServiceAccount":                  "a new account holds nothing and has no token",
	"createRepositoryServiceAccount":               "a new account has no token; minting one asks",
	"updateServiceAccount":                         "the description only",
	"updateProjectServiceAccount":                  "the description only",
	"updateServiceAccountTechnicalToken":           "the description only",
	"updateProjectServiceAccountTechnicalToken":    "the description only",
	"updateRepositoryServiceAccountTechnicalToken": "the description only",
	"removeUserAvatar":                             "the picture only",
	"setProjectAvatar":                             "the picture only",
	"updateProjectAvatar":                          "the picture only",
	"removeProjectAvatar":                          "the picture only",
	"deleteUser":                                   "takes the user",
	"disableUser":                                  "stops the user",
	"deleteServiceAccount":                         "takes the account",
	"disableServiceAccount":                        "stops the account",
	"deleteProjectServiceAccount":                  "takes the account",
	"disableProjectServiceAccount":                 "stops the account",
	"deleteRepositoryServiceAccount":               "takes the account",
	"disableRepositoryServiceAccount":              "stops the account",
	"endUserSessions":                              "ends sessions",
	"disconnectUserCiAccount":                      "forgets an account at a CI provider, which grants nothing in Quader",
	"deleteSignatureAnchor":                        "takes an anchor",
	"deleteProjectSignatureAnchor":                 "takes an anchor",
	"createSignatureBlock":                         "takes a signer's trust, and has to be quick in an incident",
	"countSignatureImpact":                         "counts and stores nothing",
	"discardSigningKey":                            "takes the pending key",
	"removeSigningIdentity":                        "takes the current signing identity",
	"retireSigningIdentity":                        "takes a previous signing identity",
	"deleteOutboundProxy":                          "refused while a remote names the proxy; what used it as a default takes the configured path again",
	"promoteSigningKey":                            "the next key is served, or signs, since its create, which asks",
	"promoteTerraformSigningKey":                   "the next key is served, or signs, since its create, which asks",
	"retireSigningKey":                             "takes a key",
	"retireTerraformSigningKey":                    "takes a key",
	"resignTerraformSigningKey":                    "repeats a job that signs with the key in place",
	"createMalwareRelease":                         "a decision about one artifact, like a triage status: it names its reason and its withdrawal takes it back",
	"createSignatureRelease":                       "a decision about one artifact, like a triage status: it names its reason and its withdrawal takes it back",
	"deleteMalwareRelease":                         "takes a release back",
	"deleteSignatureRelease":                       "takes a release back",
	"deleteTrashItems":                             "removes named entries on paths the caller may delete anyway, recorded per file",
	"createBastion":                                "a new Bastion allows no project and has no token",
	"deleteBastion":                                "takes the Bastion",
	"removeBastionProject":                         "takes a project from the Bastion",
	"acknowledgeBastionSign":                       "closes a sign and its alert, widens nothing; the event names who did it (R-BAS-9350)",
	"putLogLevelOverride":                          "ends by itself, and is needed during a fault",
	"deleteLogLevelOverride":                       "ends an override",
	"createSupportBundle":                          "collects what the administrator reads anyway, redacted",
	"downloadSupportBundle":                        "a read, whose browser download cannot answer a 401 with a dialog",
}

// TestR_API_007_EveryWriteThatWidensAPrincipalsRightsAsksForARecentSignIn holds the class: every write guarded by a capability that
// decides who may do what or what is trusted is classified, every widening one declares x-quader-recent-auth, and the shared step refuses a session
// without a recent sign-in on each of them while a token is not asked. The document and the shared step; no service.
func TestR_API_007_EveryWriteThatWidensAPrincipalsRightsAsksForARecentSignIn(t *testing.T) {
	ops := map[string]Operation{}
	for _, op := range testDocument(t).Operations() {
		ops[op.ID] = op
	}
	t.Run("R-API-007 every write of the capabilities that decide who may do what and what is trusted is classified", func(t *testing.T) {
		for id, op := range ops {
			_, w := rightsWidening[id]
			_, n := rightsNotWidening[id]
			if w && n || classifiedWrite(op) && !w && !n {
				t.Errorf("%s (%s): classify it once, in rightsWidening or rightsNotWidening", id, op.Requirement.Permission)
			}
		}
		for _, table := range []map[string]string{rightsWidening, rightsNotWidening} {
			for id := range table {
				if _, ok := ops[id]; !ok {
					t.Errorf("%s is not an operation of the document", id)
				}
			}
		}
	})
	t.Run("R-API-007 every widening write declares x-quader-recent-auth", func(t *testing.T) {
		for id, why := range rightsWidening {
			if op, ok := ops[id]; ok && !op.RecentAuth {
				t.Errorf("%s %s and declares no x-quader-recent-auth", id, why)
			}
		}
	})
	param := regexp.MustCompile(`\{[^}]+\}`)
	path := func(pattern string) (string, string) {
		method, p, _ := strings.Cut(pattern, " ")
		p = strings.Replace(p, "{role}", "admin", 1)
		p = strings.Replace(p, "{principalRef}", "user:mallory", 1)
		return method, param.ReplaceAllString(p, "x")
	}
	hdr := map[string]string{"If-Match": `"1"`}
	stale := newSetup(t, func(o *Options) { o.Auth.Sessions = staleSessions{} }, sessionCaller)
	token := newSetup(t, func(o *Options) { o.Auth.Sessions = staleSessions{} }, tokenCaller)
	for id := range rightsWidening {
		op, ok := ops[id]
		if !ok {
			continue
		}
		method, p := path(op.Pattern)
		t.Run("R-API-007 a session without a recent sign-in is refused on "+id, func(t *testing.T) {
			w := stale.do(method, p, "{}", hdr)
			problem(t, w, http.StatusUnauthorized, "reauthentication_required")
		})
		t.Run("R-API-007 a token is not asked on "+id, func(t *testing.T) {
			if w := token.do(method, p, "{}", hdr); strings.Contains(w.Body.String(), "reauthentication_required") {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
}

// TestR_API_007_AMembershipChangeOfARoleCarryingGroupAsksForARecentSignIn: adding a user to a group that carries the role
// administrator widens exactly what binding the role does, and a session without a recent sign-in is refused on both routes as it
// is on the binding.
func TestR_API_007_AMembershipChangeOfARoleCarryingGroupAsksForARecentSignIn(t *testing.T) {
	s := newSetup(t, func(o *Options) { o.Auth.Sessions = staleSessions{} }, sessionCaller)
	for _, tc := range []struct{ name, method, path, body string }{
		{"binds the administrator role to a group", "PUT", "/api/v1/role-bindings/admin/group:platform-admins", "{}"},
		{"adds a user to the group that holds the administrator role", "PATCH", "/api/v1/groups/platform-admins/members", `{"add":["mallory"]}`},
		{"adds the group that holds the administrator role to a user", "PATCH", "/api/v1/users/mallory/groups", `{"add":["platform-admins"]}`},
	} {
		t.Run("R-API-007 a session without a recent sign-in is refused when it "+tc.name, func(t *testing.T) {
			problem(t, s.do(tc.method, tc.path, tc.body, nil), http.StatusUnauthorized, "reauthentication_required")
		})
	}
}
