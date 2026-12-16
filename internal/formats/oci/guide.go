package oci

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the OCI format (R-OCI-030, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, and how
// the Docker CLI and Podman sign in, pull, push (a multi-platform image too), delete, how Helm signs in, pulls and pushes a chart
// (R-OCI-042), how the four clients of models do (R-OCI-050), how Buildx keeps a build cache (R-OCI-053), how wkg signs in, pulls and pushes
// WebAssembly (R-OCI-054), how a client copies an image to another repository (R-OCI-059) and sets a tag back to an earlier image
// (R-OCI-058), and what the Kubernetes image pull secret is, what a host bound to the repository and its Docker Engine mirror change, what an endpoint with exposure rules does not serve, why a Docker Hub remote
// should be authenticated, and what each answer of the registry means. Every statement describes quader as the requirements define it;
// guide_test.go holds each client's sections to its own commands.
func (f *Format) Guide() []formats.GuideSection {
	return supportedOnly(f.Descriptor(), guideSections())
}

// guideSections are all the sections, written for every class the format will have. Signing in is written once for the clients of
// images and charts (Docker, Podman, Helm) and once for the clients of models, whose part "Models" says which packaging each reads
// (R-OCI-050); pulling and pushing once for the clients of images, once for Helm, whose charts have no platforms and whose push names
// no chart (R-OCI-042), once for the clients of models and once for wkg (R-OCI-054). A build cache is Docker's (R-OCI-053); promotion and
// setting a tag back are written for the Docker CLI and ORAS, whose commands they name (R-OCI-059: a client's copy until the platform's
// copy of a version; R-OCI-058: a push by digest, since Quader has no act that moves a tag).
func guideSections() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	images, helm, models, wasm := []string{ClientDocker, ClientPodman}, []string{ClientHelm}, ModelClients(), []string{ClientWkg}
	signIn := []string{ClientDocker, ClientPodman, ClientHelm}
	promote := []string{ClientDocker, ClientORAS}
	return []formats.GuideSection{
		{ID: "oci.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "oci.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "oci.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "oci.models", Topic: formats.GuideWhat, Title: "Models", Clients: models, Markdown: guideText("models")},
		{ID: "oci.wasm", Topic: formats.GuideWhat, Title: "WebAssembly", Clients: wasm, Markdown: guideText("wasm")},
		{ID: "oci.configure", Topic: formats.GuideConfigure, Title: "Sign the client in", Clients: signIn, Markdown: guideText("configure")},
		{ID: "oci.models.configure", Topic: formats.GuideConfigure, Title: "Sign the client in", Clients: models, Markdown: guideText("models-configure")},
		{ID: "oci.wasm.configure", Topic: formats.GuideConfigure, Title: "Sign the client in", Clients: wasm, Markdown: guideText("wasm-configure")},
		{ID: "oci.authenticate", Topic: formats.GuideAuthenticate, Title: "Which credential the client sends", Markdown: guideText("authenticate")},
		{ID: "oci.install", Topic: formats.GuideInstall, Title: "Pull an image", Clients: images, Markdown: guideText("install")},
		{ID: "oci.helm.install", Topic: formats.GuideInstall, Title: "Pull a chart", Clients: helm, Markdown: guideText("helm-install")},
		{ID: "oci.models.install", Topic: formats.GuideInstall, Title: "Pull a model", Clients: models, Markdown: guideText("models-install")},
		{ID: "oci.wasm.install", Topic: formats.GuideInstall, Title: "Pull a component", Clients: wasm, Markdown: guideText("wasm-install")},
		{ID: "oci.build-caches", Topic: formats.GuideInstall, Title: "Build caches", Clients: []string{ClientDocker}, Markdown: guideText("build-caches")},
		{ID: "oci.publish", Topic: formats.GuidePublish, Title: "Push an image", Classes: writable, Clients: images, Markdown: guideText("publish")},
		{ID: "oci.helm.publish", Topic: formats.GuidePublish, Title: "Push a chart", Classes: writable, Clients: helm, Markdown: guideText("helm-publish")},
		{ID: "oci.models.publish", Topic: formats.GuidePublish, Title: "Push a model", Classes: writable, Clients: models, Markdown: guideText("models-publish")},
		{ID: "oci.wasm.publish", Topic: formats.GuidePublish, Title: "Push a component", Classes: writable, Clients: wasm, Markdown: guideText("wasm-publish")},
		{ID: "oci.promote", Topic: formats.GuidePublish, Title: "Promote an image", Classes: writable, Clients: promote, Markdown: guideText("promote")},
		{ID: "oci.set-back", Topic: formats.GuidePublish, Title: "Set a tag back", Classes: writable, Clients: promote, Markdown: guideText("set-back")},
		{ID: "oci.maintain", Topic: formats.GuideMaintain, Title: "Delete tags, images and layers", Classes: local, Markdown: guideText("maintain")},
		{ID: "oci.endpoint", Topic: formats.GuideEndpoint, Title: "On this endpoint", Markdown: guideText("endpoint")},
		{ID: "oci.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
	}
}

// supportedOnly keeps, of each section, the classes the format registers: the kit refuses a section written for a class the descriptor
// does not list (check 8), and the remote and the virtual class join the descriptor with their adapters. The sections of those classes
// are written now and appear with the class, without an edit here.
func supportedOnly(d formats.Descriptor, secs []formats.GuideSection) []formats.GuideSection {
	var out []formats.GuideSection
	for _, s := range secs {
		if len(s.Classes) > 0 {
			var kept []formats.Class
			for _, c := range s.Classes {
				if d.Supports(c) {
					kept = append(kept, c)
				}
			}
			if len(kept) == 0 {
				continue
			}
			s.Classes = kept
		}
		out = append(out, s)
	}
	return out
}

// guideText is the template of one section; a missing file is a defect of the build, which the conformance kit reports as a required
// topic that says nothing.
func guideText(name string) string {
	b, err := guideFiles.ReadFile("guide/" + name + ".md")
	if err != nil {
		return ""
	}
	return string(b)
}
