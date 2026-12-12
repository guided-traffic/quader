package oci

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// R-OCI-050: the snippets of the four clients of models. Each signs in to the registry's host (Model Runner looks a credential up by the
// exact host, kit and oras name a registry, modctl's credential file is keyed by it) with the token on standard input only, pulls and
// pushes "<image prefix>/<name>:<tag>", and at a Bastion a public repository's login renders nothing. Model Runner's mirror of Docker
// Hub's names is a remote repository's bound host.
func TestR_OCI_050_TheModelClientsSnippets(t *testing.T) {
	const host, prefix = "quader.example.com:8443", "quader.example.com:8443/ai/models"
	data := func(auth bool) formats.SetupData {
		return formats.SetupData{RegistryURL: "https://" + prefix + "/", ImagePrefix: prefix, Repository: "ai/models", RequiresAuth: auth}
	}
	want := map[string]struct{ auth, anonymous string }{
		"docker-model.shell.configure": {
			`printf '%s' "${QUADER_TOKEN}" | docker login ` + host + ` --username quader --password-stdin`,
			`docker login ` + host + ` --username quader`,
		},
		"modctl.shell.configure": {
			`printf '{"auths":{"%s":{"username":"quader","password":"%s"}}}' ` + host + ` "${QUADER_TOKEN}" | modctl login --authfile /dev/stdin ` + host,
			`modctl login --username quader ` + host,
		},
		"kit.shell.configure": {
			`printf '%s' "${QUADER_TOKEN}" | kit login ` + host + ` --username quader --password-stdin`,
			`kit login ` + host + ` --username quader`,
		},
		"oras.shell.configure": {
			`printf '%s' "${QUADER_TOKEN}" | oras login ` + host + ` --username quader --password-stdin`,
			`oras login ` + host + ` --username quader`,
		},
		"docker-model.install": {auth: "docker model pull " + prefix + "/<package>"},
		"modctl.install":       {auth: "modctl pull " + prefix + "/<package>"},
		"kit.install":          {auth: "kit pull " + prefix + "/<package>\nkit unpack " + prefix + "/<package> -d ./model"},
		"oras.install":         {auth: "oras pull " + prefix + "/<package>"},
		"docker-model.publish": {auth: `docker model package --gguf "$PWD/model.gguf" --push ` + prefix + "/mymodel:1.0"},
		"modctl.publish":       {auth: "modctl build -f Modelfile -t " + prefix + "/mymodel:1.0 .\nmodctl push " + prefix + "/mymodel:1.0"},
		"kit.publish":          {auth: "kit pack . -t " + prefix + "/mymodel:1.0\nkit push " + prefix + "/mymodel:1.0"},
		"oras.publish":         {auth: "oras push " + prefix + "/mymodel:1.0 ./model.gguf"},
	}
	seen := map[string]bool{}
	for _, tpl := range New().SetupTemplates() {
		if !slices.Contains(ModelClients(), tpl.Client) {
			continue
		}
		seen[tpl.ID] = true
		if tpl.ID == "docker-model.mirror.configure" {
			continue
		}
		w, ok := want[tpl.ID]
		if !ok {
			t.Errorf("%s: a snippet the test does not know", tpl.ID)
			continue
		}
		if got := strings.TrimSpace(renderSetup(t, tpl, data(true))); got != w.auth {
			t.Errorf("%s:\n got %s\nwant %s", tpl.ID, got, w.auth)
		}
		if tpl.Section == "install" && (tpl.VersionSpec != ":"+formats.SetupVersionRef || tpl.PackageExample != exampleModel) {
			t.Errorf("%s: the tag is %q, the example %q", tpl.ID, tpl.VersionSpec, tpl.PackageExample)
		}
		if tpl.Section != "configure" {
			continue
		}
		// The token is an argument of the shell's printf, a builtin, never of the client.
		for _, line := range strings.Split(w.auth, "\n") {
			if _, client, _ := strings.Cut(line, "|"); strings.Contains(client, "QUADER_TOKEN") {
				t.Errorf("%s: the token reaches the client's arguments: %s", tpl.ID, line)
			}
		}
		// Without a credential the login asks for the token; at a Bastion a public repository's login renders nothing (R-BAS-104).
		if got := strings.TrimSpace(renderSetup(t, tpl, data(false))); got != w.anonymous {
			t.Errorf("%s without a credential:\n got %s\nwant %s", tpl.ID, got, w.anonymous)
		}
		bastion := data(false)
		bastion.Bastion = true
		if got := strings.TrimSpace(renderSetup(t, tpl, bastion)); got != "" {
			t.Errorf("%s at a Bastion: %q", tpl.ID, got)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("no template %s", id)
		}
	}

	// Model Runner's mirror: a remote repository's snippet on a bound host, nothing without one or at a Bastion (which binds none).
	for _, tpl := range New().SetupTemplates() {
		if tpl.ID != "docker-model.mirror.configure" {
			continue
		}
		if !slices.Equal(tpl.Classes, []formats.Class{formats.Remote}) {
			t.Errorf("the mirror is for %v", tpl.Classes)
		}
		bound := data(true)
		bound.BoundHost = "hub.example.com:8443"
		if got := strings.TrimSpace(renderSetup(t, tpl, bound)); got != "export MODEL_RUNNER_REGISTRY_MIRRORS=https://hub.example.com:8443" {
			t.Errorf("on a bound host: %q", got)
		}
		if got := strings.TrimSpace(renderSetup(t, tpl, data(true))); got != "" {
			t.Errorf("without a bound host: %q", got)
		}
		return
	}
	t.Error("no mirror template")
}
