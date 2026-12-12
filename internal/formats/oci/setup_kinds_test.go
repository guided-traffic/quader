package oci

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// R-OCI-054: wkg's snippets. wkg has no login: the credential is two variables of the shell, the token by reference, never on a command
// line; without a credential the shell asks for it, and at a Bastion a public repository's configure renders nothing. It pulls a component
// into a file and pushes one from a file, on a host as on a remote's bound host, whose prefix is the host alone.
func TestR_OCI_054_TheWkgSnippets(t *testing.T) {
	for _, prefix := range []string{"quader.example.com:8443/web/wasm", "wasm.example.com:8443"} {
		data := func(auth bool) formats.SetupData {
			return formats.SetupData{RegistryURL: "https://" + prefix + "/", ImagePrefix: prefix, Repository: "web/wasm", RequiresAuth: auth}
		}
		want := map[string]struct{ auth, anonymous string }{
			"wkg.shell.configure": {
				"export WKG_OCI_USERNAME=quader\nexport WKG_OCI_PASSWORD=\"${QUADER_TOKEN}\"",
				"export WKG_OCI_USERNAME=quader\nread -rs WKG_OCI_PASSWORD && export WKG_OCI_PASSWORD",
			},
			"wkg.install": {auth: "wkg oci pull " + prefix + "/<package> -o component.wasm"},
			"wkg.publish": {auth: "wkg oci push " + prefix + "/mycomponent:0.1.0 component.wasm"},
		}
		seen := 0
		for _, tpl := range New().SetupTemplates() {
			if tpl.Client != ClientWkg {
				continue
			}
			seen++
			w, ok := want[tpl.ID]
			if !ok {
				t.Errorf("%s: a snippet the test does not know", tpl.ID)
				continue
			}
			if got := strings.TrimSpace(renderSetup(t, tpl, data(true))); got != w.auth {
				t.Errorf("%s:\n got %s\nwant %s", tpl.ID, got, w.auth)
			}
			if tpl.Section == "install" && (tpl.VersionSpec != ":"+formats.SetupVersionRef || tpl.PackageExample != exampleComponent) {
				t.Errorf("%s: the tag is %q, the example %q", tpl.ID, tpl.VersionSpec, tpl.PackageExample)
			}
			if tpl.Section != "configure" {
				continue
			}
			if got := strings.TrimSpace(renderSetup(t, tpl, data(false))); got != w.anonymous {
				t.Errorf("%s without a credential:\n got %s\nwant %s", tpl.ID, got, w.anonymous)
			}
			bastion := data(false)
			bastion.Bastion = true
			if got := strings.TrimSpace(renderSetup(t, tpl, bastion)); got != "" {
				t.Errorf("%s at a Bastion: %q", tpl.ID, got)
			}
		}
		if seen != len(want) {
			t.Errorf("wkg has %d snippets, want %d", seen, len(want))
		}
	}
}

// R-OCI-053: a build cache's install is Buildx's, in two forms for the kind build-cache alone: one build reads the cache, the next reads
// it and writes it back with every layer. No form pulls.
func TestR_OCI_053_BuildxReadsAndWritesTheCache(t *testing.T) {
	const prefix = "quader.example.com/web/docker-local"
	ref := "type=registry,ref=" + prefix + "/<package>"
	want := map[string]string{
		"docker.cache-from.install": "docker buildx build --cache-from " + ref + " .",
		"docker.cache-to.install":   "docker buildx build --cache-from " + ref + " --cache-to " + ref + ",mode=max .",
	}
	data := formats.SetupData{RegistryURL: "https://" + prefix + "/", ImagePrefix: prefix, Repository: "web/docker-local", RequiresAuth: true}
	for _, tpl := range New().SetupTemplates() {
		if tpl.Kind != kindBuildCache {
			continue
		}
		w, ok := want[tpl.ID]
		if !ok {
			t.Errorf("%s: a snippet of the kind the test does not know", tpl.ID)
			continue
		}
		delete(want, tpl.ID)
		if tpl.Client != ClientDocker || tpl.Section != "install" || tpl.VersionSpec != ":"+formats.SetupVersionRef || tpl.PackageExample != exampleCache {
			t.Errorf("%s: client %s, section %s, tag %q, example %q", tpl.ID, tpl.Client, tpl.Section, tpl.VersionSpec, tpl.PackageExample)
		}
		if got := strings.TrimSpace(renderSetup(t, tpl, data)); got != w {
			t.Errorf("%s:\n got %s\nwant %s", tpl.ID, got, w)
		}
	}
	for id := range want {
		t.Errorf("no template %s", id)
	}
}
