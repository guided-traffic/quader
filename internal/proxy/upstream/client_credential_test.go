package upstream

import (
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_STOR_016_AClientSaysWhetherItAsksWithTheRepositorysCredential: an account, a custom header, a client certificate and a key of
// remote.sources each make a client ask as the repository and not as anyone (remote-curation.md Q-CUR-93310); the pinned hosts of a
// source without a key do not. Unit, no request.
func TestR_STOR_016_AClientSaysWhetherItAsksWithTheRepositorysCredential(t *testing.T) {
	certificate := "partner"
	for name, c := range map[string]struct {
		settings repository.RemoteSettings
		src      sources
		want     bool
	}{
		"nothing":                        {repository.RemoteSettings{AuthMode: repository.AuthNone}, sources{}, false},
		"a source's hosts without a key": {repository.RemoteSettings{AuthMode: repository.AuthNone}, sources{knownHosts: "git.example ssh-ed25519 AAAA"}, false},
		"basic":                          {repository.RemoteSettings{AuthMode: repository.AuthBasic}, sources{}, true},
		"bearer":                         {repository.RemoteSettings{AuthMode: repository.AuthBearer}, sources{}, true},
		"a custom header": {
			repository.RemoteSettings{AuthMode: repository.AuthNone, Headers: []repository.Header{{Name: "X-Team", Value: "a"}}}, sources{}, true,
		},
		"a client certificate": {repository.RemoteSettings{AuthMode: repository.AuthNone, ClientCertificate: &certificate}, sources{}, true},
		"an S3 key":            {repository.RemoteSettings{AuthMode: repository.AuthNone}, sources{s3: &AWSKey{ID: "id"}}, true},
		"a Google key":         {repository.RemoteSettings{AuthMode: repository.AuthNone}, sources{gcs: &serviceAccount{}}, true},
	} {
		if got := (&Client{settings: c.settings, src: c.src}).SendsCredential(); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
