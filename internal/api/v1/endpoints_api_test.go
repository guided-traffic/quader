package v1

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_EP_016_AnEndpointsConfigurationNamesTheWebInterfaceItsLinksName: the configuration of GET /api/v1/endpoints carries
// uiBaseUrl (Q-EP-114): the default endpoint its own base URL, a further endpoint without ui_base_url server.base_url, one with an
// origin that origin, and one whose ui_base_url is empty null. Unit tier, the resolved configuration in memory, microseconds.
func TestR_EP_016_AnEndpointsConfigurationNamesTheWebInterfaceItsLinksName(t *testing.T) {
	ui, none := "https://ui.example.com", ""
	srv := config.Server{BaseURL: "https://quader.example.com", Endpoints: map[string]config.Endpoint{
		"inherit": {Listen: ":8443", BaseURL: "https://inherit.example.com"},
		"named":   {Listen: ":8444", BaseURL: "https://named.example.com", UIBaseURL: &ui},
		"sealed":  {Listen: ":8445", BaseURL: "https://sealed.example.com", UIBaseURL: &none},
	}}
	s := &Server{}
	want := map[string]any{
		"default": "https://quader.example.com",
		"inherit": "https://quader.example.com",
		"named":   ui,
		"sealed":  nil,
	}
	for _, e := range srv.ResolveEndpoints() {
		raw, err := json.Marshal(s.configurationOf(e, false))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		got, present := doc["uiBaseUrl"]
		if !present || got != want[e.Name] {
			t.Errorf("%s: uiBaseUrl %v (present %v), want %v", e.Name, got, present, want[e.Name])
		}
	}
}

// noRules is a database without an exposure rule.
type noRules struct{ meta.Runner }

func (noRules) InTx(context.Context, func(meta.Tx) error) error { return nil }

// TestR_EP_016_TheClientCertificatesAnEndpointAdmitsAreTheAdministratorsToRead: the list and the single read carry clientCertificates for
// an instance administrator, and leave the member out for an auditor, a security administrator, a repository administrator and a
// provisioning token, who read the same endpoints; no answer holds a configured path. Unit tier, the handlers over four endpoints in memory,
// under a millisecond.
func TestR_EP_016_TheClientCertificatesAnEndpointAdmitsAreTheAdministratorsToRead(t *testing.T) {
	srv := config.Server{
		BaseURL: "https://quader.example.com",
		TLS: config.ServerTLS{
			Certificates: []config.TLSCertificate{{CertFile: "/etc/files/tls.crt", KeyFile: "/etc/files/tls.key"}},
			ClientCAFile: "/etc/files/edge-ca.pem", ClientAuth: config.ClientAuthVerifyIfGiven,
		},
		Endpoints: map[string]config.Endpoint{
			"devices": {Listen: ":8443", BaseURL: "https://devices.example.com", TLS: config.EndpointTLS{
				ClientCAFile: "/etc/files/devices-ca.pem", ClientDNSNames: []string{"*.devices.example.com", "gate.example.com"}, ClientCRLFile: "/etc/files/devices.crl",
			}},
			"open": {Listen: ":8444", BaseURL: "https://open.example.com"},
			"site": {Listen: ":8445", BaseURL: "https://site.example.com", TLS: config.EndpointTLS{ClientCAFile: "/etc/files/site-ca.pem"}},
		},
	}
	admits := map[string]any{
		"default": map[string]any{"required": false, "dnsNames": []any{}, "revocationList": false},
		"devices": map[string]any{"required": true, "dnsNames": []any{"*.devices.example.com", "gate.example.com"}, "revocationList": true},
		"open":    nil,
		"site":    map[string]any{"required": true, "dnsNames": []any{}, "revocationList": false},
	}
	holding := func(role authz.Role, caps []authz.Capability) accessFunc {
		return func(_ context.Context, permission string) error {
			if role != "" && permission == authz.RolePermission(role) || slices.Contains(caps, authz.Capability(permission)) {
				return nil
			}
			return errs.E(errs.Forbidden, errs.CodeForbidden, "no")
		}
	}
	for _, c := range []struct {
		caller string
		access accessFunc
		told   bool
	}{
		{"an instance administrator", holding(authz.RoleAdmin, authz.RoleCapabilities(authz.RoleAdmin)), true},
		{"an auditor", holding(authz.RoleAuditor, authz.RoleCapabilities(authz.RoleAuditor)), false},
		{"a security administrator", holding(authz.RoleSecurityAdmin, authz.RoleCapabilities(authz.RoleSecurityAdmin)), false},
		{"a repository administrator", holding(authz.RoleRepositoryAdmin, authz.RoleCapabilities(authz.RoleRepositoryAdmin)), false},
		{"a provisioning token", holding("", authz.ProvisioningCapabilities()), false},
	} {
		t.Run(c.caller, func(t *testing.T) {
			s := New(Options{API: Services{Paging: edgetest.Paging(apiCfg())}, Access: c.access, Endpoints: EndpointServices{
				Endpoints: srv.ResolveEndpoints(), Exposure: authz.NewExposureService(authz.ExposureServiceOptions{DB: noRules{}}),
			}})
			type doc struct {
				Name          string         `json:"name"`
				Configuration map[string]any `json:"configuration"`
			}
			check := func(read string, d doc) {
				t.Helper()
				got, present := d.Configuration["clientCertificates"]
				if present != c.told || c.told && !reflect.DeepEqual(got, admits[d.Name]) {
					t.Errorf("%s of %s: clientCertificates %v (present %v), want %v (present %v)", read, d.Name, got, present, admits[d.Name], c.told)
				}
			}
			answer := func(w *httptest.ResponseRecorder, into any) {
				t.Helper()
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), into) != nil {
					t.Fatalf("%d %s", w.Code, w.Body)
				}
				if strings.Contains(w.Body.String(), "/etc/files") {
					t.Errorf("the answer holds a configured path: %s", w.Body)
				}
			}
			w := httptest.NewRecorder()
			s.ListEndpoints(w, httptest.NewRequest("GET", "/api/v1/endpoints", nil), gen.ListEndpointsParams{})
			var list struct {
				Items []doc `json:"items"`
			}
			answer(w, &list)
			if len(list.Items) != len(admits) {
				t.Fatalf("%d endpoints, want %d", len(list.Items), len(admits))
			}
			for _, d := range list.Items {
				check("the list", d)
				w := httptest.NewRecorder()
				s.GetEndpoint(w, httptest.NewRequest("GET", "/api/v1/endpoints/"+d.Name, nil), d.Name)
				var one doc
				answer(w, &one)
				check("the read", one)
			}
		})
	}
}
