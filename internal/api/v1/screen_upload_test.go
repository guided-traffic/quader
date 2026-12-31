package v1

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// TestR_EP_005_TheFormatListSaysWhereAScreenUploadIsServed: for each format with an upload on the screen the descriptor says whether
// the endpoint of the request serves the family of its publish route, by the endpoint's configuration and not by what the process's
// role leaves of it, and where it does not, a signed-in caller reads the hosts that do (endpoints.md Q-EP-25990). No database;
// milliseconds.
func TestR_EP_005_TheFormatListSaysWhereAScreenUploadIsServed(t *testing.T) {
	further := func(host, exposure string, surface ...string) config.ResolvedEndpoint {
		return config.ResolvedEndpoint{Name: host, Listen: ":8443", BaseURL: "https://" + host, Hosts: []string{host}, Surface: surface, Exposure: exposure}
	}
	clients := further("clients.example.com:8443", config.ExposureAll, "packages", "files")
	clients.Hosts = []string{"clients.example.com"}
	reading := further("read.example.com", config.ExposureRules, "packages", "files")
	files := further("files.example.com", config.ExposureAll, "files")
	page := func(surface ...string) config.ResolvedEndpoint {
		return config.ResolvedEndpoint{
			Name: "default", Default: true, Listen: ":8080", BaseURL: "https://quader.example.com", Hosts: []string{"quader.example.com"},
			Surface: surface, Anonymous: true, Exposure: config.ExposureAll,
		}
	}
	shared := page("ui", "api")
	shared.Exposure = config.ExposureRules
	type upload struct {
		Served bool     `json:"served"`
		Hosts  []string `json:"hosts"`
	}
	for _, c := range []struct {
		name      string
		page      config.ResolvedEndpoint
		further   []config.ResolvedEndpoint
		anonymous bool
		packages  upload // of a format whose publish route lies below its protocol address
		files     upload // of a format the screen puts at its path below the files address
	}{
		{
			"every family on the page's endpoint, whatever the role serves", page("ui", "api", "packages", "files"),
			[]config.ResolvedEndpoint{clients},
			false,
			upload{true, []string{}},
			upload{true, []string{}},
		},
		{
			"none on it, a host for clients beside it", page("ui", "api"),
			[]config.ResolvedEndpoint{reading, clients, files},
			false,
			upload{false, []string{"clients.example.com:8443"}},
			upload{false, []string{"clients.example.com:8443", "files.example.com"}},
		},
		{
			"the files alone on it", page("ui", "api", "files"),
			[]config.ResolvedEndpoint{clients},
			false,
			upload{false, []string{"clients.example.com:8443"}},
			upload{true, []string{}},
		},
		{
			"no other host takes one", page("ui", "api"),
			[]config.ResolvedEndpoint{reading},
			false,
			upload{false, []string{}},
			upload{false, []string{}},
		},
		{
			"an endpoint with exposure rules names no other host", shared,
			[]config.ResolvedEndpoint{clients},
			false,
			upload{false, []string{}},
			upload{false, []string{}},
		},
		{
			"a visitor reads no other host", page("ui", "api"),
			[]config.ResolvedEndpoint{clients},
			true,
			upload{false, []string{}},
			upload{false, []string{}},
		},
	} {
		t.Run("R-EP-005 "+c.name, func(t *testing.T) {
			ep, err := httpserver.NewEndpoint(c.page, nil, httpserver.ForRoleFamilies(config.RoleFamilies(config.RoleAPI)))
			if err != nil {
				t.Fatal(err)
			}
			s := newSetup(t, func(o *Options) { o.Endpoints.Endpoints = append([]config.ResolvedEndpoint{c.page}, c.further...) }, authed)
			chain := httpserver.Chain{Router: s.router, Endpoint: ep, Authenticate: httpcaller.Stage(authed)}
			if c.anonymous {
				chain.Authenticate = httpcaller.Stage(func(*http.Request) (httpcaller.Principal, error) { return httpcaller.AnonymousPrincipal(), nil })
			}
			s.handler = newValidator(t).Handler(t, chain.Handler())
			w := s.get("/api/v1/formats")
			var body struct {
				Formats []struct {
					Name         string  `json:"name"`
					ScreenUpload *upload `json:"screenUpload"`
				} `json:"formats"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK || len(body.Formats) == 0 {
				t.Fatalf("%d %v %s", w.Code, err, w.Body)
			}
			seen := map[string]int{}
			for _, f := range body.Formats {
				format, _ := formats.Lookup(f.Name)
				caps := formats.CapabilitiesOf(format)
				if caps.ScreenPublisher == nil {
					if f.ScreenUpload != nil {
						t.Errorf("%s has no upload on the screen: %+v", f.Name, *f.ScreenUpload)
					}
					continue
				}
				want, family := c.packages, config.SurfacePackages
				if caps.RawDeployer != nil {
					want, family = c.files, config.SurfaceFiles
				}
				seen[family]++
				if f.ScreenUpload == nil || f.ScreenUpload.Served != want.Served || !slices.Equal(f.ScreenUpload.Hosts, want.Hosts) {
					t.Errorf("%s (%s): %+v, want %+v", f.Name, family, f.ScreenUpload, want)
				}
			}
			if seen[config.SurfacePackages] == 0 || seen[config.SurfaceFiles] == 0 {
				t.Errorf("formats per family: %v, want one of each at least", seen)
			}
		})
	}
}
