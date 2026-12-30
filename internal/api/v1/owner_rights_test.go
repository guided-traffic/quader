package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// ownerRightsOperations are the operations on the caller's own account that declare x-quader-owner-rights: required
// (R-API-021, Q-API-214).
var ownerRightsOperations = []string{
	"browseCiBranches", "browseCiEnvironments", "browseCiRepositories", "browseCiTenants",
	"connectOwnCiAccount", "disconnectOwnCiAccount", "endOwnSession", "endOwnSessions", "getOwnAvatar", "getOwnAvatarSource",
	"listOwnCiAccounts", "listOwnCiProviders", "listOwnSessions", "removeAvatar", "revokeOwnTokens", "setAvatar", "updateAvatar",
	"updatePreferences",
}

// ownerRightsExempt are the operations with an unsafe method that admit every authenticated caller and do not declare
// x-quader-owner-rights, each with what bounds a token whose scope does not inherit its owner's rights there instead. A new
// such operation either declares the attribute or is added here with its reason, read in its handler.
// scimRule is why the SCIM routes need no owner rule.
const scimRule = "only a token of the SCIM connector reaches the handler, which refuses every other credential (scim.Service.caller); the connector holds no grant, so a narrowed scope has nothing to narrow (R-AUTH-039, Q-AUTH-660)"

var ownerRightsExempt = map[string]string{
	// R-AUTH-039: the SCIM routes.
	"createScimUser":   scimRule,
	"replaceScimUser":  scimRule,
	"patchScimUser":    scimRule,
	"deleteScimUser":   scimRule,
	"createScimGroup":  scimRule,
	"replaceScimGroup": scimRule,
	"patchScimGroup":   scimRule,
	"deleteScimGroup":  scimRule,
	// The command-line login (R-AUTH-034, R-AUTH-036): the token an approval mints belongs to the person in the browser.
	"approveCliLogin":  "the handler takes a UI session only (403 session_required) before anything is read, so no token decides a login",
	"denyCliLogin":     "the handler takes a UI session only (403 session_required) before anything is read, so no token decides a login",
	"verifyDeviceCode": "the handler takes a UI session only (403 session_required) before a user code is read or counted",
	"putDebCoordinates": "decides deploy for every added coordinate and delete for every removed one on the file's package, with the request's " +
		"subject and scope, through the decision point (R-DEB-004, R-DEB-009)",
	"addPackageOwner": "the ownership service decides on the request's subject: manage on the name and content:bypass through the " +
		"decision point with the scope, and the owner path for a token that does not inherit only where its scope lists manage on " +
		"the name (scopeReachesName, Q-AUTHZ-240)",
	"removePackageOwner": "as addPackageOwner",
	"setPackageDeprecation": "the format decides deploy on the package with the request's subject and scope through the decision point, " +
		"and npm's and NuGet's ownership of the name, as a protocol write of its own does (R-API-085)",
	"clearPackageDeprecation": "as setPackageDeprecation",
	"copyContent": "the files service decides read (delete for a move) on every source item and deploy, and overwrite where asked, on every " +
		"target path with the request's subject and scope through the decision point (R-STOR-019)",
	"moveContent":        "as copyContent",
	"copyPackageVersion": "as copyContent, on the version's items and their target paths (R-STOR-119)",
	// >>> M8-P2 trash can
	"restoreTrash": "the files service decides deploy and delete on every entry's path with the request's subject and scope through " +
		"the decision point (R-STOR-023)",
	"deleteTrashItems": "the files service decides delete or manage on every entry's path with the request's subject and scope " +
		"through the decision point (R-STOR-023)",
	// <<< M8-P2 trash can
	"setPackageYank": "the format decides deploy on the package with the request's subject and scope through the decision point, as a " +
		"protocol write of its own does (R-API-085)",
	"clearPackageYank": "as setPackageYank",
	"cancelJob": "settings:write through the decision point, with the scope; the starter's path admits a session and an " +
		"inheriting token only (mayCancel, Q-API-215)",
	"checkPermissions": "computes the answers for the presenting credential, its scope included; writes nothing",
	"explainPermissions": "explains the presenting credential, or another principal or token for a holder of policies:read and " +
		"identities:read (tokens:read for a token) through the decision point, the scope included; writes nothing (R-AUTHZ-024)",
	"validatePermissionPolicy":                 "validates a policy document for a caller the decision point admits (mayValidate); writes nothing",
	"validateTokenScope":                       "answers the warnings of a token scope from the installed index; writes nothing and grants nothing",
	"createToken":                              "the derivation rule (R-AUTH-027): the new token is derived from the presenting one, within its scope and expiry",
	"createOllamaKey":                          "the derivation rule (R-AUTH-027, R-AUTH-049): the key is derived from the presenting personal token, within its scope and expiry",
	"revokeOllamaKey":                          "the line of a narrowed token, as revokeToken (loadVisible, R-AUTH-029, Q-AUTH-199)",
	"createServiceAccountTechnicalToken":       "an administrator through the decision point, or a token of the account under the derivation rule (R-AUTH-027, R-AUTH-045)",
	"createServiceAccountTechnicalTokenSecret": "an administrator through the decision point, or a token of the account under the derivation rule (R-AUTH-027, R-AUTH-045)",
	"createProjectServiceAccountTechnicalToken": "an administrator or an Owner of the project through the decision point, or a token of the account under " +
		"the derivation rule (R-AUTH-027, R-AUTH-045)",
	"createProjectServiceAccountTechnicalTokenSecret": "an administrator or an Owner of the project through the decision point, or a token of the " +
		"account under the derivation rule (R-AUTH-027, R-AUTH-045)",
	"createRepositoryServiceAccountTechnicalToken": "an administrator or an Owner of the repository's project through the decision point, or a token of " +
		"the account under the derivation rule (R-AUTH-027, R-AUTH-046)",
	"createRepositoryServiceAccountTechnicalTokenSecret": "an administrator or an Owner of the repository's project through the decision point, or a " +
		"token of the account under the derivation rule (R-AUTH-027, R-AUTH-046)",
	"revokeToken": "the line of a narrowed token (R-AUTH-029, Q-AUTH-199): by ownership it sees and revokes only itself and its " +
		"line, another token of its owner is a 404 to it; beyond that tokens:revoke through the decision point or an Owner of the " +
		"account's project",
	"revokeCurrentToken": "acts on the presenting token itself (R-AUTH-029)",
	"rotateToken": "the line of a narrowed token and the derivation rule (R-AUTH-030, Q-AUTH-199): it rotates only itself and its " +
		"line, and the successor stays within the presenting token's scope and expiry; or, for a service-account token, an " +
		"administrator through the decision point with the scope (a narrowed token only with admin: true), whose rotation has no " +
		"parent and so no derivation limits, as an administrator's session (rotationParent)",
	"rotateCurrentToken":  "acts on the presenting token itself, only if it was created selfRotatable (R-AUTH-030)",
	"runRepositoryMirror": "repositories:write-config or an Owner of the project, both through the decision point with the scope",
	"putDeliveryRule":     "manage on the repository or the role admin, through the decision point with the scope (R-CUR-005)",
	"deleteDeliveryRule":  "manage on the repository or the role admin, through the decision point with the scope (R-CUR-005)",
	// The cleanup rules of a repository (cleanup_api.go, R-STOR-037): manage and delete on the repository, which the role admin holds,
	// through the decision point with the scope (cleanupRepo); a run's stop on its rule's repository or the role admin (cleanupRun); a
	// mark's keep delete on the marked version (cleanupDecideKeep).
	"createRepositoryCleanupRule":          "manage and delete on the repository through the decision point with the scope (R-STOR-037)",
	"previewRepositoryCleanupRule":         "manage and delete on the repository through the decision point with the scope, as a create (Q-STOR-554)",
	"replaceRepositoryCleanupRule":         "manage and delete on the repository through the decision point with the scope (R-STOR-037)",
	"deleteRepositoryCleanupRule":          "manage and delete on the repository through the decision point with the scope (R-STOR-037)",
	"runRepositoryCleanupRule":             "manage and delete on the repository through the decision point with the scope (R-STOR-041)",
	"executeRepositoryCleanupRule":         "manage and delete on the repository through the decision point with the scope (R-STOR-041)",
	"deleteRepositoryCleanupRuleException": "manage and delete on the repository through the decision point with the scope (R-STOR-041)",
	"stopCleanupRun":                       "manage and delete on the run's repository, or the role admin, through the decision point with the scope (R-STOR-041)",
	"keepCleanupMark":                      "delete on the marked version through the decision point with the scope (R-STOR-041)",
	"checkDeliveryRules":                   "a question that writes nothing: read on the repository through the decision point with the scope (R-CUR-005)",
	"switchDeliveryRule":                   "manage on the repository or the role admin, through the decision point with the scope (R-CUR-005, R-CUR-024)",
	"allowStoredPackages":                  "manage on the repository or the role admin, through the decision point with the scope (R-CUR-005, R-CUR-025)",
	"revokeBastionToken":                   "endpoints:write or tokens:revoke through the decision point, with the scope (requireAny)",
	"updateBastion": "limits:write for the member limits and endpoints:write for every other member through the decision point, with " +
		"the scope (bastionPatchAllowed, Q-BAS-325)",
	// >>> T-24 catalogue
	"evaluateUpstreamVulnerabilities": "a question that writes nothing: read on the repository through the decision point with the scope " +
		"(catalogueSetup, R-CUR-005)",
	// <<< T-24 catalogue
	// >>> T-24 downloads
	"previewRemoteDownload": "read and the populate right, or manage, through the decision point with the scope (mayStart, " +
		"remote-curation.md R-CUR-005); nothing is written",
	"startRemoteDownload": "read and the populate right, or manage, through the decision point with the scope (mayStart, R-CUR-005)",
	"retryRemoteDownload": "manage, or the right a start of the row asks (the populate right on a delivered version) of its starter " +
		"or on a probe's or a client's row, through the decision point with the scope (mayActOnRow, R-CUR-005)",
	"cancelRemoteDownload": "the starter of the row, manage, or the populate right on a probe's or a client's row, through the decision " +
		"point with the scope (mayActOnRow, R-CUR-005)",
	"retryRemoteDownloads":     "manage through the decision point with the scope (R-CUR-005)",
	"cancelRemoteDownloadBulk": "the starter of the bulk or manage through the decision point with the scope (R-CUR-005)",
	"createRemoteDownloadSync": "manage through the decision point with the scope (R-CUR-005, R-CUR-027)",
	"runRemoteDownloadSync":    "manage through the decision point with the scope (R-CUR-005, R-CUR-027)",
	"pauseRemoteDownloadSync":  "manage through the decision point with the scope (R-CUR-005, R-CUR-027)",
	"resumeRemoteDownloadSync": "manage through the decision point with the scope (R-CUR-005, R-CUR-027)",
	"updateRemoteDownloadSync": "manage through the decision point with the scope (R-CUR-005, R-CUR-027)",
	"deleteRemoteDownloadSync": "manage through the decision point with the scope (R-CUR-005, R-CUR-027)",
	// <<< T-24 downloads
	// >>> T-24 requests
	"askDeliveryRequest": "read on the repository and of the artifact asked for, and no manage, through the decision point with the scope " +
		"(requestSetup, readsSubject, R-CUR-005); " +
		"the examination it starts is charged to the caller's budget",
	"allowDeliveryRequest":    "manage on the repository or the role admin, through the decision point with the scope (requestDecider, R-CUR-005)",
	"declineDeliveryRequest":  "as allowDeliveryRequest",
	"discardExaminations":     "as allowDeliveryRequest",
	"withdrawDeliveryRequest": "read on the repository through the decision point with the scope; it takes out only the caller's own ask",
	// <<< T-24 requests
}

// ownerRightsReads are the authenticated reads (GET) that do not declare x-quader-owner-rights, each with why a token whose
// scope does not inherit its owner's rights may call it: what it returns is the credential's own, is filtered with the
// token's scope, or holds nothing of the owner's account. A new authenticated read either declares the attribute or is
// added here with its reason, read in its handler; listOwnSessions declares it.
var ownerRightsReads = map[string]string{
	// R-AUTH-039: the SCIM routes.
	"getScimServiceProviderConfig": scimRule,
	"listScimResourceTypes":        scimRule,
	"listScimSchemas":              scimRule,
	"listScimUsers":                scimRule,
	"getScimUser":                  scimRule,
	"listScimGroups":               scimRule,
	"getScimGroup":                 scimRule,
	"listCiProfiles":               "the profiles of the CI systems, product data that is the same for every caller and holds nothing of the owner's account (R-CI-031)",
	"getMyUsage":                   "the own subject's consumption and limits, which the download limits charge to the principal whatever the credential (R-LIM-029, Q-LIM-18)",
	"getMyLimits":                  "the rule that applies to the own subject on a repository the caller can read (R-LIM-035)",
	"getCurrentUser":               "the own user record, which the credential may know about its principal and the UI of a restricted token needs (Q-API-214)",
	"getPreferences":               "the own UI preferences, read only; the UI of a restricted token needs them (Q-API-214)",
	"getWhoami":                    "the principal and the presenting credential itself (R-AUTH-028)",
	"getAuthzMe":                   "the capabilities and memberships the decision point computes for the presenting credential, its scope included (R-AUTHZ-022)",
	"getCurrentToken":              "the presenting token itself (R-AUTH-028)",
	"getAuthzEffective": "policies:read or manage on the coordinate through the decision point, the token's scope included; it names who " +
		"holds actions on a coordinate and holds nothing of the owner's account (R-AUTHZ-024)",
	"getCliLogin": "a command-line login by its public ID, which holds nothing of the caller's account; the handler takes a UI session " +
		"only (R-AUTH-034)",
	"getSystemMaintenance": "the installation's maintenance mode, which holds nothing of the owner's account; every client that is refused a " +
		"write reads it to learn why (R-OPS-024)",
	"listOllamaKeys": "a narrowed token lists only the keys of its line, those derived from it (ListFilter.Line, Q-AUTH-199)",
	"listTokens": "a narrowed token lists only its line, itself and the tokens derived from it or from its rotation predecessors; " +
		"more only with tokens:read through the decision point (ListFilter.Line, Q-AUTH-199)",
	"getToken": "a narrowed token sees only its line; any other token of its owner is a 404 unless tokens:read admits it " +
		"(inLine in visible, Q-AUTH-199)",
	"getJob": "settings:read through the decision point, or the starter's own job; the read stays open so a token polls the run " +
		"it started (visibleJobs, Q-API-215)",
	"listJobs":                     "as getJob (visibleJobs, Q-API-215)",
	"listOwnedPackages":            "policies:read through the decision point, or the caller's own identity, then filtered to the repositories the subject reads with its scope (OwnedBy, ReadableOn)",
	"listRoles":                    "the fixed catalogue of the system roles; nothing of an account",
	"getVersion":                   "the build facts of the replica; nothing of an account",
	"getUserAvatarImage":           "an image by its digest, readable by every authenticated caller (Q-AUTH-195); nothing of the caller's account",
	"getRepositoryMirror":          "decided through the decision point with the scope (requireMirrorReader)",
	"listRepositoryMirrorFailures": "as getRepositoryMirror (requireMirrorReader, R-REPO-086)",
	"listRepositoryMirrorSkipped":  "as getRepositoryMirror (requireMirrorReader, Q-REPO-69110)",
	"getBastion": "endpoints:read or limits:read through the decision point with the scope (GetBastion, R-BAS-093); nothing of the " +
		"caller's account",
	"listDeliveryRules": "decided through the decision point with the scope (requireRuleReader, R-CUR-005)",
	// >>> M8-P2 trash can
	"listTrashOperations": "each deletion decided on its path (deploy or manage) through the decision point with the scope (R-STOR-022, " +
		"R-STOR-023); nothing of the caller's account",
	"listTrashItems":   "as listTrashOperations, on each entry's path",
	"getTrashSettings": "the installation's two trash settings, the same for every caller (Q-API-539); nothing of the caller's account",
	// <<< M8-P2 trash can
	// The cleanup rules (cleanup_api.go): manage on the repository, or the role admin for a run of no repository's rule, through the
	// decision point with the scope; nothing of the caller's account.
	"listRepositoryCleanupRules":          "manage on the repository through the decision point with the scope (R-STOR-037)",
	"getRepositoryCleanupRule":            "manage on the repository through the decision point with the scope (R-STOR-037)",
	"listRepositoryCleanupRuleRuns":       "manage on the repository through the decision point with the scope (R-STOR-042)",
	"listRepositoryCleanupRuleMarks":      "manage on the repository through the decision point with the scope (R-STOR-041)",
	"listRepositoryCleanupRuleExceptions": "manage on the repository through the decision point with the scope (R-STOR-041)",
	"getCleanupRun":                       "manage on the run's repository, or the role admin, through the decision point with the scope (R-STOR-042)",
	"listCleanupRunItems":                 "manage on the run's repository, or the role admin, through the decision point with the scope (R-STOR-042)",
	"getCleanupRunReport":                 "manage on the run's repository, or the role admin, through the decision point with the scope (R-STOR-042)",
	"getDeliveryRulesSummary": "decided through the decision point with the scope (readerOrModeWriter: a reader of the rules or a writer " +
		"of the configuration, R-CUR-005, R-CUR-025)",
	// >>> T-24 downloads
	"listRemoteDownloads":     "read on the repository through the decision point with the scope (downloadSetup, R-CUR-005)",
	"getRemoteDownload":       "as listRemoteDownloads",
	"getRemoteDownloadBulk":   "as listRemoteDownloads",
	"listRemoteDownloadBulks": "as listRemoteDownloads",
	"listRemoteDownloadSyncs": "as listRemoteDownloads",
	// <<< T-24 downloads
	// >>> T-24 requests
	"listDeliveryRequests": "read on the repository through the decision point with the scope (requestSetup, R-CUR-005); a caller " +
		"without manage sees only the entries it asks in",
	// <<< T-24 requests
	// >>> T-24 catalogue
	"getUpstreamCatalogue":    "read on the repository through the decision point with the scope (catalogueSetup, R-CUR-005)",
	"searchUpstreamCatalogue": "as getUpstreamCatalogue",
	"listUpstreamLevel":       "as getUpstreamCatalogue",
	"getUpstreamPackage":      "as getUpstreamCatalogue",
	"getUpstreamReadme":       "as getUpstreamCatalogue",
	// <<< T-24 catalogue
	"listCacheEntries":            "decided through the decision point with the scope (requireCacheReader)",
	"getVulnerabilitySummary":     "counts over the repositories the read scope of the decision point admits for the subject, scope included (vulnCaller, ReadScopeOn)",
	"getVulnerabilityTrend":       "as getVulnerabilitySummary",
	"listVulnerabilityFindings":   "as getVulnerabilitySummary",
	"getVulnerabilityFinding":     "as getVulnerabilitySummary; a finding outside the read scope is a 404",
	"exportVulnerabilityFindings": "as getVulnerabilitySummary",
	"getMalwareSwitch":            "malware.enabled and the installation's switch: nothing of the owner's account (Q-MAL-45)",
	"getDownloadLinkSwitch":       "the installation's switch of the signed links and the formats it reaches: nothing of the owner's account (Q-API-400)",
	"listMalwareFinds":            "the finds the read scope of the decision point admits for the subject, scope included, item by item (malwareScopeOf, R-MAL-022)",
	"listSignatureFindings":       "the invalid and blocked signatures the read scope of the decision point admits for the subject, scope included, file by file (malwareScopeOf, R-SIG-038)",
	"listSignatureRefusals":       "the refused downloads the read scope of the decision point admits for the subject, scope included, path by path (malwareScopeOf, R-SIG-073)",
	"listSignatureReleases":       "the releases of a repository the subject reads, decided by the read scope of the decision point (requireGateRead, R-SIG-070)",
	"listAllSignatureReleases":    "the releases of the repositories the read scope of the decision point admits for the subject, scope included (malwareScopeOf, Q-SIG-424)",
	"getVisibilityChoices": "the installation's default and restricted levels and whether the presenting credential holds " +
		"security-settings:write through the decision point, scope included (R-API-076); nothing of the owner's account",
}

// opByID returns the operation of the management API with the operationId.
func opByID(t *testing.T, doc *Document, id string) Operation {
	t.Helper()
	for _, op := range doc.Operations() {
		if op.ID == id {
			return op
		}
	}
	t.Fatalf("no operation %s", id)
	return Operation{}
}

func TestR_API_021_DocumentDeclaresOwnerRights(t *testing.T) {
	doc := testDocument(t)
	t.Run("R-API-021 exactly the operations on the caller's own account declare x-quader-owner-rights", func(t *testing.T) {
		var got []string
		for _, op := range doc.Operations() {
			if op.OwnerRights {
				got = append(got, op.ID)
			}
		}
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(ownerRightsOperations, ",") {
			t.Fatalf("declared:\n%v\nwant:\n%v", got, ownerRightsOperations)
		}
	})
	t.Run("R-API-021 x-quader-owner-rights: optional is refused at load", func(t *testing.T) {
		raw := strings.Replace(string(EmbeddedYAML()), "x-quader-owner-rights: required", "x-quader-owner-rights: optional", 1)
		if _, err := LoadDocument([]byte(raw)); err == nil || !strings.Contains(err.Error(), "x-quader-owner-rights") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-API-021 the attribute belongs to the form authenticated: true", func(t *testing.T) {
		op := map[string]any{"x-quader-owner-rights": "required"}
		if _, err := parseOwnerRights(op, Requirement{Permission: "identities:write"}, "PATCH /api/v1/users/{username}"); err == nil {
			t.Fatal("a permission declaration with x-quader-owner-rights was accepted")
		}
		if v, err := parseOwnerRights(op, Requirement{Authenticated: true}, "PATCH /api/v1/users/me/preferences"); err != nil || !v {
			t.Fatalf("%v %v", v, err)
		}
		if v, err := parseOwnerRights(map[string]any{}, Requirement{Authenticated: true}, "PATCH /api/v1/users/me/preferences"); err != nil || v {
			t.Fatalf("an absent attribute: %v %v", v, err)
		}
	})
}

func TestR_API_021_EveryAuthenticatedWriteDeclaresItsTokenRule(t *testing.T) {
	doc := testDocument(t)
	ids := map[string]Operation{}
	for pattern, op := range doc.Operations() {
		ids[op.ID] = op
		method, _, _ := strings.Cut(pattern, " ")
		if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions || !op.Requirement.Authenticated {
			continue
		}
		t.Run("R-API-021 "+op.ID, func(t *testing.T) {
			reason, exempt := ownerRightsExempt[op.ID]
			switch {
			case op.OwnerRights && exempt:
				t.Fatalf("%s declares x-quader-owner-rights and is in ownerRightsExempt (%s)", op.ID, reason)
			case !op.OwnerRights && !exempt:
				t.Fatalf("%s (%s) admits every authenticated caller with an unsafe method: declare x-quader-owner-rights: required "+
					"if it acts on the caller's own account, or add it to ownerRightsExempt with the rule that bounds a narrowed token", op.ID, pattern)
			}
		})
	}
	t.Run("R-API-021 every exempt entry is an unsafe authenticated operation", func(t *testing.T) {
		for id := range ownerRightsExempt {
			op, ok := ids[id]
			if !ok {
				t.Errorf("%s is not an operation of the document", id)
				continue
			}
			method, _, _ := strings.Cut(op.Pattern, " ")
			if method == http.MethodGet || !op.Requirement.Authenticated {
				t.Errorf("%s (%s, %s) needs no entry", id, op.Pattern, op.Requirement)
			}
		}
	})
}

func TestR_API_021_EveryAuthenticatedReadIsClassified(t *testing.T) {
	doc := testDocument(t)
	ids := map[string]Operation{}
	for pattern, op := range doc.Operations() {
		ids[op.ID] = op
		method, _, _ := strings.Cut(pattern, " ")
		if (method != http.MethodGet && method != http.MethodHead) || !op.Requirement.Authenticated {
			continue
		}
		t.Run("R-API-021 "+op.ID, func(t *testing.T) {
			reason, listed := ownerRightsReads[op.ID]
			switch {
			case op.OwnerRights && listed:
				t.Fatalf("%s declares x-quader-owner-rights and is in ownerRightsReads (%s)", op.ID, reason)
			case !op.OwnerRights && !listed:
				t.Fatalf("%s (%s) is an authenticated read: declare x-quader-owner-rights: required if it returns the caller's own "+
					"account beyond what the credential may know about itself, or add it to ownerRightsReads with the reason", op.ID, pattern)
			}
		})
	}
	t.Run("R-API-021 every listed read is an authenticated GET of the document", func(t *testing.T) {
		for id := range ownerRightsReads {
			op, ok := ids[id]
			if !ok {
				t.Errorf("%s is not an operation of the document", id)
				continue
			}
			if method, _, _ := strings.Cut(op.Pattern, " "); method != http.MethodGet || !op.Requirement.Authenticated {
				t.Errorf("%s (%s, %s) needs no entry", id, op.Pattern, op.Requirement)
			}
		}
	})
}

func TestR_API_021_TheAttributeIsRefusedOnTheOperationsOfTheFilesHandler(t *testing.T) {
	for _, id := range []string{"deleteFile", "deployContent"} {
		t.Run("R-API-021 "+id, func(t *testing.T) {
			marker := "      operationId: " + id + "\n"
			raw := string(EmbeddedYAML())
			if !strings.Contains(raw, marker) {
				t.Fatalf("no operation %s", id)
			}
			raw = strings.Replace(raw, marker, marker+"      x-quader-owner-rights: required\n", 1)
			_, err := LoadDocument([]byte(raw))
			if err == nil || !strings.Contains(err.Error(), "x-quader-owner-rights") || !strings.Contains(err.Error(), "files handler") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// owners are the callers the gate is asked about: who presents what.
func owners() map[string]httpcaller.Principal {
	user := func(c httpcaller.Credential) httpcaller.Principal {
		return httpcaller.Principal{Kind: httpcaller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "alice", Credential: c}
	}
	tok := func(sc scope.Scope) httpcaller.Credential {
		return httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11", TokenType: httpcaller.TokenPAT, Scope: &sc}
	}
	return map[string]httpcaller.Principal{
		"a token limited to one capability":           user(tok(scope.Scope{System: []string{"settings:read"}})),
		"a token limited to one repository":           user(tok(scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-local"}, Actions: []string{"read"}}}})),
		"a token with admin: true and inherit: false": user(tok(scope.Scope{Admin: true})),
		"a token that inherits the owner's rights":    user(tok(scope.Scope{Inherit: true})),
		"a token that inherits, bound to an endpoint": user(tok(scope.Scope{Inherit: true, Endpoints: []string{"default"}})),
		"a session": user(httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a12"}),
		"the break-glass session": {
			Kind: httpcaller.KindBreakGlass, ID: "break-glass", Name: "admin",
			Credential: httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a13"},
		},
		"an anonymous caller": {Anonymous: true, Kind: httpcaller.KindAnonymous},
	}
}

// refusedByTheGate is the set of owners above whose request the gate refuses.
var refusedByTheGate = map[string]bool{
	"a token limited to one capability": true, "a token limited to one repository": true, "a token with admin: true and inherit: false": true,
}

// requestFor builds a request for an operation of the document: every path parameter is a UUID.
func requestFor(op Operation) *http.Request {
	method, path, _ := strings.Cut(op.Pattern, " ")
	for strings.Contains(path, "{") {
		i, j := strings.Index(path, "{"), strings.Index(path, "}")
		path = path[:i] + "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20" + path[j+1:]
	}
	return httptest.NewRequest(method, path, strings.NewReader("{}"))
}

// throughTheStep sends the request of op through the authorization step alone, with a handler that records whether it
// ran in place of the operation's handler.
func throughTheStep(t *testing.T, doc *Document, op Operation, p httpcaller.Principal) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	reached := false
	h := New(Options{Document: doc, Access: allowAll{}}).authorize(op.Pattern, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	}))
	r := requestFor(op)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r.WithContext(httpcaller.WithPrincipal(r.Context(), p)))
	return w, reached
}

type problemBody struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func gateProblem(t *testing.T, w *httptest.ResponseRecorder) problemBody {
	t.Helper()
	var p problemBody
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return p
}

func TestR_API_021_ANarrowedTokenIsRefusedOnTheOperationsOfTheOwnAccount(t *testing.T) {
	doc := testDocument(t)
	for _, id := range ownerRightsOperations {
		op := opByID(t, doc, id)
		t.Run("R-API-021 "+id, func(t *testing.T) {
			for name, p := range owners() {
				w, reached := throughTheStep(t, doc, op, p)
				switch {
				case p.Anonymous:
					if w.Code != http.StatusUnauthorized || reached {
						t.Errorf("%s: %d, handler reached %v, want 401 before the handler", name, w.Code, reached)
					}
				case refusedByTheGate[name]:
					if pr := gateProblem(t, w); w.Code != http.StatusForbidden || pr.Code != "forbidden" || pr.Detail != ownerRightsRefusal || reached {
						t.Errorf("%s: %d %+v, handler reached %v, want the gate's 403 forbidden", name, w.Code, pr, reached)
					}
				default:
					if !reached {
						t.Errorf("%s: %d %s, the handler was not reached", name, w.Code, w.Body.String())
					}
				}
			}
		})
	}
}

// TestR_API_021_TheRegisteredRoutesCarryTheGate sends the requests through the chain and the router New registers, so the
// generated wrapper and the handler sit behind the step as in production: a narrowed token meets the gate, the other callers
// reach the handler, which answers for itself (here 503 or 428: the setup has no stores).
func TestR_API_021_TheRegisteredRoutesCarryTheGate(t *testing.T) {
	for _, id := range ownerRightsOperations {
		t.Run("R-API-021 "+id, func(t *testing.T) {
			for name, p := range owners() {
				if p.Anonymous {
					continue
				}
				s := newSetup(t, nil, func(*http.Request) (httpcaller.Principal, error) { return p, nil })
				r := requestFor(opByID(t, s.doc, id))
				if id == "updatePreferences" {
					r.Header.Set("Content-Type", "application/merge-patch+json")
				}
				w := httptest.NewRecorder()
				s.handler.ServeHTTP(w, r)
				gate := w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), ownerRightsRefusal)
				if gate != refusedByTheGate[name] {
					t.Errorf("%s: %d %s, refused by the gate %v, want %v", name, w.Code, w.Body.String(), gate, refusedByTheGate[name])
				}
			}
		})
	}
	t.Run("R-API-021 updatePreferences without If-Match: the gate answers before the 428 of the wrapper", func(t *testing.T) {
		for name, p := range owners() {
			if p.Anonymous {
				continue
			}
			s := newSetup(t, nil, func(*http.Request) (httpcaller.Principal, error) { return p, nil })
			r := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me/preferences", strings.NewReader(`{"theme":"dark"}`))
			r.Header.Set("Content-Type", "application/merge-patch+json")
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, r)
			want := http.StatusPreconditionRequired
			if refusedByTheGate[name] {
				want = http.StatusForbidden
			}
			if w.Code != want {
				t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body.String(), want)
			}
		}
	})
}

func TestR_API_021_TheReadsOfTheOwnProfileAdmitANarrowedToken(t *testing.T) {
	doc := testDocument(t)
	for _, id := range []string{"getCurrentUser", "getPreferences", "getWhoami", "getAuthzMe"} {
		op := opByID(t, doc, id)
		t.Run("R-API-021 "+id, func(t *testing.T) {
			if op.OwnerRights {
				t.Fatalf("%s declares x-quader-owner-rights", id)
			}
			for name, p := range owners() {
				if !refusedByTheGate[name] {
					continue
				}
				if w, reached := throughTheStep(t, doc, op, p); !reached {
					t.Errorf("%s: %d %s, the handler was not reached", name, w.Code, w.Body.String())
				}
			}
		})
	}
}
