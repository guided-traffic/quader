//go:build integration

package npm

import (
	"bytes"
	"encoding/json"
	"net/url"
	"testing"
)

// TestR_NPM_036_ATarballDeployedThroughFilesIsServedAsAPublishedVersion: a package tarball put through /files/ at its canonical path
// is a publish of the version its package.json names (R-NPM-036, Q-NPM-96). It answers as the files API answers (201, the item's
// description and Location), the package document then lists the version under latest with the tarball's integrity, and the tarball
// the document addresses is the deployed bytes. A deploy at another path answers 400 npm_deploy_path naming the canonical path and stores
// nothing; one of other bytes for the stored version is npm's 409. A deploy into a virtual repository goes through the dispatcher every
// write uses to its deployment target. The behaviour the files path shares with every deploy (decisions, spooling, limits) is tested once
// in the files area; this is what npm does differently. A few kilobytes, one replica.
func TestR_NPM_036_ATarballDeployedThroughFilesIsServedAsAPublishedVersion(t *testing.T) {
	e := newEnv(t)
	// npm-deploy-all: a virtual repository whose member and deployment target is npm-local, readable and writable by alice.
	e.st.Repository("npm-deploy-all", "virtual", "npm", `{}`)
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'npm-deploy-all' AND m.key = 'npm-local'`)
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, t.id FROM repositories v, repositories t WHERE v.key = 'npm-deploy-all' AND t.key = 'npm-local'`)
	e.st.Policy("npm-deploy-all-writers", []string{"read", "deploy"}, []string{"npm-deploy-all"}, e.alice)
	a := e.replica("web-a")
	p := pkg{Name: "@acme/ui", Version: "1.3.0", Deps: map[string]string{"left-pad": "^1.0.0"}}
	tgz := tarballOf(t, p)

	t.Run("R-NPM-036 another path names the canonical one and stores nothing", func(t *testing.T) {
		e := e.at(t)
		ans := e.st.Do(a, "PUT", "/files/it/npm-local/misc/ui.tgz", e.tokA, tgz)
		if ans.Status != 400 || problemCode(t, ans) != "npm_deploy_path" {
			t.Fatalf("deploy at misc/ui.tgz: %d %s", ans.Status, ans.Body)
		}
		var prob map[string]any
		_ = json.Unmarshal(ans.Body, &prob)
		if prob["canonicalPath"] != "@acme/ui/-/ui-1.3.0.tgz" {
			t.Fatalf("the refusal names %v, want @acme/ui/-/ui-1.3.0.tgz: %s", prob["canonicalPath"], ans.Body)
		}
		if n := e.versions("npm-local", p.Name); n != 0 {
			t.Fatalf("%d versions after a refused deploy", n)
		}
	})

	t.Run("R-NPM-036 the canonical path publishes the version", func(t *testing.T) {
		e := e.at(t)
		ans := e.st.Do(a, "PUT", "/files/it/npm-local/@acme/ui/-/ui-1.3.0.tgz", e.tokA, tgz)
		if ans.Status != 201 {
			t.Fatalf("deploy: %d %s", ans.Status, ans.Body)
		}
		var item struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(ans.Body, &item); err != nil || item.Path != "@acme/ui/-/ui-1.3.0.tgz" || ans.Header.Get("Location") == "" {
			t.Fatalf("the answer is no item description of the tarball: %s (Location %q)", ans.Body, ans.Header.Get("Location"))
		}
		if e.events("npm.publish", p.Name, "") != 1 {
			t.Fatalf("npm.publish events: %d", e.events("npm.publish", p.Name, ""))
		}
	})

	t.Run("R-NPM-036 the package document lists it and its tarball is the deployed bytes", func(t *testing.T) {
		e := e.at(t)
		doc := e.get(a, "npm-local", url.PathEscape(p.Name), e.tokC)
		if doc.Status != 200 {
			t.Fatalf("document: %d %s", doc.Status, doc.Body)
		}
		var d struct {
			DistTags map[string]string `json:"dist-tags"`
			Versions map[string]struct {
				Dependencies map[string]string `json:"dependencies"`
				NPMUser      map[string]string `json:"_npmUser"`
				Dist         struct {
					Integrity, Tarball string
				} `json:"dist"`
			} `json:"versions"`
		}
		if err := json.Unmarshal(doc.Body, &d); err != nil {
			t.Fatal(err)
		}
		v, ok := d.Versions["1.3.0"]
		integrity, _ := digests(tgz)
		if !ok || d.DistTags["latest"] != "1.3.0" || v.Dist.Integrity != integrity || v.Dependencies["left-pad"] != "^1.0.0" || v.NPMUser["name"] != "alice" {
			t.Fatalf("document %s", doc.Body)
		}
		u, err := url.Parse(v.Dist.Tarball)
		if err != nil {
			t.Fatal(err)
		}
		got := e.st.Do(a, "GET", u.EscapedPath(), e.tokC, nil)
		if got.Status != 200 || !bytes.Equal(got.Body, tgz) {
			t.Fatalf("the tarball at %s: %d, %d bytes, want the %d deployed", u.EscapedPath(), got.Status, len(got.Body), len(tgz))
		}
	})

	t.Run("R-NPM-036 a deploy into a virtual repository publishes into its deployment target", func(t *testing.T) {
		e := e.at(t)
		kit := pkg{Name: "@acme/kit", Version: "1.0.0"}
		ans := e.st.Do(a, "PUT", "/files/it/npm-deploy-all/@acme/kit/-/kit-1.0.0.tgz", e.tokA, tarballOf(t, kit))
		if ans.Status != 201 {
			t.Fatalf("deploy through npm-deploy-all: %d %s", ans.Status, ans.Body)
		}
		var item struct {
			Repository, Path string
		}
		if err := json.Unmarshal(ans.Body, &item); err != nil || item.Repository != "it/npm-local" || item.Path != "@acme/kit/-/kit-1.0.0.tgz" {
			t.Fatalf("the answer names no item of the deployment target: %s", ans.Body)
		}
		if n := e.versions("npm-local", kit.Name); n != 1 {
			t.Fatalf("%d versions of %s in npm-local after the deploy through its virtual repository", n, kit.Name)
		}
	})

	t.Run("R-NPM-008 other bytes for the stored version are refused", func(t *testing.T) {
		e := e.at(t)
		other := tarballOf(t, pkg{Name: p.Name, Version: p.Version, Files: map[string]string{"index.js": "changed"}})
		ans := e.st.Do(a, "PUT", "/files/it/npm-local/@acme/ui/-/ui-1.3.0.tgz", e.tokA, other)
		if ans.Status != 409 || problemCode(t, ans) != "npm_version_exists" {
			t.Fatalf("a second deploy of 1.3.0: %d %s", ans.Status, ans.Body)
		}
	})
}
