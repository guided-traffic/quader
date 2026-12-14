//go:build e2e

package e2e

// npm's trusted publishing with the real clients (formats/npm.md R-NPM-022): npm 11, pnpm 11 and Yarn 4, run with GITLAB_CI and an
// ID token of the issuer double in NPM_ID_TOKEN and no configured credential, post the token to the exchange and publish with the
// token it answers. npm posts at the host root, which the edge sends to the role api, pnpm and Yarn below the registry URL, which
// the edge's /api prefix sends to the role packages (ha-and-helm.md Q-HA-72): this is the one tier that sees both roles answer
// through the chart's edge. One small package per client; the
// installation is the npm set's (npmFx) with a CI issuer for the double and one mapping that grants deploy of the run's scope.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// npmTrustedIssuer is the issuer the test registers for the double. It is the CI set's name: an issuer URL is registered once
// (ci_issuers.issuer is unique), and the CI set's fixture deletes an earlier run's issuer of this name as this test does.
const npmTrustedIssuer = ciIssuerName

// npmTrusted is the CI side of the test: the double and the run's scope, which the mapping grants deploy of in npm-local and read
// of in npm-all.
type npmTrusted struct {
	dbl   *oidcDouble
	scope string
}

// npmTrustedFx registers the double as a CI issuer with the default audiences (the base URL and npm:<its host>, R-CI-001) and a
// mapping for the double's default claims (a protected tag of namespace 4711) that grants read and deploy of @<scope>/* in
// npm-local and read of it in npm-all. Both are deleted when the test ends.
func npmTrustedFx(t *testing.T, fx *npmFixture) *npmTrusted {
	t.Helper()
	adm := fx.adm
	tp := &npmTrusted{dbl: double(t, "oidcstub", "QUADER_E2E_OIDCSTUB_HOST"), scope: "tp" + fx.run}
	tp.dbl.resetAll(t)
	drop := func() {
		if r := adm.do(http.MethodDelete, "/api/v1/ci/issuers/"+npmTrustedIssuer+"?cascade=true", nil); r.Status != 204 && r.Status != 404 {
			t.Errorf("delete the issuer %s: %s", npmTrustedIssuer, r)
		}
	}
	drop()
	t.Cleanup(drop)
	adm.do(http.MethodPost, "/api/v1/ci/issuers", map[string]any{
		"name": npmTrustedIssuer, "kind": "gitlab", "issuer": tp.dbl.issuer(), "publicIssuer": false, "caBundleRef": ciCABundleRef,
		"description": "end-to-end tests: npm trusted publishing with the issuer double",
	}).want(t, "register the issuer double", 201)
	adm.do(http.MethodPost, "/api/v1/ci/issuers/"+npmTrustedIssuer+"/mappings", map[string]any{
		"name": "npm-trusted-publishing", "priority": 10,
		"match": map[string]any{"all": []any{
			map[string]any{"claim": "namespace_id", "equals": "4711"},
			map[string]any{"claim": "ref_type", "equals": "tag"},
			map[string]any{"claim": "ref_protected", "equals": true},
			map[string]any{"claim": "pipeline_source", "in": []string{"push", "web"}},
		}},
		// The clients publish through npm-all, whose gate needs read on it (authorization.md R-AUTHZ-009 rules 1 and 5), and the write
		// is decided on npm-local, its deployment target, as for every credential.
		"grants": map[string]any{"inline": []any{map[string]any{
			"repositories": []string{repoRef(npmLocalKey)}, "packages": map[string]any{"include": []string{"@" + tp.scope + "/*"}},
			"actions": []string{"read", "deploy"},
		}, map[string]any{
			"repositories": []string{repoRef(npmAllKey)}, "packages": map[string]any{"include": []string{"@" + tp.scope + "/*"}},
			"actions": []string{"read"},
		}}},
	}).want(t, "create the mapping npm-trusted-publishing", 201)
	return tp
}

// idToken is an ID token of a GitLab job of the default claims with the audience pnpm requires of NPM_ID_TOKEN (npm:<registry host>)
// and a private project, so npm does not try to add provenance.
func (tp *npmTrusted) idToken(t testing.TB, host string) string {
	t.Helper()
	return tp.dbl.mint(t, map[string]any{"aud": "npm:" + host, "project_visibility": "private"}, nil)
}

// trustedDir writes a package of about 1 KiB and the client's registry configuration without any credential: Yarn exchanges only
// when neither npmAuthToken nor npmAuthIdent is configured, npm and pnpm only send the ID token where no token is set.
func (c *npmClient) trustedDir(name string) string {
	c.t.Helper()
	dir := c.dir("tp-" + strings.NewReplacer("@", "", "/", "-").Replace(name))
	pkg, _ := json.MarshalIndent(map[string]any{"name": name, "version": "1.0.0", "description": "quader end-to-end test package", "license": "MIT"}, "", "  ")
	c.sh("/work", `rm -rf "`+dir+`" && mkdir -p "`+dir+`"`)
	c.write(dir+"/package.json", string(pkg)+"\n")
	c.write(dir+"/index.js", fmt.Sprintf("module.exports = %q;\n", name))
	reg := registryURL(c.t, c.hostName(), c.registryKey)
	switch c.family() {
	case "yarn4":
		c.write(dir+"/.yarnrc.yml", fmt.Sprintf("npmRegistryServer: %q\n", reg))
		c.write(dir+"/yarn.lock", "")
		c.must(dir, "install")
	case "pnpm":
		c.write(c.home()+"/.npmrc", "registry="+reg+"\n")
	default:
		c.write(dir+"/.npmrc", "registry="+reg+"\n")
	}
	return dir
}

func TestNPMTrustedPublishing(t *testing.T) {
	fx := npmFx(t)
	tp := npmTrustedFx(t, fx)
	pods := npmClientCount(t)
	for i, row := range []string{"npm11", "pnpm11", "yarn4"} {
		t.Run("R-NPM-022 "+row+" publishes with NPM_ID_TOKEN and no credential", func(t *testing.T) {
			c := newNPMClient(t, fx, row, i%pods)
			c.token = ""
			name := "@" + tp.scope + "/" + row
			dir := c.trustedDir(name)
			env := []string{"GITLAB_CI=true", "CI=true", "NPM_ID_TOKEN=" + tp.idToken(t, c.hostName())}
			if r := c.exec(dir, env, append([]string{c.row}, c.publishCmd("1.0.0")...)...); r.Code != 0 {
				t.Fatalf("%s publish exited %d:\n%s", row, r.Code, tailLines(r.Out, 40))
			}
			fx.registryDoc(t, npmAllKey, name).want(t, "the document of "+name, 200)
		})
	}
	t.Run("R-NPM-022 npm11 cannot publish a package the mapping does not grant", func(t *testing.T) {
		c := newNPMClient(t, fx, "npm11", 0)
		c.token = ""
		name := "e2e-tp-" + fx.run + "-ungranted"
		dir := c.trustedDir(name)
		env := []string{"GITLAB_CI=true", "CI=true", "NPM_ID_TOKEN=" + tp.idToken(t, c.hostName())}
		if r := c.exec(dir, env, "npm11", "publish"); r.Code == 0 {
			t.Fatalf("npm11 published %s:\n%s", name, tailLines(r.Out, 40))
		}
		if r := fx.registryDoc(t, npmAllKey, name); r.Status != 404 {
			t.Fatalf("the document of %s answered %d", name, r.Status)
		}
	})
}
