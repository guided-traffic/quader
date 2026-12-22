package all

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_API_053_EveryFormatNamesItsClients pins the clients each registered format names in its descriptor, the clients of
// GET /api/v1/formats and of its guide, a system-only format's too (formats/clamav.md R-CLAMAV-001). A new format, and a
// client a format adds or drops, fails here until the table says so. The check stood in the integration area packages until
// 2026-11-23, where only a builder who ran that area saw it (Q-ARCH-701); that area now holds that the API lists every
// descriptor's clients. Milliseconds.
func TestR_API_053_EveryFormatNamesItsClients(t *testing.T) {
	want := map[formats.ID][]string{
		"npm":         {"npm", "pnpm", "yarn", "yarn-classic"},
		"nuget":       {"dotnet", "nuget", "visual-studio", "powershell", "chocolatey"}, // the last two read the v2 feed (formats/nuget.md R-NUGET-048)
		"generic":     {"curl", "wget", "powershell"},
		"oci":         {"docker", "podman", "helm", "docker-model", "modctl", "kit", "wkg", "oras"},
		"deb":         {"apt"},
		"ansible":     {"ansible-galaxy"},
		"clamav":      {"freshclam"},
		"terraform":   {"terraform", "tofu"},
		"huggingface": {"hf", "datasets", "llama.cpp"}, // datasets loads and pushes a dataset (formats/huggingface.md R-HF-050)
		"ollama":      {"ollama"},
		"pypi":        {"pip", "uv", "poetry"},    // pip with Twine is one client (formats/pypi.md R-PYPI-020, Q-PYPI-35)
		"helm":        {"helm", "helm-push"},      // curl's upload is a publish snippet of helm (formats/helm.md R-HELM-020)
		"go":          {"go"},                     // curl's upload of a module zip is a publish snippet of go (formats/go.md R-GO-018)
		"maven":       {"maven", "gradle", "sbt"}, // Gradle and sbt read and publish through the same URL (formats/maven.md R-MVN-019, R-MVN-030)
		"apk":         {"apk", "apk-openwrt"},     // one program in two distributions (formats/alpine.md R-APK-021)
		// curl's upload is a publish snippet of each client (formats/conda.md R-CONDA-021, Q-CONDA-61)
		"conda": {"conda", "mamba", "pixi"},
		"rpm":   {"dnf", "zypper"}, // dnf and yum read one .repo file (formats/rpm.md R-RPM-025)
		"cargo": {"cargo"},         // Cargo reads, publishes and yanks through one registry (formats/cargo.md R-CARGO-022)
		// curl's upload of an archive is a publish snippet of composer (formats/composer.md R-COMPOSER-024)
		"composer": {"composer"},
		// Bundler installs a project's gems, gem installs, pushes and yanks (formats/rubygems.md R-GEMS-022)
		"rubygems": {"bundler", "gem"},
		// flutter pub runs the Flutter SDK's own dart pub, under commands of its own (formats/pub.md R-PUB-024, R-PUB-025)
		"pub": {"dart", "flutter"},
		// conan reads, uploads and removes through one remote (formats/conan.md R-CONAN-023, R-CONAN-025)
		"conan": {"conan"},
		// R installs through remotes, which names a version; renv and pak each read ~/.netrc through R's libcurl (formats/cran.md
		// R-CRAN-023, Q-CRAN-91)
		"cran": {"r", "renv", "pak"},
		// the editors and tools whose gallery or registry URL the setup can name; VS Code is none of them (formats/vsx.md R-VSX-004, R-VSX-005)
		"vsx": {"vscodium", "code-server", "kiro", "devin-desktop", "theia", "ovsx"},
		// Mix reads and publishes; rebar3 reads, and its plugin's publish is Mix's request (formats/hex.md R-HEX-021, R-HEX-022)
		"hex": {"mix", "rebar3"},
	}
	seen := map[formats.ID]bool{}
	for _, d := range formats.Descriptors() {
		seen[d.ID] = true
		var ids []string
		for _, c := range d.Clients {
			ids = append(ids, c.ID)
		}
		w, ok := want[d.ID]
		switch {
		case !ok:
			t.Errorf("%s is registered and not in this list: name its clients here", d.ID)
		case !slices.Equal(ids, w):
			t.Errorf("%s names the clients %v, want %v", d.ID, ids, w)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is listed and not registered", id)
		}
	}
}
