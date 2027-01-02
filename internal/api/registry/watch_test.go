package registry_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/api/bastionmark"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/qname"
)

// namesAsked records the names of repositories the marking counts.
type namesAsked []string

func (*namesAsked) BytesOf(bastionmain.Recognition) *atomic.Int64 { return nil }
func (*namesAsked) CredentialRefused(bastionmain.Recognition)     {}
func (n *namesAsked) NotDistributed(_ bastionmain.Recognition, name qname.Repo) {
	*n = append(*n, name.String())
}

// TestR_BAS_9350_ANameAskedWithARegistryTokenThatDoesNotCoverItCounts: the enforcement point refuses a registry token whose grant does not
// name the image before the dispatcher sees the request; the repository it asks for counts as one a route names. One the Bastion distributes
// and one the grant covers count nothing.
func TestR_BAS_9350_ANameAskedWithARegistryTokenThatDoesNotCoverItCounts(t *testing.T) {
	m := newMount(t, nil, "")
	var counted namesAsked
	marker := bastionmark.New(bastionmark.Options{
		Watch: &counted, Distributes: func(_ string, key qname.Repo) bool { return key == local || key == hub },
	})
	forward := func(path string) int {
		counted = nil
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
		r.Header.Set("Authorization", "Bearer "+m.mint(registrytoken.Grant{Entries: []registrytoken.Entry{{Repo: local, Name: "app", Actions: registrytoken.Pull}}}))
		rec := bastionmain.Recognition{Bastion: "edge-1", Interface: iface.InterfaceVersion}
		w := httptest.NewRecorder()
		marker.Stage()(m.handler).ServeHTTP(w, r.WithContext(bastionmain.WithRecognition(r.Context(), rec)))
		return w.Code
	}
	for path, c := range map[string]struct {
		code int
		want []string
	}{
		"/v2/web/nope/app/manifests/1":         {http.StatusUnauthorized, []string{"web/nope"}},
		"/v2/web/docker-hub/app/manifests/1":   {http.StatusUnauthorized, nil},
		"/v2/web/docker-local/app/manifests/1": {http.StatusOK, nil},
		"/v2/_catalog":                         {http.StatusUnauthorized, nil},
	} {
		if code := forward(path); code != c.code || !slices.Equal(counted, c.want) {
			t.Errorf("%s: %d, counted %v, want %d and %v", path, code, counted, c.code, c.want)
		}
	}
}
