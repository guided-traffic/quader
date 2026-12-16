package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/manual"
)

// loads renders a generated page in the documentation site's renderer (R-API-054), as the fifth page of a section reference, with
// the pages it links to, so that a character the generator failed to escape (raw HTML, a broken table) fails the test.
func loads(t *testing.T, name string, text []byte) *manual.Page {
	t.Helper()
	stub := func(title, headings string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("# " + title + "\n\nA page.\n\n" + headings)}
	}
	fsys := fstest.MapFS{
		"nav.yaml": {Data: []byte("sections:\n" +
			"  - {id: operate, title: Operate, icon: dns, summary: Run it., pages: [" +
			"{id: configuration, kind: task}, {id: installation, kind: task}, {id: troubleshooting, kind: runbook}, {id: audit-log, kind: task}]}\n" +
			"  - {id: administer, title: Administer, icon: shield, summary: Run it., pages: [{id: permissions, kind: task}]}\n" +
			"  - {id: reference, title: Reference, icon: menu_book, summary: Look it up., pages: [" +
			"{id: configuration, kind: reference}, {id: helm-values, kind: reference}, {id: api, kind: reference}, " +
			"{id: error-codes, kind: reference}, {id: audit-events, kind: reference}]}\n")},
		"operate/configuration.md":   stub("Configuration", ""),
		"operate/installation.md":    stub("Install", ""),
		"operate/troubleshooting.md": stub("Troubleshooting", ""),
		"operate/audit-log.md":       stub("Audit log", ""),
		"administer/permissions.md":  stub("Permissions", ""),
		"reference/configuration.md": stub("Configuration keys", "## `audit`\n"),
		"reference/helm-values.md":   stub("Helm values", ""),
		"reference/api.md":           stub("API", ""),
		"reference/error-codes.md":   stub("Error codes", ""),
		"reference/audit-events.md":  stub("Audit events", ""),
	}
	fsys["reference/"+name] = &fstest.MapFile{Data: text}
	m, err := manual.Load(fsys, "/docs/")
	if err != nil {
		t.Fatalf("the page does not load:\n%v\n%s", err, text)
	}
	p, _ := m.Page("reference/" + strings.TrimSuffix(name, ".md"))
	if p.Kind != manual.KindReference {
		t.Fatalf("kind %s", p.Kind)
	}
	return p
}

func wantAll(t *testing.T, text []byte, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(string(text), w) {
			t.Errorf("the page lacks %q:\n%s", w, text)
		}
	}
}

// TestR_UI_050_TheConfigurationReference: every key of a schema is a row with its type, bounds, default, variable and description, in
// a closed group per top-level key; the fields of a list of objects follow their list; the Bastion's tree has a part of its own.
func TestR_UI_050_TheConfigurationReference(t *testing.T) {
	schema := `{"type":"object","properties":{
	  "audit":{"type":"object","properties":{
	    "retention":{"type":"string","x-quader-type":"duration","x-quader-minimum":"1h","x-quader-maximum":"8760h","default":"720h",
	      "x-quader-env":"QUADER_AUDIT_RETENTION","description":"How long an event is kept (R-OPS-017); older ones go."},
	    "mode":{"type":"string","enum":["a","b"],"default":"a","x-quader-env":"QUADER_AUDIT_MODE","description":"A <mode> | another."}}},
	  "storage":{"type":"object","properties":{
	    "connections":{"type":"array","x-quader-env":"QUADER_STORAGE_CONNECTIONS","default":[],
	      "items":{"type":"object","required":["bucket"],"properties":{
	        "bucket":{"type":"string","minLength":1,"description":"The bucket."},
	        "secret_file":{"type":"string","x-quader-secret":"file-only"}}}},
	    "max":{"type":"integer","minimum":1,"maximum":8,"default":2,"x-quader-env":"QUADER_STORAGE_MAX"}}}}}`
	bastion := `{"type":"object","properties":{"bastion":{"type":"object","properties":{
	  "name":{"type":"string","x-quader-env":"QUADER_BASTION_NAME","default":""}}}}}`
	text, err := configurationPage([]byte(schema), []byte(bastion))
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, text,
		"## `audit`\n\n<details>\n<summary>2 keys</summary>",
		"| `audit.retention` `QUADER_AUDIT_RETENTION` | duration, 1h to 8760h; default `720h` | How long an event is kept; older ones go. |",
		"| `audit.mode` `QUADER_AUDIT_MODE` | one of `a`, `b`; default `a` | A \\<mode\\> \\| another. |",
		"| `storage.connections` `QUADER_STORAGE_CONNECTIONS` | list of objects; default `[]` |  |",
		"| `storage.connections[].bucket` | string, required | The bucket. |",
		"| `storage.connections[].secret_file` | path of a secret file |",
		"| `storage.max` `QUADER_STORAGE_MAX` | integer, 1 to 8; default `2` |",
		"## Bastion", "<summary>bastion · 1 key</summary>", "| `bastion.name` `QUADER_BASTION_NAME` | string; default `\"\"` |")
	loads(t, "configuration.md", text)

	if _, err := configurationPage([]byte(`{"properties":{"x":{"type":"string"}}}`), []byte(bastion)); err == nil {
		t.Error("a node that is neither a key nor a section passed")
	}
}

// TestR_UI_050_TheHelmValuesReference: a banner starts a group with the text below it; a leaf is a value with its default as YAML and
// its comments; a map is walked and is a value only with a comment of its own; a commented-out block is an example, of the key it
// follows or, inside a head comment, of the value it names.
func TestR_UI_050_TheHelmValuesReference(t *testing.T) {
	values := `# The chart's header.

# ── Global (R-HA-001) ─────────
# What every pod shares.
global:
  imageRegistry: ""                     # empty = image.registry
  pullSecrets: [a, b]

# ── api Deployment ─────────
api:
  resources:                            # ha-and-helm.md
    requests: {cpu: 500m}
  edge:                                 # stage 1 of the blocking
    burst: 10
  # The scanning, which <fullname> runs. Every key has a default.
  # scan:
  #   enabled: true
  replicaCount: 2                       # ignored when autoscaling.enabled
endpoints: {}                           # example:
#  customers:
#    port: 8443
`
	text, err := helmValuesPage([]chart{{name: "demo", values: []byte(values)}})
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, text,
		"## Chart `demo`",
		"<summary>Global · 2 values</summary>\n\nWhat every pod shares.",
		"| `global.imageRegistry` | `\"\"`; empty = image.registry |",
		"| `global.pullSecrets` | `[a, b]` |",
		"<summary>api Deployment · 5 values</summary>",
		"| `api.resources.requests.cpu` | `500m` |",
		"| `api.edge` | stage 1 of the blocking |",
		"| `api.replicaCount` | `2`; ignored when autoscaling.enabled |",
		"The scanning, which \\<fullname\\> runs. Every key has a default.\n\nAn example of `api.scan`:\n\n```yaml\nscan:\n  enabled: true\n```",
		"An example of `endpoints`:\n\n```yaml\ncustomers:\n  port: 8443\n```")
	if strings.Contains(string(text), "`api.resources` |") {
		t.Error("a map whose comment only names a page of the specification is a value")
	}
	if strings.Contains(string(text), "header") {
		t.Error("the file's header is on the page")
	}
	loads(t, "helm-values.md", text)
}

// TestR_UI_050_AnExampleOfAnEmptyListOrMapInsideAMapIsThatValues: yaml.v3 hangs the comment below an empty list or map inside a map on
// the key that follows it; its commented entries are that value's example, not the next key's description (the chart's
// secrets.storageConnections, secrets.oidc and secrets.upstreamAccounts were rendered as the text of the value after them).
func TestR_UI_050_AnExampleOfAnEmptyListOrMapInsideAMapIsThatValues(t *testing.T) {
	values := `secrets:
  connections: []                       # example:
  #  - id: default
  #    existingSecret: s3
  #  - id: second
  accounts: {}                          # example:
  #  hub:
  #    existingSecret: hub
  valkey:
    existingSecret: ""                  # required
`
	text, err := helmValuesPage([]chart{{name: "demo", values: []byte(values)}})
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, text,
		"| `secrets.accounts` | `{}`; example: |",
		"| `secrets.valkey.existingSecret` | `\"\"`; required |",
		"An example of `secrets.connections`:\n\n```yaml\n- id: default\n  existingSecret: s3\n- id: second\n```",
		"An example of `secrets.accounts`:\n\n```yaml\nhub:\n  existingSecret: hub\n```")
	for _, wrong := range []string{"| `secrets.accounts` | `{}`; - id", "| `secrets.valkey` |"} {
		if strings.Contains(string(text), wrong) {
			t.Errorf("an example is the text of the value after it: %q", wrong)
		}
	}
}

// TestR_UI_050_TheAPIReference: the operations by tag in the order of the document's tags, each with its permission in words; a form
// of the declaration the generator does not know, and a tag the document does not list, stop it.
func TestR_UI_050_TheAPIReference(t *testing.T) {
	doc := `openapi: 3.1.0
tags:
  - {name: system, description: "Liveness (R-API-001)."}
  - {name: repositories, description: Repositories.}
paths:
  /api/v1/projects/{projectKey}/repositories/{repoKey}/items:
    get:
      summary: The items | a list
      tags: [repositories]
      x-quader-permission: {action: read, repository: path.repoKey, project: path.projectKey, path: query.path}
    delete:
      summary: Delete it
      tags: [repositories]
      x-quader-recent-auth: true
      x-quader-permission: {permission: repositories:delete, project: path.projectKey, projectRole: owner}
  /api/v1/system/ping:
    parameters: []
    get:
      summary: Ping
      tags: [system]
      x-quader-permission: {public: true}
  /api/v1/system/version:
    get:
      summary: Version
      tags: [system]
      x-quader-permission: {authenticated: true, publicSwitch: system.public_version}
  /api/v1/users/{u}/unlock:
    post:
      summary: Unlock
      tags: [system]
      x-quader-permission: {role: admin}
  /api/v1/bastion/handshake:
    get:
      summary: Handshake
      tags: [system]
      x-quader-permission: {bastion: true}
`
	text, err := apiPage([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, text,
		"## `system`\n\nLiveness.\n\n<details>\n<summary>4 operations</summary>",
		"| Ping | `GET` `/api/v1/system/ping` | Anyone |",
		"| Version | `GET` `/api/v1/system/version` | Signed in; anyone while `system.public_version` is on |",
		"| Unlock | `POST` `/api/v1/users/{u}/unlock` | Administrator |",
		"| Handshake | `GET` `/api/v1/bastion/handshake` | Bastion |",
		"<summary>2 operations</summary>",
		"| The items \\| a list | `GET` `/api/v1/projects/{projectKey}/repositories/{repoKey}/items` | `read` on the repository |",
		"| Delete it | `DELETE` `/api/v1/projects/{projectKey}/repositories/{repoKey}/items` | `repositories:delete`, or Owner of the project; a recent sign-in |")
	if strings.Index(string(text), "## `system`") > strings.Index(string(text), "## `repositories`") {
		t.Error("the tags are not in the document's order")
	}
	loads(t, "api.md", text)

	for name, bad := range map[string]string{
		"an unknown form":     strings.Replace(doc, "{public: true}", "{public: true, sometimes: true}", 1),
		"an unknown role":     strings.Replace(doc, "projectRole: owner", "projectRole: guest", 1),
		"a tag not listed":    strings.Replace(doc, "tags: [system]\n      x-quader-permission: {role", "tags: [admin]\n      x-quader-permission: {role", 1),
		"an operation no tag": strings.Replace(doc, "      tags: [system]\n      x-quader-permission: {bastion", "      x-quader-permission: {bastion", 1),
	} {
		if _, err := apiPage([]byte(bad)); err == nil {
			t.Errorf("%s: passed", name)
		}
	}
}

// TestR_UI_050_TheErrorCodesReference: the codes by status, a heading per status with its name, the codes in it in alphabetical order.
func TestR_UI_050_TheErrorCodesReference(t *testing.T) {
	text, err := errorCodesPage([]problemCode{
		{"not_found", 404, "Not found", "Nothing here (R-API-009)."},
		{"forbidden", 403, "Forbidden", "Not for you."},
		{"invalid_token", 401, "Invalid token", "The token is <bad>."},
		{"credentials_required", 401, "Credentials required", "None sent."},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, text,
		"## 401 Unauthorized\n\n<details>\n<summary>2 codes</summary>",
		"| `credentials_required` | **Credentials required.** None sent. |\n| `invalid_token` | **Invalid token.** The token is \\<bad\\>. |",
		"## 404 Not Found", "| `not_found` | **Not found.** Nothing here. |")
	if strings.Index(string(text), "## 401") > strings.Index(string(text), "## 403") {
		t.Error("the statuses are not in order")
	}
	loads(t, "error-codes.md", text)
	if _, err := errorCodesPage([]problemCode{{"odd", 599, "Odd", "Odd."}}); err == nil {
		t.Error("a status without a name passed")
	}
}

// TestR_UI_050_TheAuditEventsReference: the stored event types by category in the filter's order, each with how it is recorded and the
// members of its details; an event that is not stored is left out; an unknown category or mode stops the generator.
func TestR_UI_050_TheAuditEventsReference(t *testing.T) {
	categories := []string{"auth", "token", "content"}
	text, err := auditEventsPage(categories, []auditEvent{
		{"token.created", "token", "transactional", []string{"scope", "ttl"}},
		{"auth.login.succeeded", "auth", "async", []string{"method"}},
		{"artifact.cached", "content", "none", nil},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, text,
		"## `auth`\n\n<details>\n<summary>1 event</summary>",
		"| `auth.login.succeeded` | after the request | `method` |",
		"| `token.created` | with the change | `scope`, `ttl` |")
	if strings.Contains(string(text), "artifact.cached") || strings.Contains(string(text), "## `content`") {
		t.Error("an event that is not stored is on the page")
	}
	loads(t, "audit-events.md", text)
	if _, err := auditEventsPage(categories, []auditEvent{{"x.y", "webhook", "async", nil}}); err == nil {
		t.Error("an unknown category passed")
	}
	if _, err := auditEventsPage(categories, []auditEvent{{"x.y", "auth", "later", nil}}); err == nil {
		t.Error("an unknown mode passed")
	}
}

// TestR_UI_050_ReferencesToTheSpecificationAreLeftOut: a bracket that holds only identifiers or page names of the specification goes,
// a bracket that says more keeps what it says; an identifier in running text stays.
func TestR_UI_050_ReferencesToTheSpecificationAreLeftOut(t *testing.T) {
	for in, want := range map[string]string{
		"Kept (R-ANS-009).":                         "Kept.",
		"Kept (R-ANS-008, R-ANS-031) as well.":      "Kept as well.",
		"Tokens (R-AUTH-027 to R-AUTH-030).":        "Tokens.",
		"Damaged (storage.md R-STOR-027) copies.":   "Damaged copies.",
		"Refused (409, R-AUTHZ-033 rule 5).":        "Refused (409).",
		"Measured (0.2 to 1.8 s, R-HA-059).":        "Measured (0.2 to 1.8 s).",
		"Endpoints (docs/spec/endpoints.md)":        "Endpoints",
		"A port (8080) and a list (a, b).":          "A port (8080) and a list (a, b).",
		"The rules of R-NPM-002 apply.":             "The rules of R-NPM-002 apply.",
		"Per decision (Q-AUTHZ-206, Q-REPO-212); X": "Per decision; X",
	} {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
	if got := cell("a `x|y` and | b * c_d"); got != "a `x\\|y` and \\| b \\* c\\_d" {
		t.Errorf("cell = %q", got)
	}
}

// TestR_UI_050_TheReferenceNamesEverythingOfItsSources: every key of the two configuration trees, every value of the two charts, every
// operation of the management API, every problem code and every stored event type is on the committed page of the reference, so a
// source that gained an entry without `go generate ./internal/manual` fails here as well as in `make generate-check`.
func TestR_UI_050_TheReferenceNamesEverythingOfItsSources(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	onPage := func(page string, names []string) {
		t.Helper()
		text := read(referenceDir + "/" + page)
		for _, n := range names {
			if !strings.Contains(text, code(n)) {
				t.Errorf("%s lacks %s; run go generate ./internal/manual", page, code(n))
			}
		}
	}

	var keys []string
	for _, f := range []string{"internal/config/schema.json", "internal/config/bastion.schema.json"} {
		ks, err := configKeys([]byte(read(f)))
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range ks {
			keys = append(keys, k.path)
		}
	}
	onPage("configuration.md", keys)

	var values []string
	charts := []string{
		"deploy/helm/quader/values.yaml", "deploy/helm/quader-bastion/values.yaml", "deploy/helm/quader-docs/values.yaml",
		"deploy/helm/quader/charts/quader-docs-search/values.yaml",
	}
	for _, f := range charts {
		groups, err := helmGroups([]byte(read(f)))
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range groups {
			for _, v := range g.values {
				values = append(values, v.path)
			}
		}
	}
	onPage("helm-values.md", values)

	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal([]byte(read("api/openapi.yaml")), &spec); err != nil {
		t.Fatal(err)
	}
	var ops []string
	for p, item := range spec.Paths {
		for m := range item {
			if isMethod(m) {
				ops = append(ops, " | "+code(strings.ToUpper(m))+" "+code(p)+" | ")
			}
		}
	}
	api := read(referenceDir + "/api.md")
	for _, op := range ops {
		if !strings.Contains(api, op) {
			t.Errorf("api.md lacks the row %s; run go generate ./internal/manual", op)
		}
	}

	var codes []string
	for _, c := range errs.Codes() {
		codes = append(codes, c.Code)
	}
	onPage("error-codes.md", codes)

	events, err := auditEvents()
	if err != nil {
		t.Fatal(err)
	}
	var stored []string
	for _, e := range events {
		if e.Mode != "none" {
			stored = append(stored, e.Name)
		}
	}
	onPage("audit-events.md", stored)
	if len(keys) < 700 || len(values) < 700 || len(ops) < 400 || len(codes) < 300 || len(stored) < 200 {
		t.Errorf("the sources were not read whole: %d keys, %d values, %d operations, %d codes, %d events",
			len(keys), len(values), len(ops), len(codes), len(stored))
	}
}
