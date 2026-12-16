package all

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_UI_049_ALocalGuideNamesTheOneAddressForEverythingElse: where a local repository's setup leaves the client's default sources in
// place (Maven's profile beside Maven Central, Gradle's block beside the build's repositories, Terraform's addresses beside the public
// registries', npm's scope beside the default registry), its guide names the project's virtual repository as the one address for
// everything else, and the virtual class with its guide while the project has none the reader may read (api-and-ui.md Q-UI-2194).
// The guides of a remote and a virtual repository say neither. Milliseconds, the templates only.
func TestR_UI_049_ALocalGuideNamesTheOneAddressForEverythingElse(t *testing.T) {
	cases := []struct{ format, client, section string }{
		{"maven", "maven", "maven.configure"},
		{"maven", "gradle", "maven.configure"},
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
