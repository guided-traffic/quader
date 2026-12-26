package v1

import (
	"bytes"
	_ "embed" // the OpenAPI document is embedded
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// specYAML is the embedded copy of api/openapi.yaml. `go generate` refreshes it,
// and TestEmbeddedCopyMatchesSource fails when it is stale.
//
//go:embed openapi.yaml
var specYAML []byte

// EmbeddedYAML returns the embedded document exactly as committed.
func EmbeddedYAML() []byte { return bytes.Clone(specYAML) }

// Operation is one operation of the document with the declarations the
// authorization step reads (R-API-002, R-API-008).
type Operation struct {
	ID      string
	Pattern string // the ServeMux pattern, for example "GET /api/v1/system/ping"
	// Permission is the value of x-quader-permission, decoded.
	Permission map[string]any
	// Requirement is Permission in the form the authorization step enforces.
	Requirement Requirement
	// RecentAuth is x-quader-recent-auth: true. A caller that authenticates with a
	// session must have signed in at the identity provider within
	// auth.sessions.recent_auth_window, otherwise the shared step answers 401
	// reauthentication_required (R-API-007, R-AUTH-011). A token is not asked.
	RecentAuth bool
	// OwnerRights is x-quader-owner-rights: required. The operation acts on the caller's own account
	// (profile, preferences, sessions, the revocation of all own tokens), which no token scope names: a
	// token whose scope does not inherit its owner's rights is refused with 403 forbidden by the shared
	// step, a session and an inheriting token pass (R-API-021, R-AUTH-024, Q-API-214).
	OwnerRights bool
	// IfMatchRequired is x-quader-if-match: required (R-API-012). The operation
	// declares the shared IfMatch parameter, the generated wrapper refuses a
	// request without the header, and bindError answers it with 428
	// precondition_required (Q-API-43).
	IfMatchRequired bool
	// CIAdmitted is x-quader-ci: admitted. A CI token is admitted on the management API only on the
	// operations of the action form (repository content that needs repository actions only), on public
	// operations, and on the operations that declare this (GET and DELETE /tokens/current, R-CI-013,
	// R-CI-017). Every other operation refuses it with 403 ci_token_restricted (Q-CI-18).
	CIAdmitted bool
	// CIProvisioning is x-quader-ci: provisioning (ci-federation.md R-CI-040, Q-CI-123): the operation admits a CI token
	// that carries a provisioning contribution and whose scope holds admin, besides what CIAdmitted admits, and the
	// operation's permission then decides with the bundle of authorization.md Q-AUTHZ-445 as the token's capabilities. No
	// operation of the guard of Q-AUTHZ-446 declares it (TestR_CI_040_NoGuardedOperationDeclaresProvisioning).
	CIProvisioning bool
	// MaintenanceAllowed is x-quader-maintenance: allowed. While the installation is in read-only maintenance mode (R-OPS-024) the
	// shared step refuses every operation with a method other than GET, HEAD and OPTIONS with 503 unavailable, unless it declares
	// this: the operations that keep the installation usable (credentials, sessions, the CI exchange, cache invalidation, the
	// switch itself) and the ones that only evaluate.
	MaintenanceAllowed bool
	// BastionInterface is x-quader-bastion-interface: the interface version the operation belongs to
	// (R-BAS-008, R-BAS-009); 0 for every other operation. It is set exactly on the operations whose
	// x-quader-permission is {bastion: true}, and equals iface.InterfaceVersion.
	BastionInterface int
	// Part is x-quader-part: the part of a repository the operation serves when it is not the artifacts, "" for the artifacts (Q-API-260).
	// The only value is [PartWiki]: the operation serves the wiki part (documentation) of a repository, which is read under the wiki
	// check of R-AUTHZ-034 and not under the artifact check alone (R-ANS-037). The marker makes the seam declarative: a test lists the
	// wiki operations from the document, and the check that runs before the handler reads it.
	Part string
	// CredentialsIgnored is x-quader-credentials: ignored. The operation answers as the endpoint's anonymous caller whatever the request
	// carries: the authentication stage reads no token, cookie or certificate on it. A status badge declares it so that another site's
	// page that embeds it learns nothing of who views it (R-API-087), the browser's start of terraform login so that an ended session
	// does not stop the login (R-AUTH-036). Only a public GET declares it.
	CredentialsIgnored bool
	// SecretAnswer is derived: a success answer of the operation can carry a property marked x-quader-secret, so it is never
	// compressed (R-API-017, Q-API-560).
	SecretAnswer bool
	// Duration is x-quader-duration: [DurationTransfer] or [DurationStream] for an operation whose data decides its time, which the
	// bound of a synchronous handler exempts (R-API-017, Q-API-562); "" for every other operation.
	Duration string
	// bodies are the bounds of the strings of the operation's request body per media type (R-API-017), which the body reader
	// enforces; nil for an operation without a body of members.
	bodies map[string]*stringBounds
}

// PartWiki is the value of x-quader-part for an operation that serves the wiki part of a repository (Q-API-260).
const PartWiki = "wiki"

// Document is the parsed OpenAPI document.
//
// The parsed tree is dropped once the table is built: it held about 17 MB of every replica's live heap, and no reader at run time
// needs it (R-ARCH-005). The served documents are cut from the loaded bytes (document_served.go).
type Document struct {
	served

	ops map[string]Operation
	// files are the operations of the raw file path below /files/ (R-API-002):
	// they are in the document, but the generated interface leaves them out and
	// the files handler decides them (R-ARCH-011), so the authorization step of
	// the management API does not know them.
	files map[string]Operation
	// content are the operations of the UI's content routes below
	// /api/v1/projects/{projectKey}/repositories/{repoKey}/content/ (R-API-025, Q-UI-106): in the document, left out of the generated
	// interface (a path of several segments is no generated route) and decided by the files handler like /files/.
	content map[string]Operation
	// unbounded holds the document pointer of every string schema a request body reaches without a bound, with the first request
	// that reaches it. The embedded document has none (TestR_API_017_every_request_string_is_bounded).
	unbounded map[string]string
}

// httpMethods are the operation keys of a path item.
func httpMethods() []string {
	return []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}
}

// LoadEmbedded loads the embedded document without copying it: its bytes stay where the binary holds them, off the heap.
func LoadEmbedded() (*Document, error) { return LoadDocument(specYAML) }

// LoadDocument parses a document and builds the table of operations keyed by
// route pattern. Every operation must carry an operationId and an
// x-quader-permission declaration in a form the authorization step enforces: no
// operation can run without a declared and enforced permission (R-API-002,
// R-API-008). The document keeps raw to serve it; the caller does not change it afterwards.
func LoadDocument(raw []byte) (*Document, error) {
	d := &Document{served: served{raw: raw}, ops: map[string]Operation{}, files: map[string]Operation{}, content: map[string]Operation{}}
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("openapi document: %w", err)
	}
	var tree map[string]any
	if err := root.Decode(&tree); err != nil {
		return nil, fmt.Errorf("openapi document: %w", err)
	}
	if err := d.findServerURL(&root); err != nil {
		return nil, fmt.Errorf("openapi document: %w", err)
	}
	if v, _ := tree["openapi"].(string); !strings.HasPrefix(v, "3.1.") {
		return nil, fmt.Errorf("openapi document: openapi is %q, want 3.1.x", v)
	}
	paths, _ := tree["paths"].(map[string]any)
	bounds := newBoundsBuilder(tree)
	secrets := newSecretFinder(tree)
	var problems []error
	for path, item := range paths {
		methods, _ := item.(map[string]any)
		for _, m := range httpMethods() {
			opv, ok := methods[m]
			if !ok {
				continue
			}
			op, _ := opv.(map[string]any)
			pattern := strings.ToUpper(m) + " " + path
			id, _ := op["operationId"].(string)
			if id == "" {
				problems = append(problems, fmt.Errorf("%s has no operationId", pattern))
			}
			perm, _ := op["x-quader-permission"].(map[string]any)
			var req Requirement
			if len(perm) == 0 {
				problems = append(problems, fmt.Errorf("%s (%s) has no x-quader-permission declaration", pattern, id))
			} else if r, err := parseRequirement(perm); err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-permission: %w", pattern, id, err))
			} else {
				req = r
			}
			recent, err := parseRecentAuth(op)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-recent-auth: %w", pattern, id, err))
			}
			ownerRights, err := parseOwnerRights(op, req, pattern)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-owner-rights: %w", pattern, id, err))
			}
			if v, has := op["x-quader-if-match"]; has && v != "required" {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-if-match must be required, not %v", pattern, id, v))
			}
			admitted, provisioning, err := parseCIAdmitted(op)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-ci: %w", pattern, id, err))
			}
			allowed, err := parseMaintenanceAllowed(op, m)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-maintenance: %w", pattern, id, err))
			}
			bastionVersion, err := parseBastionInterface(op, req)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-bastion-interface: %w", pattern, id, err))
			}
			part, err := parsePart(op, m, req)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-part: %w", pattern, id, err))
			}
			ignored, err := parseCredentialsIgnored(op, m, req)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-credentials: %w", pattern, id, err))
			}
			duration, err := parseDuration(op)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s (%s): x-quader-duration: %w", pattern, id, err))
			}
			o := Operation{
				ID: id, Pattern: pattern, Permission: perm, Requirement: req, RecentAuth: recent, OwnerRights: ownerRights,
				IfMatchRequired: op["x-quader-if-match"] == "required", CIAdmitted: admitted, CIProvisioning: provisioning, MaintenanceAllowed: allowed,
				BastionInterface: bastionVersion, Part: part, CredentialsIgnored: ignored, SecretAnswer: secrets.answersSecret(op), Duration: duration,
				bodies: bounds.requestBodies(op, pattern),
			}
			if isFilesPattern(pattern) {
				d.files[pattern] = o
			} else if isContentPattern(pattern) {
				d.content[pattern] = o
			} else {
				d.ops[pattern] = o
			}
		}
	}
	problems = append(problems, secrets.problems...)
	if err := errors.Join(problems...); err != nil {
		return nil, fmt.Errorf("openapi document: %w", err)
	}
	d.unbounded = bounds.unbounded
	return d, nil
}

// parseRecentAuth reads x-quader-recent-auth of an operation: absent is false, and
// the only other accepted value is true (leave the member out instead of false).
func parseRecentAuth(op map[string]any) (bool, error) {
	raw, has := op["x-quader-recent-auth"]
	if !has {
		return false, nil
	}
	if v, ok := raw.(bool); ok && v {
		return true, nil
	}
	return false, fmt.Errorf("must be true (leave it out instead of %v)", raw)
}

// parseOwnerRights reads x-quader-owner-rights of an operation: absent is false, and the only other accepted
// value is "required". It belongs to the form {authenticated: true} of the management API: an operation that
// declares a permission, a role or a repository action is decided by the decision point, which applies the
// token's scope already, and the operations of /files/ and of the content routes are decided by the files
// handler, which the shared step that enforces the attribute never wraps.
func parseOwnerRights(op map[string]any, req Requirement, pattern string) (bool, error) {
	raw, has := op["x-quader-owner-rights"]
	if !has {
		return false, nil
	}
	if v, ok := raw.(string); !ok || v != "required" {
		return false, fmt.Errorf("must be required (leave the member out on an operation that is not about the caller's own account), not %v", raw)
	}
	if isFilesPattern(pattern) || isContentPattern(pattern) {
		return false, fmt.Errorf("the files handler decides %s, and the shared step that enforces the attribute does not run there", pattern)
	}
	if !req.Authenticated {
		return false, fmt.Errorf("only an operation declared {authenticated: true} needs it; the decision point applies the token scope to %s", req)
	}
	return true, nil
}

// parseCredentialsIgnored reads x-quader-credentials of an operation: absent is false, and the only other accepted value is "ignored",
// on a GET declared {public: true} alone: an operation that ignores credentials answers every caller what it answers the anonymous one.
func parseCredentialsIgnored(op map[string]any, method string, req Requirement) (bool, error) {
	raw, has := op["x-quader-credentials"]
	if !has {
		return false, nil
	}
	if v, ok := raw.(string); !ok || v != "ignored" {
		return false, fmt.Errorf("must be ignored (leave it out on an operation that reads the caller's credential), not %v", raw)
	}
	if method != "get" || !req.Public {
		return false, fmt.Errorf("only a GET declared {public: true} may ignore credentials, not %s %s", strings.ToUpper(method), req)
	}
	return true, nil
}

// parseMaintenanceAllowed reads x-quader-maintenance of an operation: absent is false, and the only other accepted value is "allowed".
// It is meaningless on a method that is never refused in maintenance mode, which the document refuses.
func parseMaintenanceAllowed(op map[string]any, method string) (bool, error) {
	raw, has := op["x-quader-maintenance"]
	if !has {
		return false, nil
	}
	if v, ok := raw.(string); !ok || v != "allowed" {
		return false, fmt.Errorf("must be allowed (leave it out on an operation that is refused in maintenance mode), not %v", raw)
	}
	if !refusedInMaintenance(strings.ToUpper(method)) {
		return false, fmt.Errorf("%s is never refused in maintenance mode", strings.ToUpper(method))
	}
	return true, nil
}

// refusedInMaintenance reports whether a request with this method is a write for the read-only maintenance mode (R-OPS-024).
func refusedInMaintenance(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// parsePart reads x-quader-part of an operation: absent is "", and the only other accepted value is "wiki" (Q-API-260, R-API-058). It
// belongs to a GET operation declared {public: true}, the form of the reads of R-API-029 whose handler decides the caller per
// repository; on any other method or declaration the document refuses it, because the shared step would decide nothing about the
// wiki there.
func parsePart(op map[string]any, method string, req Requirement) (string, error) {
	raw, has := op["x-quader-part"]
	if !has {
		return "", nil
	}
	if raw != PartWiki {
		return "", fmt.Errorf("must be %q, not %v", PartWiki, raw)
	}
	if !strings.EqualFold(method, http.MethodGet) {
		return "", fmt.Errorf("a wiki is read: %s cannot carry it", strings.ToUpper(method))
	}
	if !req.Public {
		return "", fmt.Errorf("only a read declared {public: true}, whose handler decides the caller per repository, carries it, not %s", req)
	}
	return PartWiki, nil
}

// parseCIAdmitted reads x-quader-ci of an operation: absent admits no CI token, "admitted" every CI token, "provisioning"
// a provisioning token (R-CI-040); nothing else is accepted.
func parseCIAdmitted(op map[string]any) (admitted, provisioning bool, err error) {
	raw, has := op["x-quader-ci"]
	if !has {
		return false, false, nil
	}
	switch v, _ := raw.(string); v {
	case "admitted":
		return true, false, nil
	case "provisioning":
		return false, true, nil
	}
	return false, false, fmt.Errorf("must be admitted or provisioning (leave the member out to refuse CI tokens), not %v", raw)
}

// parseBastionInterface reads x-quader-bastion-interface of an operation. The member and the permission form
// {bastion: true} go together, and the member's value is the interface version of this build: an operation
// documented for another version is a change of the interface that the guard of R-BAS-009 did not see.
func parseBastionInterface(op map[string]any, req Requirement) (int, error) {
	raw, has := op["x-quader-bastion-interface"]
	switch {
	case !has && !req.Bastion:
		return 0, nil
	case !has:
		return 0, fmt.Errorf("the operation is declared {bastion: true} but names no interface version")
	case !req.Bastion:
		return 0, fmt.Errorf("only an operation declared {bastion: true} belongs to the Bastion interface")
	}
	v, ok := raw.(int)
	if !ok || v != iface.InterfaceVersion {
		return 0, fmt.Errorf("is %v, the interface version of this build is %d (R-BAS-009)", raw, iface.InterfaceVersion)
	}
	return v, nil
}

// FileOperations returns the operations of the raw file path (/files/...) keyed
// by route pattern, with the {path} of the document.
func (d *Document) FileOperations() map[string]Operation {
	out := make(map[string]Operation, len(d.files))
	for k, v := range d.files {
		out[k] = v
	}
	return out
}

// ContentOperations returns the operations of the UI's content routes
// (/api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path}) keyed by route pattern, with the {path} of the document.
func (d *Document) ContentOperations() map[string]Operation {
	out := make(map[string]Operation, len(d.content))
	for k, v := range d.content {
		out[k] = v
	}
	return out
}

// Operations returns the table of the management API's operations (below
// /api/v1/) keyed by route pattern.
func (d *Document) Operations() map[string]Operation {
	out := make(map[string]Operation, len(d.ops))
	for k, v := range d.ops {
		out[k] = v
	}
	return out
}

// CheckRoutes compares the registered patterns below /api/v1/ with the
// document's operations in both directions (R-API-002 CI item 5, enforced at
// start-up): a registered route without an entry, and a documented operation
// without a route, stop start-up and are named.
func (d *Document) CheckRoutes(registered []string) error {
	have := map[string]bool{}
	var problems []error
	for _, p := range registered {
		switch {
		case isContentPattern(p):
			n := documentedFilesPattern(p)
			have[n] = true
			if _, ok := d.content[n]; !ok {
				problems = append(problems, fmt.Errorf("route %q is registered but not in api/openapi.yaml", p))
			}
		case isV1Pattern(p):
			have[p] = true
			if _, ok := d.ops[p]; !ok {
				problems = append(problems, fmt.Errorf("route %q is registered but not in api/openapi.yaml", p))
			}
		case isFilesPattern(p):
			n := documentedFilesPattern(p)
			have[n] = true
			if _, ok := d.files[n]; !ok {
				problems = append(problems, fmt.Errorf("route %q is registered but not in api/openapi.yaml", p))
			}
		}
	}
	var missing []string
	for _, ops := range []map[string]Operation{d.ops, d.files, d.content} {
		for p := range ops {
			if !have[p] {
				missing = append(missing, p)
			}
		}
	}
	sort.Strings(missing)
	for _, p := range missing {
		problems = append(problems, fmt.Errorf("operation %q is in api/openapi.yaml but has no route", p))
	}
	return errors.Join(problems...)
}

// isV1Pattern reports whether a ServeMux pattern lies below /api/v1/.
func isV1Pattern(p string) bool {
	if _, rest, ok := strings.Cut(p, " "); ok {
		p = strings.TrimSpace(rest)
	}
	return strings.HasPrefix(p, "/api/v1/")
}

// isFilesPattern reports whether a ServeMux pattern lies below /files/.
func isFilesPattern(p string) bool {
	if _, rest, ok := strings.Cut(p, " "); ok {
		p = strings.TrimSpace(rest)
	}
	return strings.HasPrefix(p, "/files/")
}

// isContentPattern reports whether a ServeMux pattern or a documented path is one of the UI's content routes.
func isContentPattern(p string) bool {
	if _, rest, ok := strings.Cut(p, " "); ok {
		p = strings.TrimSpace(rest)
	}
	return strings.HasPrefix(p, "/api/v1/projects/{projectKey}/repositories/{repoKey}/content/")
}

// documentedFilesPattern turns the route of the files handler into the template
// of the document: the multi-segment wildcard {path...} is the parameter {path}.
func documentedFilesPattern(p string) string {
	return strings.Replace(p, "{path...}", "{path}", 1)
}
