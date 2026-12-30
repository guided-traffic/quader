//go:build integration

package bastioniface

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_008_TheRecognizeStageIsInTheChainOfTheComposedReplica: a replica composed by app.New (the real chain
// with every stage, the format routes and the document validator) answers an invalid Bastion token with the
// problem details of the management API, on an interface route and on a package route, counts it, and leaves a
// request with a token of another type alone. What it refuses of a registration is counted by its reason. Its start records the default endpoint's host_roots with
// endpoint.host_roots.changed, the event of the feed's settings entry (R-BAS-057, Q-BAS-579).
func TestR_BAS_008_TheRecognizeStageIsInTheChainOfTheComposedReplica(t *testing.T) {
	s := testenv.NewStack(t, testenv.StackOptions{Valkey: true, Name: "bif"})
	ada := s.User("ada")
	s.Bind("admin", ada)
	admin := s.Token(ada, scope.Scope{Inherit: true, Admin: true})
	r := s.Start(t, testenv.ReplicaOptions{
		Name: "bif-web-1", Role: "web", Env: []string{`QUADER_SERVER_ADDITIONAL_BASE_URLS=["https://mirror.example.com"]`},
		Endpoints: `{"default":{"host_roots":{"mirror.example.com":"` + testenv.DefaultProject + `/docker-hub"}}}`,
	})
	var after string
	s.Query(`SELECT details->>'after' FROM audit_event WHERE action = $1`, func(rows pgx.Rows) error { return rows.Scan(&after) },
		audit.EventEndpointHostRootsChanged)
	if want := `{"mirror.example.com": "` + testenv.DefaultProject + `/docker-hub"}`; after != want {
		t.Errorf("the start recorded the bindings %q, want %q", after, want)
	}
	bst, err := token.Generate(token.TypeBST)
	if err != nil {
		t.Fatal(err)
	}
	pat, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	v := strconv.Itoa(iface.InterfaceVersion)

	a := s.Do(r, http.MethodGet, iface.PathHandshake, bst, nil, iface.HeaderInterface, v)
	if a.Status != http.StatusUnauthorized || a.Code(t) != errs.CodeBastionTokenInvalid || a.Header.Get("Content-Type") != errs.ProblemContentType {
		t.Errorf("the handshake with a Bastion token no registration owns: %d %s", a.Status, a.Body)
	}

	a = s.Do(r, http.MethodGet, "/api/npm/it/npm-all/lodash", "", nil, iface.HeaderAuthorization, "Bearer "+bst, iface.HeaderInterface, v)
	if a.Status != http.StatusUnauthorized || a.Code(t) != errs.CodeBastionTokenInvalid || a.Header.Get("Content-Type") != errs.ProblemContentType {
		t.Errorf("a forwarded request with such a token: %d %s %s", a.Status, a.Header.Get("Content-Type"), a.Body)
	}

	// A token of another type in Quader-Bastion-Authorization leaves the request ordinary: whatever the main
	// installation says to the request, it carries no mark of a Bastion.
	a = s.Do(r, http.MethodGet, "/api/npm/it/npm-all/lodash", "", nil, iface.HeaderAuthorization, "Bearer "+pat, iface.HeaderInterface, v)
	for k := range a.Header {
		if strings.HasPrefix(k, iface.HeaderPrefix) {
			t.Errorf("an ordinary request is answered with %s", k)
		}
	}
	if a.Code(t) == errs.CodeBastionTokenInvalid {
		t.Errorf("a token of another type was taken for a Bastion token: %d %s", a.Status, a.Body)
	}

	// What a registration's own requests are refused for, by the recognition and by a handler (R-BAS-102: a new registration's web
	// interface is off), is counted by its reason.
	if a := s.Do(r, http.MethodPost, "/api/v1/bastions", admin, map[string]any{"name": "partners"}); a.Status != http.StatusCreated {
		t.Fatalf("the registration: %d %s", a.Status, a.Body)
	}
	a = s.Do(r, http.MethodPost, "/api/v1/bastions/partners/tokens", admin, map[string]any{"ttlSeconds": 86400})
	own, _ := a.JSON(t)["token"].(string)
	if a.Status != http.StatusCreated || own == "" {
		t.Fatalf("the Bastion token: %d", a.Status)
	}
	if a := s.Do(r, http.MethodGet, iface.PathCataloguePublic, own, nil, iface.HeaderInterface, v); a.Status != http.StatusNotFound {
		t.Errorf("the catalogue while the web interface is off: %d %s", a.Status, a.Body)
	}
	if a := s.Do(r, http.MethodGet, "/api/npm/it", "", nil, iface.HeaderAuthorization, "Bearer "+own, iface.HeaderInterface, v); a.Status != http.StatusNotFound {
		t.Errorf("a forward of a path that names no repository: %d %s", a.Status, a.Body)
	}

	m := r.Metrics(t)
	for _, want := range []string{
		`quader_bastion_refused_requests_total{bastion="partners",reason="switched_off"} 1`,
		`quader_bastion_refused_requests_total{bastion="partners",reason="path"} 1`,
		`quader_bastion_interface_requests_total{bastion="unknown",operation="handshake",outcome="invalid_token"} 1`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("metrics lack %s", want)
		}
	}
}
