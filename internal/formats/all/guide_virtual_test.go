package all

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_UI_049_ALocalGuideNamesTheOneAddressForEverythingElse: where a local repository's setup leaves the client's default sources in
// place (Maven's profile beside Maven Central, Gradle's block and sbt's resolver beside the build's repositories, Terraform's addresses
// beside the public registries', npm's scope beside the default registry), its guide names the project's virtual repository as the one
// address for everything else, and the virtual class with its guide while the project has none the reader may read (api-and-ui.md
// Q-UI-2194).
// The guides of a remote and a virtual repository say neither. Milliseconds, the templates only.
func TestR_UI_049_ALocalGuideNamesTheOneAddressForEverythingElse(t *testing.T) {
	cases := []struct{ format, client, section string }{
		{"maven", "maven", "maven.configure"},
		{"maven", "gradle", "maven.configure"},
		{"maven", "sbt", "maven.configure"},
		{"terraform", "terraform", "terraform.configure"},
		{"terraform", "tofu", "terraform.configure"},
		{"npm", "npm", "npm.configure"},
		{"npm", "pnpm", "npm.configure"},
		{"npm", "yarn", "npm.configure"},
		{"npm", "yarn-classic", "npm.configure"},
	}
	const named, unnamed = "the one address is `web/all`, this project's virtual repository", "the one address is a virtual repository of your project"
	for _, c := range cases {
		f, ok := formats.Lookup(c.format)
		if !ok {
			t.Fatalf("no format %s", c.format)
		}
		for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
			for _, virtual := range []string{"web/all", ""} {
				text := guideSectionText(t, f, c.section, formats.GuideData{
					SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/api/" + c.format + "/web/local/", Repository: "web/local", Project: "web", Key: "local", RequiresAuth: true},
					Class:     class, Client: c.client, TokenEnvVar: "QUADER_TOKEN", ProjectVirtual: virtual,
				})
				hasNamed, hasUnnamed := strings.Contains(text, named), strings.Contains(text, unnamed)
				switch {
				case class != formats.Local && (hasNamed || hasUnnamed):
					t.Errorf("%s %s %s: the guide of a %s repository names the one address for everything else", c.format, c.client, class, class)
				case class == formats.Local && virtual != "" && !hasNamed:
					t.Errorf("%s %s: the local guide does not name the project's virtual repository:\n%s", c.format, c.client, text)
				case class == formats.Local && virtual == "" && (!hasUnnamed || !strings.Contains(text, "the guide of a virtual") || !strings.Contains(text, "**Guides**")):
					t.Errorf("%s %s: the local guide without a virtual repository does not name the class and its guide:\n%s", c.format, c.client, text)
				}
			}
		}
	}
}

// TestR_UI_049_AVirtualGuideSaysHowTheClientsDefaultsComeThroughIt: where a client keeps defaults of its own in every class (the
// distribution's APT sources, an image or a model named without a registry), the guide of a virtual repository says, beside its setup, how
// those defaults come through it, and names the repository's own address and key; a local's and a remote's guide say nothing of it
// (api-and-ui.md Q-UI-2199). With a repository and in the guide of the class, which names none. The Docker Engine's mirror is Docker's
// alone, for a remote or a virtual repository on a bound host. Milliseconds, the templates only.
func TestR_UI_049_AVirtualGuideSaysHowTheClientsDefaultsComeThroughIt(t *testing.T) {
	const base = "https://quader.example.com/api/"
	cases := []struct {
		format, client, section string
		data                    formats.SetupData
		// marker is a phrase only the hint says; named and unnamed what it names with a repository and in the guide of the class.
		marker, named, unnamed string
	}{
		{
			"deb", "apt", "deb.configure",
			formats.SetupData{RegistryURL: base + "deb/web/apt/", Repository: "web/apt", Project: "web", Key: "apt"},
			"### The distribution's own sources",
			"`/etc/apt/keyrings/quader-web-apt.asc`, the key of the snippet",
			"`/etc/apt/keyrings/quader-<project>-<repository>.asc`, the key of the snippet",
		},
		{
			"oci", "docker", "oci.install",
			formats.SetupData{ImagePrefix: "quader.example.com/web/images", Repository: "web/images", Project: "web", Key: "images"},
			"### Images named without a registry", "`quader.example.com/web/images/library/nginx:1.27`", "`<host>/<project>/<repository>/library/nginx:1.27`",
		},
		{
			"oci", "podman", "oci.install",
			formats.SetupData{ImagePrefix: "quader.example.com/web/images", Repository: "web/images", Project: "web", Key: "images"},
			"### Images named without a registry", "`quader.example.com/web/images/library/nginx:1.27`", "`<host>/<project>/<repository>/library/nginx:1.27`",
		},
		{
			"ollama", "ollama", "ollama.configure",
			formats.SetupData{BoundHost: "ollama.example.com", Repository: "web/models", Project: "web", Key: "models"},
			"comes from the Ollama library", "`ollama.example.com/library/llama3.2:3b`", "`<host>/library/llama3.2:3b`",
		},
	}
	for _, c := range cases {
		f, ok := formats.Lookup(c.format)
		if !ok {
			t.Fatalf("no format %s", c.format)
		}
		for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
			for _, d := range []formats.SetupData{c.data, {}} {
				d.RequiresAuth = true
				text := guideSectionText(t, f, c.section, formats.GuideData{SetupData: d, Class: class, Client: c.client, TokenEnvVar: "QUADER_TOKEN"})
				want := c.named
				if d.Repository == "" {
					want = c.unnamed
				}
				switch {
				case class != formats.Virtual && strings.Contains(text, c.marker):
					t.Errorf("%s %s %s: the guide of a %s repository says how the client's defaults come through it", c.format, c.client, class, class)
				case class == formats.Virtual && (!strings.Contains(text, c.marker) || !strings.Contains(text, want)):
					t.Errorf("%s %s, repository %q: the virtual guide does not say how the client's defaults come through %s:\n%s", c.format, c.client, d.Repository, want, text)
				}
			}
		}
	}
	// Docker alone has a mirror for Docker Hub's images, on a host bound to a remote or a virtual repository; every image client reads
	// what such a host is.
	oci, _ := formats.Lookup("oci")
	for _, client := range []string{"docker", "podman"} {
		for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
			text := guideSectionText(t, oci, "oci.install", formats.GuideData{SetupData: cases[1].data, Class: class, Client: client})
			want := client == "docker" && class != formats.Local
			if got := strings.Contains(text, "\"registry-mirrors\": [\"https://<host>\"]"); got != want {
				t.Errorf("%s %s: the guide names the Docker Engine's mirror: %v, want %v", client, class, got, want)
			}
			if !strings.Contains(text, "### A host bound to the repository") || !strings.Contains(text, "`endpoints.<name>.hostRoots`") {
				t.Errorf("%s %s: the guide does not say what a host bound to the repository is:\n%s", client, class, text)
			}
		}
	}
}

// guideSectionText runs one section of a format's guide over d; "" when the section is not written for d's class and client.
func guideSectionText(t *testing.T, f formats.Format, id string, d formats.GuideData) string {
	t.Helper()
	for _, s := range f.Guide() {
		if s.ID != id || !s.AppliesTo(d.Class, d.Client) {
			continue
		}
		text, err := formats.ExecuteGuide(s, d)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return text
	}
	return ""
}
