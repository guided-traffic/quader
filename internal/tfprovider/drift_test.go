package tfprovider

import (
	"net/http"
	"strings"
	"testing"
)

// What another writer changed since the last apply, seen through the protocol (protocol_test.go).

const (
	remoteJSON = `{"key":"npm-remote","project":"web","class":"remote","format":"npm","remote":{"url":"https://registry.example.com/",
"authMode":"basic","username":"ci","password":{"set":true,"version":1},"limits":{}}}`
	headersJSON = `{"key":"npm-remote","project":"web","class":"remote","format":"npm","remote":{"url":"https://registry.example.com/",
"headers":[{"name":"X-Api-Key","sensitive":true,"value":{"set":true,"version":1}},{"name":"X-Region-Key","sensitive":true,"value":{"set":true,"version":1}}]}}`
	virtualJSON = `{"key":"npm","project":"web","class":"virtual","format":"npm","virtual":{"members":["npm-local"],"deployTarget":"npm-local"}}`
	policyJSON  = `{"name":"publishers","description":"","resources":{"repositories":["npm-local"],"packages":{"include":[],"exclude":[]},
"paths":{"include":[],"exclude":[]}},"entries":[{"principal":"group:web","actions":["read"]}]}`
	mappingJSON = `{"name":"release","issuer":"gitlab","description":"","priority":10,"enabled":true,
"match":{"claim":"ref","equals":"main"},"grants":{"policies":["publishers"]},"maxTtlSeconds":null,"options":{"allowUnprotectedRefs":false},"labels":{}}`
	memberJSON = `{"principal":"group:web","role":"developer","name":"web","kind":"group","addedAt":"2026-12-10T10:00:00Z","addedBy":"user:root"}`
	themeJSON  = `{"theme":"cold","declared":false}`
)

const secretOfTheTest = "s3cret-" + "of-the-test"

func remoteConfig(over map[string]any) map[string]any {
	c := map[string]any{
		"project": "web", "key": "npm-remote", "class": "remote", "format": "npm", "remote_password_wo": secretOfTheTest,
		"remote": map[string]any{"url": "https://registry.example.com/", "auth_mode": "basic", "username": "ci"},
	}
	for k, v := range over {
		c[k] = v
	}
	return c
}

// TestR_TFP_008_AReplacedSecretIsDrift: the version of a write-only value is stored beside it, so a value another writer replaced, which
// has another version or none, is a change the next plan shows and the apply sends again; a value the server still holds is not, nor
// after an import. The version a value is given without is 0.
func TestR_TFP_008_AReplacedSecretIsDrift(t *testing.T) {
	sent := func(version string) string {
		return `PATCH /api/v1/projects/web/repositories/npm-remote {"remote":{"password":{"value":"` + secretOfTheTest + `","version":` + version + `}}}`
	}
	unversioned := with(t, remoteJSON, "/remote/password", map[string]any{"set": true})
	zero := with(t, remoteJSON, "/remote/password", map[string]any{"set": true, "version": 0})
	for _, c := range []struct {
		what, stored, next string
		version            any
		want               string // the write; "" for none
	}{
		{"the stored value is the configuration's", remoteJSON, "", 1, ""},
		{"replaced in the screen", unversioned, remoteJSON, 1, sent("1")},
		{"replaced by a writer with a version of its own", with(t, remoteJSON, "/remote/password", map[string]any{"set": true, "version": 7}), remoteJSON, 1, sent("1")},
		{"no version configured, the value still the provider's", zero, "", nil, ""},
		{"no version configured, replaced in the screen", unversioned, zero, nil, sent("0")},
	} {
		t.Run(c.what, func(t *testing.T) {
			o := newObject(t, &object{doc: c.stored, next: []string{c.next}})
			r := newRun(t, o, "quader_repository")
			r.adopt("web/npm-remote")
			cfg := remoteConfig(map[string]any{"remote_password_wo_version": c.version})
			p := r.plan(cfg)
			if p.changes != (c.want != "") {
				t.Fatalf("the plan changes %v, want %v", p.changes, c.want != "")
			}
			if !p.changes {
				return
			}
			o.writes()
			if s := r.apply(p); s != "" {
				t.Fatal(s)
			}
			if got, _ := o.writes(); len(got) != 1 || got[0] != c.want {
				t.Errorf("the apply sent %q, want %q", got, c.want)
			}
			r.settled(cfg)
		})
	}
	t.Run("a header's value replaced", func(t *testing.T) {
		replaced := strings.Replace(headersJSON, `"value":{"set":true,"version":1}},`, `"value":{"set":true}},`, 1)
		o := newObject(t, &object{doc: headersJSON, next: []string{headersJSON}})
		r := newRun(t, o, "quader_repository")
		r.adopt("web/npm-remote")
		cfg := map[string]any{
			"project": "web", "key": "npm-remote", "class": "remote", "format": "npm", "remote_headers_wo_version": 1,
			"remote_headers_wo": map[string]any{"X-Api-Key": secretOfTheTest, "X-Region-Key": "eu"},
			"remote":            map[string]any{"url": "https://registry.example.com/"},
		}
		if p := r.plan(cfg); p.changes {
			t.Fatal("the stored values are the configuration's, and the plan changes")
		}
		o.doc = replaced
		r.refresh()
		p := r.plan(cfg)
		if !p.changes {
			t.Fatal("a replaced header plans no change")
		}
		o.writes()
		if s := r.apply(p); s != "" {
			t.Fatal(s)
		}
		want := `PATCH /api/v1/projects/web/repositories/npm-remote {"remote":{"headers":[{"name":"X-Api-Key","sensitive":true,"value":{"value":"` +
			secretOfTheTest + `","version":1}},{"name":"X-Region-Key","sensitive":true,"value":{"value":"eu","version":1}}]}}`
		if got, _ := o.writes(); len(got) != 1 || got[0] != want {
			t.Errorf("the apply sent %q, want %q", got, want)
		}
		r.settled(cfg)
	})
	t.Run("a create sends the version", func(t *testing.T) {
		o := newObject(t, &object{next: []string{zero}})
		r := newRun(t, o, "quader_repository")
		cfg := remoteConfig(nil)
		if s := r.apply(r.plan(cfg)); s != "" {
			t.Fatal(s)
		}
		if got, _ := o.writes(); len(got) != 1 || !strings.Contains(got[0], `"password":{"value":"`+secretOfTheTest+`","version":0}`) {
			t.Errorf("the create sent %q", got)
		}
		r.settled(cfg)
	})
	t.Run("a version without a value is refused", func(t *testing.T) {
		r := newRun(t, newObject(t, &object{}), "quader_repository")
		if s := r.validate(remoteConfig(map[string]any{"remote_password_wo": nil, "remote_password_wo_version": 1})); !strings.Contains(s, "A version without a value") {
			t.Errorf("answered %q", s)
		}
		if s := r.validate(remoteConfig(map[string]any{"remote_password_wo_version": 1})); s != "" {
			t.Error(s)
		}
	})
	t.Run("without a value the stored one stays", func(t *testing.T) {
		o := newObject(t, &object{doc: unversioned})
		r := newRun(t, o, "quader_repository")
		r.adopt("web/npm-remote")
		if p := r.plan(remoteConfig(map[string]any{"remote_password_wo": nil})); p.changes {
			t.Error("a password the configuration does not give plans a change")
		}
	})
}

// TestR_TFP_007_ANullableMemberLeftOutIsCleared: a member whose null has a meaning is planned as null when the configuration leaves it
// out, and the patch clears it; a block the configuration leaves out as a whole keeps the server's values.
func TestR_TFP_007_ANullableMemberLeftOutIsCleared(t *testing.T) {
	o := newObject(t, &object{doc: virtualJSON, next: []string{with(t, virtualJSON, "/virtual/deployTarget", nil)}})
	r := newRun(t, o, "quader_repository")
	r.adopt("web/npm")
	cfg := map[string]any{"project": "web", "key": "npm", "class": "virtual", "format": "npm"}
	if p := r.plan(cfg); p.changes {
		t.Error("a block left out plans a change")
	}
	cfg["virtual"] = map[string]any{"members": []any{"npm-local"}, "deploy_target": "npm-local"}
	if p := r.plan(cfg); p.changes {
		t.Error("the stored deploy target plans a change")
	}
	cfg["virtual"] = map[string]any{"members": []any{"npm-local"}}
	p := r.plan(cfg)
	if got := attribute(t, p.value, "virtual", "deploy_target"); !p.changes || got != "null" {
		t.Fatalf("the plan holds the deploy target %s, want null", got)
	}
	o.writes()
	if s := r.apply(p); s != "" {
		t.Fatal(s)
	}
	if got, _ := o.writes(); len(got) != 1 || got[0] != `PATCH /api/v1/projects/web/repositories/npm {"virtual":{"deployTarget":null}}` {
		t.Errorf("the apply sent %q", got)
	}
	r.settled(cfg)
}

func policyConfig(actions ...any) map[string]any {
	return map[string]any{
		"project": "web", "name": "publishers", "repositories": []any{"npm-local"},
		"entries": []any{map[string]any{"principal": "group:web", "actions": actions}},
	}
}

func mappingConfig(priority int) map[string]any {
	return map[string]any{
		"project": "web", "issuer": "gitlab", "name": "release", "priority": priority, "match": `{"claim":"ref","equals":"main"}`,
		"grants": map[string]any{"policies": []any{"publishers"}},
	}
}

func projectConfig(name, level string) map[string]any {
	return map[string]any{"key": "web", "display_name": name, "visibility": level}
}

// inProject is the answer of a project's visibility change: the project inside a document.
func inProject(r *http.Request, doc string) string {
	if strings.HasSuffix(r.URL.Path, "/visibility") {
		return `{"project":` + doc + `,"changed":true,"blockedRepositories":[]}`
	}
	return doc
}

// TestR_TFP_004_AnUpdateWhoseAnswerWasLostSucceeds: the update takes effect and its answer is lost; the provider's repeat of it is
// refused for its old ETag, and the object read again is as planned, so the apply succeeds. An object another writer changed in
// between fails as before.
func TestR_TFP_004_AnUpdateWhoseAnswerWasLostSucceeds(t *testing.T) {
	for _, c := range []struct {
		what, resource, id string
		doc, next, other   string
		config             map[string]any
	}{
		{
			"a repository", "quader_repository", "web/npm-remote", remoteJSON, with(t, remoteJSON, "/remote/username", "robot"),
			with(t, remoteJSON, "/remote/username", "someone"),
			remoteConfig(map[string]any{"remote_password_wo_version": 1, "remote": map[string]any{
				"url": "https://registry.example.com/", "auth_mode": "basic", "username": "robot",
			}}),
		},
		{
			"a repository's secret", "quader_repository", "web/npm-remote", remoteJSON,
			with(t, remoteJSON, "/remote/password", map[string]any{"set": true, "version": 2}),
			with(t, remoteJSON, "/remote/password", map[string]any{"set": true}),
			remoteConfig(map[string]any{"remote_password_wo_version": 2}),
		},
		{
			"a project's name", "quader_project", "web", projectJSON, with(t, projectJSON, "/displayName", "Web shop"),
			with(t, projectJSON, "/displayName", "Another"), projectConfig("Web shop", "private"),
		},
		{
			"a project's visibility", "quader_project", "web", projectJSON, with(t, projectJSON, "/visibility", "internal"),
			with(t, projectJSON, "/visibility", "public"), projectConfig("Web", "internal"),
		},
		{
			"a policy", "quader_project_policy", "web/publishers", policyJSON,
			strings.Replace(policyJSON, `["read"]`, `["annotate","deploy","read"]`, 1), strings.Replace(policyJSON, `["read"]`, `["delete"]`, 1),
			policyConfig("write"),
		},
		{
			"a CI mapping", "quader_project_ci_mapping", "web/gitlab/release", mappingJSON, with(t, mappingJSON, "/priority", 20),
			with(t, mappingJSON, "/priority", 30), mappingConfig(20),
		},
	} {
		t.Run(c.what, func(t *testing.T) {
			o := newObject(t, &object{doc: c.doc, next: []string{c.next}, lose: 1, wrote: inProject})
			r := newRun(t, o, c.resource)
			r.adopt(c.id)
			p := r.plan(c.config)
			o.writes()
			if s := r.apply(p); s != "" {
				t.Fatal(s)
			}
			if got, reads := o.writes(); len(got) != 2 || got[0] != got[1] || reads != 1 {
				t.Errorf("the apply sent %q and %d reads, want one write twice and one read", got, reads)
			}
			r.settled(c.config)
		})
		t.Run(c.what+" another writer changed", func(t *testing.T) {
			o := newObject(t, &object{doc: c.doc, next: []string{c.next}, lose: 1, after: c.other, wrote: inProject})
			r := newRun(t, o, c.resource)
			r.adopt(c.id)
			if s := r.apply(r.plan(c.config)); !strings.Contains(s, "Changed outside Terraform") || strings.Contains(s, "Nothing was changed") {
				t.Errorf("the apply answered %q", s)
			}
		})
	}
	t.Run("a refusal of the first sending is not read again", func(t *testing.T) {
		o := newObject(t, &object{doc: projectJSON})
		r := newRun(t, o, "quader_project")
		r.adopt("web")
		p := r.plan(projectConfig("Web shop", "private"))
		o.etag++
		o.writes()
		if s := r.apply(p); !strings.Contains(s, "Nothing was changed") {
			t.Errorf("the apply answered %q", s)
		}
		if got, reads := o.writes(); len(got) != 1 || reads != 0 {
			t.Errorf("the apply sent %q and %d reads", got, reads)
		}
	})
}

// TestR_TFP_013_AnUnmarkedObjectPlansItsMarker: for a token whose writes mark, an imported object that is as the code says plans the
// marker, and the apply writes the object as it is; for any other token, and for an object that carries a marker, it plans nothing.
func TestR_TFP_013_AnUnmarkedObjectPlansItsMarker(t *testing.T) {
	list := func(doc string) string { return `{"items":[` + doc + `]}` }
	for _, c := range []struct {
		resource, id, doc string
		config            map[string]any
		read              func(string) string
		want              string
	}{
		{"quader_project", "web", projectJSON, projectConfig("Web", "private"), nil, `PUT /api/v1/projects/web/visibility {"level":"private"}`},
		{
			"quader_project_member", "web/group:web", memberJSON,
			map[string]any{"project": "web", "principal": "group:web", "role": "developer"},
			list,
			`PUT /api/v1/projects/web/members/group:web {"role":"developer"}`,
		},
		{
			"quader_repository", "web/npm-remote", remoteJSON, remoteConfig(map[string]any{"remote_password_wo_version": 1}), nil,
			`PATCH /api/v1/projects/web/repositories/npm-remote {}`,
		},
		{
			"quader_project_policy", "web/publishers", policyJSON, policyConfig("read"), nil,
			`PATCH /api/v1/projects/web/policies/publishers {}`,
		},
		{
			"quader_project_ci_mapping", "web/gitlab/release", mappingJSON, mappingConfig(10), nil,
			`PUT /api/v1/projects/web/ci/mappings/gitlab/release {"name":"release","issuer":"gitlab","description":"","priority":10,"enabled":true,` +
				`"match":{"claim":"ref","equals":"main"},"grants":{"policies":["publishers"]},"maxTtlSeconds":null,` +
				`"options":{"allowUnprotectedRefs":false},"labels":{}}`,
		},
		{"quader_default_theme", defaultThemeID, themeJSON, map[string]any{"theme": "cold"}, nil, `PUT /api/v1/system/theme {"theme":"cold"}`},
	} {
		t.Run(c.resource, func(t *testing.T) {
			marked := with(t, c.doc, "/managedBy", map[string]any{"principal": "ci:gitlab/provisioning:platform", "lastWrite": "2026-12-28T10:00:00Z"})
			o := newObject(t, &object{doc: c.doc, next: []string{marked}, marks: true, read: c.read, wrote: inProject})
			r := newRun(t, o, c.resource)
			r.adopt(c.id)
			p := r.plan(c.config)
			if got := attribute(t, p.value, attrManagedByPipeline); !p.changes || got != "true" {
				t.Fatalf("the plan holds %s=%s, want true", attrManagedByPipeline, got)
			}
			o.writes()
			if s := r.apply(p); s != "" {
				t.Fatal(s)
			}
			if got, _ := o.writes(); len(got) != 1 || got[0] != c.want {
				t.Errorf("the apply sent %q, want %q", got, c.want)
			}
			r.settled(c.config)

			// A person's token, or a pipeline whose choice does not reach the object.
			o = newObject(t, &object{doc: c.doc, read: c.read})
			r = newRun(t, o, c.resource)
			r.adopt(c.id)
			if p := r.plan(c.config); p.changes {
				t.Error("a token whose writes do not mark plans a change")
			}
		})
	}
}

// TestR_TFP_007_TheModeAPresetBringsIsTheServersValue: a remote created from a preset that names what it delivers (R-REPO-062) is sent
// without a delivery, holds the mode the server stored, and plans no change afterwards; a mode the configuration names is sent.
func TestR_TFP_007_TheModeAPresetBringsIsTheServersValue(t *testing.T) {
	const stored = `{"key":"flutter","project":"web","class":"remote","format":"generic","remote":{"url":"https://storage.googleapis.com/","delivery":{"mode":"onlyAllowed"}}}`
	o := newObject(t, &object{next: []string{stored, with(t, stored, "/remote/delivery/mode", "allExceptBlocked")}})
	r := newRun(t, o, "quader_repository")
	remote := map[string]any{"url": "https://storage.googleapis.com/"}
	cfg := map[string]any{"project": "web", "key": "flutter", "class": "remote", "format": "generic", "remote": remote}
	if s := r.apply(r.plan(cfg)); s != "" {
		t.Fatal(s)
	}
	if got, _ := o.writes(); len(got) != 1 || strings.Contains(got[0], "delivery") {
		t.Errorf("the create sent %q, want no delivery", got)
	}
	if got := attribute(t, r.state, "remote", "delivery", "mode"); got != "onlyAllowed" {
		t.Errorf("the state holds the mode %s, want the server's onlyAllowed", got)
	}
	r.settled(cfg)
	remote["delivery"] = map[string]any{"mode": "allExceptBlocked"}
	o.writes()
	if s := r.apply(r.plan(cfg)); s != "" {
		t.Fatal(s)
	}
	if got, _ := o.writes(); len(got) != 1 || got[0] != `PATCH /api/v1/projects/web/repositories/flutter {"remote":{"delivery":{"mode":"allExceptBlocked"}}}` {
		t.Errorf("the change of the mode sent %q", got)
	}
	r.settled(cfg)
}

// TestR_TFP_007_ZeroIsTheLimitsNull: the two limits of a remote whose null has a meaning beside a default that is a number take 0 for it. A
// create and a patch send null, the state holds the 0 the code gives, and an answer's null reads as null where the code gives none. A limit
// left out is not sent and keeps what the server holds.
func TestR_TFP_007_ZeroIsTheLimitsNull(t *testing.T) {
	const none = `{"key":"npm-remote","project":"web","class":"remote","format":"npm","remote":{"url":"https://registry.example.com/",
"limits":{"maxArtifactBytes":null,"maxUpstreamRequestsPerMinute":null}}}`
	const pace = "/remote/limits/maxUpstreamRequestsPerMinute"
	limits := map[string]any{}
	cfg := map[string]any{
		"project": "web", "key": "npm-remote", "class": "remote", "format": "npm",
		"remote": map[string]any{"url": "https://registry.example.com/", "limits": limits},
	}
	o := newObject(t, &object{next: []string{none, with(t, none, pace, 15), none}})
	r := newRun(t, o, "quader_repository")
	step := func(what, want string) {
		t.Helper()
		o.writes()
		if s := r.apply(r.plan(cfg)); s != "" {
			t.Fatalf("%s: %s", what, s)
		}
		if got, _ := o.writes(); len(got) != 1 || !strings.HasSuffix(got[0], want) {
			t.Errorf("%s sent %q, want %s", what, got, want)
		}
		r.settled(cfg)
	}
	limits["max_artifact_bytes"], limits["max_upstream_requests_per_minute"] = 0, 0
	step("a create with 0", `"limits":{"maxArtifactBytes":null,"maxUpstreamRequestsPerMinute":null},"url":"https://registry.example.com/"}}`)
	if got := attribute(t, r.state, "remote", "limits", "max_upstream_requests_per_minute"); got != "0" {
		t.Errorf("the state holds %s, want the code's 0", got)
	}
	limits["max_upstream_requests_per_minute"] = 15
	step("a number", ` {"remote":{"limits":{"maxUpstreamRequestsPerMinute":15}}}`)
	limits["max_upstream_requests_per_minute"] = 0
	step("a number back to 0", ` {"remote":{"limits":{"maxUpstreamRequestsPerMinute":null}}}`)

	imported := newRun(t, o, "quader_repository")
	imported.adopt("web/npm-remote")
	if got := attribute(t, imported.state, "remote", "limits", "max_upstream_requests_per_minute"); got != "null" {
		t.Errorf("a read without a state holds %s, want null", got)
	}
	delete(limits, "max_artifact_bytes")
	delete(limits, "max_upstream_requests_per_minute")
	if p := imported.plan(cfg); p.changes {
		t.Error("a limit left out plans a change")
	}
}
