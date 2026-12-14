package terraform

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// codeLogins is the host's command-line login of an endpoint that offers terraform login.
type codeLogins struct{ formats.CommandLineLogins }

func (codeLogins) CodeLogin(context.Context, *formats.Request) (formats.CodeLogin, bool) {
	return formats.CodeLogin{
		Client: "terraform-cli", AuthorizationPath: "/api/v1/auth/code/authorize", TokenPath: "/api/v1/auth/code/token", PortMin: 10000, PortMax: 10010,
	}, true
}

// TestR_TF_002_TheDiscoveryDocumentAnnouncesTheLogin: where the endpoint offers the login, the document carries login.v1 as both clients
// read it, after the registry services; an anonymous caller who may not read the repository gets login.v1 alone, and without the login
// the challenge stands (R-TF-002, R-TF-009, Q-TF-91, Q-TF-92). Unit: three in-memory requests.
func TestR_TF_002_TheDiscoveryDocumentAnnouncesTheLogin(t *testing.T) {
	const login = `"login.v1":{"client":"terraform-cli","grant_types":["authz_code"],"authz":"/api/v1/auth/code/authorize","token":"/api/v1/auth/code/token","ports":[10000,10010]}`
	ctx := context.Background()
	t.Run("R-TF-002 a reader gets the services and the login", func(t *testing.T) {
		h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Logins: codeLogins{}})
		r, err := h.Serve(ctx, http.MethodGet, DiscoveryPath, nil, false)
		want := `{"modules.v1":"/api/terraform/it/tf-local/v1/modules/","providers.v1":"/api/terraform/it/tf-local/v1/providers/",` + login + `}`
		if err != nil || r.Code != http.StatusOK || r.Body.String() != want {
			t.Fatalf("%v %d %s", err, r.Code, r.Body)
		}
	})
	anonymous := func(t formats.Target) error { return authz.Unauthenticated() }
	t.Run("R-TF-002 an anonymous caller who may not read the repository gets the login alone", func(t *testing.T) {
		h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Logins: codeLogins{}, Allow: anonymous})
		r, err := h.Serve(ctx, http.MethodGet, DiscoveryPath, nil, false)
		if err != nil || r.Code != http.StatusOK || r.Body.String() != `{`+login+`}` {
			t.Fatalf("%v %d %s", err, r.Code, r.Body)
		}
	})
	t.Run("R-TF-002 without the login an anonymous caller gets the challenge", func(t *testing.T) {
		h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Allow: anonymous})
		r, _ := h.Serve(ctx, http.MethodGet, DiscoveryPath, nil, false)
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	})
}
