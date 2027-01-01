package v1

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// The descriptor of GET /api/v1/formats carries the base path of the registry root for the OCI format, and the setup address of
// a registry-root format gains the image prefix (ADR-161, Q-OCI-4). The tests carry no requirement ID: the snippets that read the
// prefix are the work package of the client guide.
func TestTheFormatListServesTheRegistryRoot(t *testing.T) {
	found := false
	for _, f := range listedFormats(t) {
		if f.Name != "oci" {
			if f.ProtocolBasePath == catalog.RegistryRootBasePath {
				t.Errorf("%s serves the registry root", f.Name)
			}
			continue
		}
		found = true
		if f.ProtocolBasePath != "/v2/{project}/{key}/" {
			t.Errorf("oci descriptor = %+v", f)
		}
	}
	if !found {
		t.Fatal("the list has no oci format")
	}
}

type listedPreset struct {
	ID          string                   `json:"id"`
	DisplayName string                   `json:"displayName"`
	URL         string                   `json:"url"`
	ExtraHosts  []gen.UpstreamPresetHost `json:"extraHosts"`
	Default     bool                     `json:"default"`
	Settings    map[string]any           `json:"settings"`
	Defaults    map[string]any           `json:"settingDefaults"`
	Terms       *gen.UpstreamPresetTerms `json:"terms"`
	Pace        int                      `json:"maxUpstreamRequestsPerMinute"`
}

type listedFormat struct {
	Name             string          `json:"name"`
	Classes          []string        `json:"classes"`
	ProtocolBasePath string          `json:"protocolBasePath"`
	UpstreamPresets  []listedPreset  `json:"upstreamPresets"`
	SettingsSchema   json.RawMessage `json:"settingsSchema"`
}

// listedFormats reads GET /api/v1/formats through the document's response validation.
func listedFormats(t *testing.T) []listedFormat {
	t.Helper()
	val := newValidator(t)
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	s.handler = val.Handler(t, s.handler)
	w := s.get("/api/v1/formats")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct {
		Formats []listedFormat `json:"formats"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Formats
}

// TestR_REPO_062_TheFormatListServesThePresets: GET /api/v1/formats lists oci with its four presets in their order, docker-hub
// the default with auth.docker.io receiving the credential, and generic with none; every format serves a list; a preset's settings
// stand beside it, Go's checksum database, and a preset without any has no member. What is in effect and not stored has a member of its
// own: the directories of OpenWrt's feeds.
func TestR_REPO_062_TheFormatListServesThePresets(t *testing.T) {
	byName := map[string]listedFormat{}
	for _, f := range listedFormats(t) {
		if f.UpstreamPresets == nil {
			t.Errorf("%s: upstreamPresets is not a list", f.Name)
		}
		byName[f.Name] = f
	}
	want := []listedPreset{
		{
			ID: "docker-hub", DisplayName: "Docker Hub", URL: "https://registry-1.docker.io/", Default: true,
			ExtraHosts: []gen.UpstreamPresetHost{{Pattern: "auth.docker.io", SendCredentials: true}},
		},
		{ID: "quay", DisplayName: "Quay", URL: "https://quay.io/", ExtraHosts: []gen.UpstreamPresetHost{}},
		{ID: "ghcr", DisplayName: "GitHub (ghcr.io)", URL: "https://ghcr.io/", ExtraHosts: []gen.UpstreamPresetHost{}},
		{
			ID: "gitlab", DisplayName: "GitLab", URL: "https://registry.gitlab.com/",
			ExtraHosts: []gen.UpstreamPresetHost{{Pattern: "gitlab.com", SendCredentials: true}},
		},
	}
	if got := byName["oci"].UpstreamPresets; !reflect.DeepEqual(got, want) {
		t.Errorf("oci presets = %+v", got)
	}
	wantGeneric := []listedPreset{
		{ID: "github", DisplayName: "GitHub releases", URL: "https://github.com/", Default: true, ExtraHosts: []gen.UpstreamPresetHost{}},
		{ID: "flutter-sdk", DisplayName: "Flutter SDK", URL: "https://storage.googleapis.com/", ExtraHosts: []gen.UpstreamPresetHost{}},
	}
	if got, ok := byName["generic"]; !ok || !reflect.DeepEqual(got.UpstreamPresets, wantGeneric) {
		t.Errorf("generic = %+v, %v", got, ok)
	}
	if got := byName["go"].UpstreamPresets; len(got) != 1 || !reflect.DeepEqual(got[0].Settings, map[string]any{"checksumDatabase": "sum.golang.org"}) {
		t.Errorf("go presets = %+v", got)
	}
	for _, p := range byName["apk"].UpstreamPresets {
		dirs, _ := p.Defaults["directories"].([]any)
		if p.ID == "openwrt" && len(dirs) != 7 || p.ID != "openwrt" && p.Defaults != nil {
			t.Errorf("apk preset %s: setting defaults %v, want OpenWrt's seven feeds and no others", p.ID, p.Defaults)
		}
	}
}

// TestR_NUGET_046_TheFormatListServesTheV2Presets: GET /api/v1/formats lists NuGet's presets in their order, nuget.org the default and
// then the PowerShell Gallery and Chocolatey's community repository with the host their packages redirect to; Chocolatey's carries its
// terms with the note chocolatey, which the document's response validation admits (formats/nuget.md R-NUGET-046), and its pace.
func TestR_NUGET_046_TheFormatListServesTheV2Presets(t *testing.T) {
	var nuget []listedPreset
	for _, f := range listedFormats(t) {
		if f.Name == "nuget" {
			nuget = f.UpstreamPresets
		}
	}
	want := []listedPreset{
		{
			ID: "powershell-gallery", DisplayName: "PowerShell Gallery", URL: "https://www.powershellgallery.com/api/v2/",
			ExtraHosts: []gen.UpstreamPresetHost{{Pattern: "cdn.powershellgallery.com"}},
		},
		{
			ID: "chocolatey", DisplayName: "Chocolatey community", URL: "https://community.chocolatey.org/api/v2/",
			ExtraHosts: []gen.UpstreamPresetHost{{Pattern: "packages.chocolatey.org"}},
			Terms:      &gen.UpstreamPresetTerms{Url: "https://chocolatey.org/terms", Note: gen.UpstreamPresetTermsNoteChocolatey, Version: "2026-06-03"},
			Pace:       15,
		},
	}
	if len(nuget) != 3 || nuget[0].ID != "nuget-org" || !nuget[0].Default || nuget[0].Terms != nil || nuget[0].Pace != 0 || !reflect.DeepEqual(nuget[1:], want) {
		t.Errorf("nuget presets = %+v", nuget)
	}
}

func TestImagePrefixIsTheHostAndTheRepositoryOfARegistryRootFormat(t *testing.T) {
	f, ok := formats.Lookup("oci")
	if !ok {
		t.Fatal("oci is not registered")
	}
	for registry, want := range map[string]string{
		"https://quader.example.com/v2/web/docker/":        "quader.example.com/web/docker",
		"https://quader.example.com:8443/v2/web/docker/":   "quader.example.com:8443/web/docker",
		"http://localhost:5000/v2/<project>/<repository>/": "localhost:5000/<project>/<repository>",
	} {
		if got := imagePrefix(f, registry); got != want {
			t.Errorf("imagePrefix(%q) = %q, want %q", registry, got, want)
		}
	}
	npm, _ := formats.Lookup("npm")
	if got := imagePrefix(npm, "https://quader.example.com/api/npm/web/npm-all/"); got != "" {
		t.Errorf("a format without the registry root has the image prefix %q", got)
	}
}

// TestR_UI_052_TheFormatListSaysWhichFormatsAreScanned: the screens show a column of vulnerabilities only for a format whose versions
// are matched against advisories.
func TestR_UI_052_TheFormatListSaysWhichFormatsAreScanned(t *testing.T) {
	val := newValidator(t)
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	s.handler = val.Handler(t, s.handler)
	w := s.get("/api/v1/formats")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct {
		Formats []struct {
			Name                  string `json:"name"`
			VulnerabilityScanning bool   `json:"vulnerabilityScanning"`
		} `json:"formats"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	// Ansible Galaxy has no public advisory source (Q-UI-1244); clamav is the scanner's signature database; Debian is matched against
	// Debian's advisories by its source package and release (formats/debian.md Q-DEB-149); a Hugging Face model has no advisory source
	// (formats/huggingface.md, the vulnerability matching is none in L1); an Ollama model never goes to the image scanner
	// (formats/ollama.md R-OLL-017); a PyPI version is matched by its normalized name (formats/pypi.md R-PYPI-023); a Helm chart has no
	// advisory source, its vulnerabilities are its images' (formats/helm.md R-HELM-022); a Go module is matched by its module path
	// (formats/go.md R-GO-020); a Maven version is matched by its `groupId:artifactId` (formats/maven.md R-MVN-023); an apk version is
	// matched by "<branch>/<origin>" (formats/alpine.md R-APK-023); a Conda package has no advisory source
	// (formats/conda.md Q-CONDA-19); an RPM version of a remote of Rocky Linux or AlmaLinux is matched by
	// "<major>/<name>" (formats/rpm.md R-RPM-027); a crate is matched by its canonical name (formats/cargo.md R-CARGO-024); a Composer
	// package by its name in lower case (formats/composer.md R-COMPOSER-026); a gem is matched by its name as written
	// (formats/rubygems.md R-GEMS-025); a pub package by its name as written (formats/pub.md R-PUB-021); OSV holds
	// no data of Conan (formats/conan.md Q-CONAN-32); a CRAN package is matched by its name as written (formats/cran.md R-CRAN-025);
	// a VS Code extension by its ID folded (formats/vsx.md R-VSX-019); a Hex package by its name as written
	// (formats/hex.md R-HEX-024).
	want := map[string]bool{
		"npm": true, "nuget": true, "oci": true, "deb": true, "generic": false, "ansible": false, "clamav": false, "terraform": false,
		"huggingface": false, "ollama": false, "pypi": true, "helm": false, "go": true, "maven": true, "apk": true, "conda": false, "rpm": true,
		"cargo": true, "composer": true, "rubygems": true, "pub": true, "conan": false, "cran": true, "vsx": true, "hex": true,
	}
	seen := 0
	for _, f := range body.Formats {
		w, ok := want[f.Name]
		if !ok {
			t.Errorf("%s is not in this list: say whether its versions are matched against advisories (vulnerabilityScanning = %v)", f.Name, f.VulnerabilityScanning)
			continue
		}
		seen++
		if f.VulnerabilityScanning != w {
			t.Errorf("%s: vulnerabilityScanning = %v, want %v", f.Name, f.VulnerabilityScanning, w)
		}
	}
	if seen != len(want) {
		t.Errorf("saw %d of the formats %v", seen, want)
	}
}
