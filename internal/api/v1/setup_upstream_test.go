package v1

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_CONDA_021_TheSetupNamesAPresetThatIsOnAndReadable: the client setup and the guide of a conda repository point a client at a
// preset repository of the project upstream only while that preset is switched on and the client the snippets set up may read it
// (formats.SetupData.UpstreamOn, formats/conda.md Q-CONDA-73): a preset never switched on, one switched off, one the reader may not
// read and, for snippets without a credential, one an anonymous caller may not read are named nowhere; a preset of another format
// does not count. Unit, in process, milliseconds, no data.
func TestR_CONDA_021_TheSetupNamesAPresetThatIsOnAndReadable(t *testing.T) {
	preset := func(key, format string, state wellknown.State) repository.Repository {
		return repository.Repository{
			Name: qname.Repo{Project: wellknown.ProjectKey, Key: key}, Class: repository.Remote, Format: format,
			Disabled: state != wellknown.StateActive, Upstream: &repository.UpstreamFacts{Kind: wellknown.KindPreset, State: state},
		}
	}
	repos := map[string]repository.Repository{
		"conda-local":   {Name: qr("conda-local"), Class: repository.Local, Format: "conda"},
		"conda-forge":   preset("conda-forge", "conda", wellknown.StateActive),
		"bioconda":      preset("bioconda", "conda", wellknown.StateNotSwitchedOn),
		"anaconda-main": preset("anaconda-main", "conda", wellknown.StateSwitchedOff),
		"npmjs":         preset("npmjs", "npm", wellknown.StateActive),
	}
	every := []string{"upstream/conda-forge", "upstream/bioconda", "upstream/anaconda-main", "upstream/npmjs"}
	const forge = "  conda-forge: https://quader.example.com/api/conda/upstream\n"
	for _, c := range []struct {
		name, credentials string
		reads, public     []string
		want              bool
	}{
		{name: "on and readable", credentials: "env", reads: every, want: true},
		{name: "on, the reader may not read it", credentials: "env", reads: []string{"upstream/bioconda"}, public: every},
		{name: "no credential, open to anyone", credentials: "none", public: every, want: true},
		{name: "no credential, closed to anyone", credentials: "none", reads: every},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := setupServerWith(t, "https://quader.example.com", true, authed, func(ps *PackageServices) {
				ps.Reader = packagesReader{repos: repos}
				ps.Decider = packagesDecider{deploy: true, reads: c.reads, public: c.public}
			})
			w := get(h, "/api/v1/projects/it/repositories/conda-local/client-setup?client=mamba&credentials="+c.credentials)
			var out gen.ClientSetup
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			condarc := ""
			for _, sn := range out.Snippets {
				if sn.Id == "mamba.configure.channels" {
					condarc = sn.Content
				}
			}
			want := "channels:\n  - https://quader.example.com/api/conda/it/conda-local\ndefault_channels: []\n"
			if c.want {
				want = "channels:\n  - https://quader.example.com/api/conda/it/conda-local\ncustom_channels:\n" + forge +
					"default_channels: []\nmirrored_channels:\n  conda-forge:\n    - https://quader.example.com/api/conda/upstream/conda-forge\n"
			}
			if condarc != want {
				t.Errorf("~/.condarc:\n%q\nwant\n%q", condarc, want)
			}
			if c.credentials == "none" {
				return // the guide follows the caller, who is signed in
			}
			html := sectionOf(t, guideOf(t, get(h, "/api/v1/projects/it/repositories/conda-local/guide?client=mamba")), "conda.configure").Html
			if names := strings.Contains(html, "custom_channels"); names != c.want {
				t.Errorf("the guide names custom_channels: %v, want %v\n%s", names, c.want, html)
			}
		})
	}
}
