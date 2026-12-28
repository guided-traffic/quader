package v1

import (
	"encoding/json"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// ifMatchExempt are the PUT and PATCH operations that take no If-Match, with the
// reason R-API-012 gives: the edit is a delta, binds one pair, or is file content.
var ifMatchExempt = map[string]string{
	"putDebCoordinates": "replaces the coordinates of a file addressed by its path; the file's bytes never change and the numbers a client waits on are the answer's (R-DEB-006, R-DEB-009)",
	"patchUserGroups":   "membership delta (R-API-012)",
	"patchGroupMembers": "membership delta (R-API-012)",
	"bindRole":          "binds one pair (R-API-012)",
	// R-OPS-024, R-OPS-025: a banner and a mode are single documents an administrator replaces; the last write wins, as the spec's PUT
	// has no precondition, and a repeated write of the same values changes nothing.
	"putSystemBanner":      "replaces the one banner document; the last write wins (R-OPS-025)",
	"putSystemMaintenance": "sets the one maintenance mode; the last write wins and a repeat changes nothing (R-OPS-024)",
	"putSystemTimeFormat":  "sets the one default form of a time; the last write wins and a repeat changes nothing (R-UI-251)",
	"putSystemTheme":       "sets the one theme of the installation; the last write wins and a repeat changes nothing (R-UI-294)",
	"putReleaseCheck":      "sets the one switch of the check for newer versions; the last write wins and a repeat changes nothing (R-OPS-1080)",
	"putUpstreamContact":   "sets the one contact address for public registries; the last write wins and a repeat changes nothing (R-REPO-11280)",
	"putLogLevelOverride":  "replaces the one log-level override; a new override replaces the active one by the spec (R-OPS-012)",
	"putWorkerSlots":       "replaces the one choice of the workers' slots; the last write wins and a repeat changes nothing (R-ARCH-016)",
	"putOciSettings":       "sets the one retention of untagged images; the last write wins and a repeat changes nothing (R-OCI-018)",
	"putStorageSettings":   "sets the two levels of the capacity guard; the last write wins and a repeat changes nothing (R-STOR-029)",
	// R-AUTHZ-026: adding an administrator binds one pair and an assignment binds a repository to a
	// project; the version of a project covers its fields only (Q-AUTHZ-185).
	"setProjectMember":    "binds one pair (R-API-012)",
	"deployFile":          "file content on /files (R-API-012)",
	"deployContent":       "file content on the content route (R-API-012, Q-UI-106)",
	"setAvatar":           "an image replaced as a whole and addressed by its digest (R-API-012, R-API-055)",
	"setProjectAvatar":    "an image replaced as a whole and addressed by its digest (R-API-012, R-API-055)",
	"setRepositoryAvatar": "an image replaced as a whole and addressed by its digest (R-API-012, R-API-055)",
	// R-REPO-073: the state and the level of a well-known repository set one value each, as a project's level does (Q-AUTHZ-280).
	"setUpstreamRepositoryState":      "sets one value; the last write wins and a repeat changes nothing (R-REPO-073)",
	"setUpstreamRepositoryVisibility": "sets one value; the last write wins and a repeat changes nothing (R-REPO-073, Q-AUTHZ-280)",
	"setUpstreamRepositoryClients":    "sets one switch with its level; the last write wins (R-REPO-075, Q-API-382)",
	// R-SIG-047: the certificate binds to the one pending key it was issued for, checked against that key's stored public key; a
	// second upload finds no pending key (409 signing_no_pending_key).
	"uploadSigningCertificate": "binds the certificate to the one pending key, compared with its public key (R-SIG-047)",
	// R-API-085: a deprecation is one state of one version or package; a repeat changes nothing and the last write wins, as npm
	// deprecate's write of the same message does.
	"setPackageDeprecation": "sets one state of one version or package; the last write wins and a repeat changes nothing (R-API-085)",
	"setPackageYank":        "sets one state of one version; the last write wins and a repeat changes nothing (R-API-085)",
	// R-BAS-134: allowing a project for a Bastion binds one pair; a repeat changes nothing.
	"allowBastionProject": "binds one pair (R-API-012, R-BAS-134)",
	// R-AUTH-039: SCIM is a protocol of its own; it advertises ETag as unsupported (RFC 7644 section 3.14) and the identity provider
	// is the one writer of what it owns.
	"replaceScimUser":  "SCIM, ETag advertised as unsupported (R-AUTH-039)",
	"patchScimUser":    "SCIM, ETag advertised as unsupported (R-AUTH-039)",
	"replaceScimGroup": "SCIM, ETag advertised as unsupported (R-AUTH-039)",
	"patchScimGroup":   "SCIM, ETag advertised as unsupported (R-AUTH-039)",
	// R-STOR-020: a merge patch of an item's properties names the keys it changes and leaves the others; R-STOR-021: a repository's
	// choice of sets is one list of names, and each set it adds or removes takes a new revision for the set's own editor.
	"patchItemProperties":       "a delta of the keys it names (R-API-012, R-STOR-020)",
	"setRepositoryPropertySets": "sets one list of one repository; the last write wins and a repeat changes nothing (R-STOR-021)",
}

// ifMatchOnReplace are the PUT operations that create a resource where none exists and replace it where one does (Q-API-354):
// they declare the optional If-Match parameter and the 428 answer, and the handler requires the header for a replace only.
var ifMatchOnReplace = map[string]string{
	"setLimitProjectMaximum":   "a project's first maximum is set by PUT (R-LIM-033)",
	"putCiEveryJob":            "an issuer's every-job mapping is created by PUT (R-CI-039)",
	"putCiProvisioning":        "a provisioning choice is created by PUT (R-CI-040)",
	"putProjectCiProvisioning": "a project's provisioning choice is created by PUT (R-CI-041)",
	"setProjectStorageQuota":   "a project's first storage quota is set by PUT (R-STOR-029)",
}

// TestR_API_012_OneMechanismForAMissingIfMatch holds the declaration side of
// Q-API-43: every PUT and PATCH either declares x-quader-if-match: required with
// the shared IfMatch parameter, or is on the exempt list, or creates by PUT and
// declares the shared optional parameter (Q-API-354); no operation spells the
// header inline on a PUT or PATCH.
func TestR_API_012_OneMechanismForAMissingIfMatch(t *testing.T) {
	type operation struct {
		OperationID string           `yaml:"operationId"`
		IfMatch     string           `yaml:"x-quader-if-match"`
		Parameters  []map[string]any `yaml:"parameters"`
		Responses   map[string]any   `yaml:"responses"`
	}
	var tree struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	decodeEmbedded(t, &tree)
	seen := map[string]bool{}
	for path, item := range tree.Paths {
		for method, node := range item {
			if method != "put" && method != "patch" {
				continue
			}
			var op operation
			if err := node.Decode(&op); err != nil {
				t.Fatal(err)
			}
			seen[op.OperationID] = true
			ref, optional, inline := false, false, false
			for _, p := range op.Parameters {
				if p["$ref"] == "#/components/parameters/IfMatch" {
					ref = true
				}
				if p["$ref"] == "#/components/parameters/IfMatchOptional" {
					optional = true
				}
				if p["name"] == "If-Match" {
					inline = true
				}
			}
			name := strings.ToUpper(method) + " " + path + " (" + op.OperationID + ")"
			_, creates := ifMatchOnReplace[op.OperationID]
			switch {
			case creates:
				if op.IfMatch == "required" || ref || inline || !optional {
					t.Errorf("Q-API-354 %s creates by PUT: it declares the shared optional If-Match alone", name)
				}
				if op.Responses["428"] == nil || op.Responses["201"] == nil {
					t.Errorf("Q-API-354 %s does not document the 201 of a create and the 428 of a replace", name)
				}
			case op.IfMatch == "required" && (!ref || inline):
				t.Errorf("R-API-012 %s requires If-Match but does not reference the shared parameter alone", name)
			case op.IfMatch != "required":
				if _, ok := ifMatchExempt[op.OperationID]; !ok {
					t.Errorf("R-API-012 %s neither requires If-Match nor is exempt", name)
				}
				if ref || optional || inline {
					t.Errorf("R-API-012 %s is exempt but declares an If-Match parameter", name)
				}
			case op.Responses["428"] == nil:
				t.Errorf("R-API-012 %s does not document the 428 answer", name)
			}
		}
	}
	var stale []string
	for _, list := range []map[string]string{ifMatchExempt, ifMatchOnReplace} {
		for id := range list {
			if !seen[id] {
				stale = append(stale, id)
			}
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("exempt list names operations that are no PUT or PATCH: %v", stale)
	}
}

// TestR_API_012_MissingIfMatchIs428 sends every operation that requires the
// header without it, through the generated wrapper, and expects the one answer.
func TestR_API_012_MissingIfMatchIs428(t *testing.T) {
	s := newSetup(t, nil, tokenCaller)
	n := 0
	for pattern, op := range s.doc.Operations() {
		if !op.IfMatchRequired {
			continue
		}
		n++
		t.Run("R-API-012 "+pattern+" without If-Match answers 428", func(t *testing.T) {
			method, path, _ := strings.Cut(pattern, " ")
			path = strings.NewReplacer("{endpoint}", "default", "{principalRef}", "user:alice").Replace(path)
			for strings.Contains(path, "{") {
				i, j := strings.Index(path, "{"), strings.Index(path, "}")
				path = path[:i] + "x" + path[j+1:]
			}
			req := httptest.NewRequest(method, path, strings.NewReader("{}"))
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, req)
			var p struct {
				Code   string `json:"code"`
				Detail string `json:"detail"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &p)
			if w.Code != 428 || p.Code != "precondition_required" || !strings.Contains(p.Detail, "If-Match") {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	if n < 8 {
		t.Fatalf("only %d operations require If-Match; the document lost declarations", n)
	}
}
