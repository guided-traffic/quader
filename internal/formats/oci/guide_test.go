package oci

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_OCI_030_TheGuideOfEachClientNamesItsCommandsAndNoOtherClients: the sections the guide serves for Docker, Podman and Helm, in
// every class, name the commands of that client, and the sections written for a client name no command, path or flag of another:
// Helm's sign in to the host, pull and install by an oci:// reference and push a package (R-OCI-042), and none of them reads Podman's
// or Docker's text, as they once did. The sections for every client (what a repository is, the answers) describe the registry and
// may name any client.
func TestR_OCI_030_TheGuideOfEachClientNamesItsCommandsAndNoOtherClients(t *testing.T) {
	cases := []struct {
		client            string
		want, wantPublish []string
		never             []string
	}{
		{
			client: ClientDocker, want: []string{"docker login", "docker pull --platform", "/etc/docker/certs.d"},
			wantPublish: []string{"docker buildx build --push"},
			never:       []string{"podman ", "Podman", "helm ", "oci://", "/etc/containers"},
		},
		{
			client: ClientPodman, want: []string{"Podman", "podman pull --platform", "/etc/containers/certs.d"},
			wantPublish: []string{"podman manifest push --all"},
			never:       []string{"docker pull", "docker push", "docker buildx", "/etc/docker", "helm ", "oci://"},
		},
		{
			client: ClientHelm,
			want: []string{
				"helm registry login", "HELM_REGISTRY_CONFIG", "--ca-file", "`helm pull`", "`helm install`", "--version",
				"oci://quader.example.com/web/docker-local",
			},
			wantPublish: []string{"`helm package`", "`helm push`", "quader.example.com/web/docker-local/mychart:0.1.0"},
			never: []string{
				"podman", "Podman", "docker login", "docker pull", "docker push", "docker buildx", "certs.d", "--platform",
				"Multi-platform", "Tag the image", "imagePullSecrets",
			},
		},
	}
	f := New()
	for _, c := range cases {
		for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
			var all, own strings.Builder
			for _, s := range f.Guide() {
				if !s.AppliesTo(class, c.client) {
					continue
				}
				out, err := formats.ExecuteGuide(s, formats.GuideData{
					SetupData: setupData(true), Class: class, Client: c.client, TokenEnvVar: "QUADER_TOKEN",
				})
				if err != nil {
					t.Fatalf("%s, %s, %s: %v", c.client, class, s.ID, err)
				}
				all.WriteString(out)
				if len(s.Clients) > 0 {
					own.WriteString(out)
				}
			}
			want := c.want
			if class != formats.Remote {
				want = append(append([]string(nil), want...), c.wantPublish...)
			}
			for _, w := range want {
				if !strings.Contains(all.String(), w) {
					t.Errorf("%s, %s: the guide does not say %q", c.client, class, w)
				}
			}
			for _, n := range c.never {
				if strings.Contains(own.String(), n) {
					t.Errorf("%s, %s: a section written for the client says %q, another client's", c.client, class, n)
				}
			}
		}
	}
}
