package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// R-API-016, R-EP-015, R-LIM-001: the class and the bucket every credential kind lands in, per route family: the management API's
// classes by the principal (the token's ID, or the session's user), the anonymous class and an endpoint's address key by the
// address prefix of R-LIM-002, and the package class by the subject of R-LIM-001. Unit tier, microseconds, no data.
func TestR_API_016_EveryCredentialKindLandsInItsClass(t *testing.T) {
	v4, v6a, v6b := netip.MustParseAddr("198.51.100.7"), netip.MustParseAddr("2001:db8:1:2::a"), netip.MustParseAddr("2001:db8:1:2:ffff::b")
	session := httpcaller.Principal{
		ID: "u-alice", Name: "alice", Kind: httpcaller.KindUser,
		Credential: httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "s1"},
	}
	pat := httpcaller.Principal{
		ID: "u-alice", Name: "alice", Kind: httpcaller.KindUser,
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "pat1", TokenType: httpcaller.TokenPAT},
	}
	sat := httpcaller.Principal{
		ID: "sa-deploy", Name: "deploy", Kind: httpcaller.KindServiceAccount,
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "sat1", TokenType: httpcaller.TokenSAT, TechnicalTokenID: "tt1"},
	}
	ci := httpcaller.Principal{
		ID: "m-1", Name: "ci", Kind: httpcaller.KindCI,
		Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "cit1", TokenType: httpcaller.TokenCIT},
	}
	ci.CI = &claims.Frozen{}
	ci.CI.IssuerID, ci.CI.RepositoryID = "iss", "4711"
	bastion := BastionPrincipal(bastionmain.Recognition{Bastion: "edge", BastionID: "b-1", TokenID: "bst1", Route: true})
	link := httpcaller.Principal{Kind: httpcaller.KindLink, Name: "hint", Credential: httpcaller.Credential{Method: httpcaller.MethodLink}}
	anon := httpcaller.AnonymousPrincipal()
	at := func(method, path string, p httpcaller.Principal, client netip.Addr) *http.Request {
		r := httptest.NewRequest(method, path, nil)
		return r.WithContext(httpcaller.WithPrincipal(httpserver.WithClient(r.Context(), client), p))
	}
	for _, tc := range []struct {
		name, method    string
		p               httpcaller.Principal
		client          netip.Addr
		limiter, bucket string
	}{
		{"a session reads as its user", "GET", session, v4, LimiterRead, "principal:u-alice"},
		{"a session writes as its user", "POST", session, v4, LimiterWrite, "principal:u-alice"},
		{"a personal token is its own bucket", "GET", pat, v4, LimiterRead, "token:pat1"},
		{"a technical token is its own bucket", "DELETE", sat, v4, LimiterWrite, "token:sat1"},
		{"a CI token is its own bucket", "GET", ci, v4, LimiterRead, "token:cit1"},
		{"a Bastion's interface POST is a read (R-BAS-008)", "POST", bastion, v4, LimiterRead, "token:bst1"},
		{"no credential: the IPv4 address", "GET", anon, v4, LimiterAnonymous, "198.51.100.7"},
		{"no credential: an IPv4-mapped address is the IPv4 address", "GET", anon, netip.MustParseAddr("::ffff:198.51.100.7"), LimiterAnonymous, "198.51.100.7"},
		{"no credential: an IPv6 address is its /64", "GET", anon, v6a, LimiterAnonymous, "2001:db8:1:2::/64"},
		{"no credential: another address of the same /64 shares its bucket", "POST", anon, v6b, LimiterAnonymous, "2001:db8:1:2::/64"},
	} {
		t.Run("R-API-016 /api/v1/ "+tc.name, func(t *testing.T) {
			if l, b := classify(at(tc.method, "/api/v1/repositories", tc.p, tc.client)); l != tc.limiter || b != tc.bucket {
				t.Fatalf("classify = %s %s, want %s %s", l, b, tc.limiter, tc.bucket)
			}
		})
	}
	picture := strings.Repeat("ab", 32)
	for _, tc := range []struct {
		name, method, path string
		p                  httpcaller.Principal
		limiter, bucket    string
	}{
		{"a user's image", "GET", "/api/v1/avatars/" + picture, session, LimiterImage, "principal:u-alice"},
		{"a project's image without a credential", "GET", "/api/v1/projects/web/avatar/" + picture, anon, LimiterImage, "198.51.100.7"},
		{"a repository's image, HEAD", "HEAD", "/api/v1/projects/web/repositories/npm/avatar/" + picture, pat, LimiterImage, "token:pat1"},
		{"the source is a read", "GET", "/api/v1/projects/web/avatar/source", session, LimiterRead, "principal:u-alice"},
		{"the record is a read", "GET", "/api/v1/projects/web/avatar", session, LimiterRead, "principal:u-alice"},
		{"an upload is a write", "PUT", "/api/v1/projects/web/avatar", session, LimiterWrite, "principal:u-alice"},
		{"another method on an image is a write", "DELETE", "/api/v1/avatars/" + picture, session, LimiterWrite, "principal:u-alice"},
		{"no digest: the class of the other reads", "GET", "/api/v1/avatars/abc", anon, LimiterAnonymous, "198.51.100.7"},
	} {
		t.Run("R-API-016 pictures: "+tc.name, func(t *testing.T) {
			if l, b := classify(at(tc.method, tc.path, tc.p, v4)); l != tc.limiter || b != tc.bucket {
				t.Fatalf("classify = %s %s, want %s %s", l, b, tc.limiter, tc.bucket)
			}
		})
	}
	for _, tc := range []struct {
		name, key string
		p         httpcaller.Principal
		client    netip.Addr
		bucket    string
	}{
		{"key principal: a token by its ID", "principal", pat, v4, "token:pat1"},
		{"key principal: a session by its user", "principal", session, v4, "principal:u-alice"},
		{"key principal: a link by the address prefix (R-STOR-113)", "principal", link, v6a, "addr:2001:db8:1:2::/64"},
		{"key principal: no credential by the address prefix", "principal", anon, v6b, "addr:2001:db8:1:2::/64"},
		{"key address: a token by the address prefix", "address", pat, v6a, "addr:2001:db8:1:2::/64"},
	} {
		t.Run("R-EP-015 "+tc.name, func(t *testing.T) {
			if b := endpointBucket(at("GET", "/files/-/x/y", tc.p, tc.client).Context(), tc.p, tc.key); b != tc.bucket {
				t.Fatalf("endpointBucket = %s, want %s", b, tc.bucket)
			}
		})
	}
	for _, tc := range []struct {
		name    string
		p       httpcaller.Principal
		client  netip.Addr
		subject string
	}{
		{"a session is its user", session, v4, "user:u-alice"},
		{"a personal token is its user, as the session", pat, v4, "user:u-alice"},
		{"a technical token is the technical token, not the secret", sat, v4, "technical_token:tt1"},
		{"a CI token is its issuer and project", ci, v4, "ci:iss:4711"},
		{"a link is the address prefix", link, v6a, "anonymous:2001:db8:1:2::/64"},
		{"no credential is the address prefix", anon, v6b, "anonymous:2001:db8:1:2::/64"},
	} {
		t.Run("R-LIM-001 package_write "+tc.name, func(t *testing.T) {
			r := at("PUT", "/api/npm/main/left-pad", tc.p, tc.client)
			s, _ := limits.SubjectOf(httplimit.CallerOf(r, tc.p, false))
			if got := s.String(); got != tc.subject {
				t.Fatalf("subject = %s, want %s", got, tc.subject)
			}
		})
	}
}

// boundRepos holds one repository of each format whose routes a bound host serves below /v2/.
type boundRepos struct{ repository.Reader }

func (boundRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	return repository.Repository{ID: "1", Name: name, Class: repository.Local, Format: strings.TrimSuffix(name.Key, "-local")}, nil
}

type (
	noHost    struct{ formats.Host }
	noDecider struct{ authz.Decider }
)

// R-LIM-005, R-API-016: package_write counts what publishes. The dispatcher tells the class which route a request reaches, and a route
// that is a step of an upload is in no class, on whatever address it is served; neither is the registry's token request. The manifest,
// the commit and a file are publishes, what a client asks for many files at once is counted with them, and so is every unsafe request that
// reaches no such route. Unit tier, milliseconds, no data.
func TestR_LIM_005_TheClassOfWritesCountsPublishes(t *testing.T) {
	disp, err := dispatch.New(dispatch.Options{Host: noHost{}, Decider: noDecider{}, Repos: boundRepos{}})
	if err != nil {
		t.Fatal(err)
	}
	class := func(method, path, bound string) string {
		r := httptest.NewRequest(method, path, nil)
		if bound != "" {
			r = r.WithContext(httpserver.WithResolved(r.Context(), httpserver.RequestInfo{RootRepository: qname.Repo{Project: "web", Key: bound}}))
		}
		return packageClass(r, limits.ModeEnforce, disp.UploadStepRoute)
	}
	const (
		session = "0e4b8d38-39a4-4d3e-9c1e-5a0d0f6c2a11"
		write   = LimiterPackageWrite
		jar     = "/api/maven/web/maven-local/org/acme/lib/1.0/lib-1.0.jar"
		hub     = "/api/huggingface/web/hf-local/"
		ollama  = "/api/ollama/web/ollama-local/v2/team/model/"
	)
	object := "acme/tiny.git/info/lfs/objects/" + strings.Repeat("ab", 32)
	for _, tc := range []struct{ name, method, path, bound, want string }{
		{"an image's upload starts", "POST", "/v2/web/oci-local/app/blobs/uploads/", "", ""},
		{"an image's part", "PATCH", "/v2/web/oci-local/app/blobs/uploads/" + session, "", ""},
		{"an image's upload ends", "PUT", "/v2/web/oci-local/app/blobs/uploads/" + session, "", ""},
		{"an image's upload is cancelled", "DELETE", "/v2/web/oci-local/app/blobs/uploads/" + session, "", ""},
		{"an image's upload on a bound host", "POST", "/v2/app/blobs/uploads/", "oci-local", ""},
		{"an image's manifest", "PUT", "/v2/web/oci-local/app/manifests/1", "", write},
		{"an image's manifest on a bound host", "PUT", "/v2/app/manifests/1", "oci-local", write},
		{"a reference that spells an upload", "PUT", "/v2/web/oci-local/app/manifests/a%2Fblobs%2Fuploads%2Fb", "", write},
		{"the token request", "POST", "/v2/_token", "", ""},

		{"an Ollama upload starts", "POST", ollama + "blobs/uploads/", "", ""},
		{"an Ollama part", "PATCH", ollama + "blobs/uploads/" + session, "", ""},
		{"an Ollama upload ends", "PUT", ollama + "blobs/uploads/" + session, "", ""},
		{"an Ollama manifest", "PUT", ollama + "manifests/1b", "", write},
		{"an Ollama upload on a bound host", "POST", "/v2/team/model/blobs/uploads/", "ollama-local", ""},
		{"an Ollama manifest on a bound host", "PUT", "/v2/team/model/manifests/1b", "ollama-local", write},

		{"a model's preupload", "POST", hub + "api/models/acme/tiny/preupload/main", "", write},
		{"a model's LFS batch", "POST", hub + "acme/tiny.git/info/lfs/objects/batch", "", write},
		{"a model's file", "PUT", hub + object + "/64", "", ""},
		{"a model's file is complete", "POST", hub + object + "/10485760", "", ""},
		{"a model's file is verified", "POST", hub + object + "/64/verify", "", ""},
		{"a model's xorb", "POST", hub + "api/xet/write/acme/tiny/" + strings.Repeat("ab", 32) + "/v1/xorbs/default/" + strings.Repeat("ab", 32), "", ""},
		{"a model's card is checked", "POST", hub + "api/validate-yaml", "", write},
		{"a dataset's file", "PUT", hub + "datasets/" + object + "/64", "", ""},
		{"a dataset's preupload", "POST", hub + "api/datasets/acme/tiny/preupload/main", "", write},
		{"a model's commit", "POST", hub + "api/models/acme/tiny/commit/main", "", write},
		{"a dataset's commit", "POST", hub + "api/datasets/acme/tiny/commit/main", "", write},
		{"a model repository", "POST", hub + "api/repos/create", "", write},
		{"a branch", "POST", hub + "api/models/acme/tiny/branch/dev", "", write},
		{"a tag", "POST", hub + "api/models/acme/tiny/tag/main", "", write},

		{"a Maven file", "PUT", jar, "", write},
		{"a Maven signature", "PUT", jar + ".asc", "", write},
		{"a Maven checksum", "PUT", jar + ".sha1", "", ""},
		{"a Maven signature's checksum", "PUT", jar + ".asc.md5", "", ""},
		{"a snapshot's checksum", "PUT", "/api/maven/web/maven-local/org/acme/lib/4.3-SNAPSHOT/lib-4.3-SNAPSHOT.jar.sha1", "", ""},
		{"a Maven document", "PUT", "/api/maven/web/maven-local/org/acme/lib/maven-metadata.xml", "", ""},
		{"a Maven document's checksum", "PUT", "/api/maven/web/maven-local/org/acme/lib/maven-metadata.xml.sha1", "", ""},
		{"a checksum of no file of the layout", "PUT", "/api/maven/web/maven-local/readme.txt.sha1", "", write},

		{"an npm publish", "PUT", "/api/npm/web/npm-local/left-pad", "", write},
		{"a raw file", "PUT", "/files/web/generic-local/blobs/uploads/a.bin", "", write},
		{"a path of no route", "PUT", "/api/ollama/web/ollama-local/nothing", "", write},
		{"a read", "GET", "/v2/web/oci-local/app/blobs/uploads/" + session, "", ""},
	} {
		if got := class(tc.method, tc.path, tc.bound); got != tc.want {
			t.Errorf("%s: %s %s is in the class %q, want %q", tc.name, tc.method, tc.path, got, tc.want)
		}
	}
	// Every route of every format, so that a further format's mark is asked here without a row of its own.
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		base := "/api/" + id + "/web/" + id + "-local/"
		if f.Descriptor().RegistryRoot {
			base = "/v2/web/" + id + "-local/"
		}
		for _, rt := range f.Routes() {
			for _, ex := range rt.Examples {
				want := LimiterPackageWrite
				if rt.Method == http.MethodGet || rt.UploadStep {
					want = ""
				}
				if got := class(rt.Method, base+ex, ""); got != want {
					t.Errorf("%s %s%s (%s) is in the class %q, want %q", rt.Method, base, ex, rt.Name, got, want)
				}
			}
		}
	}
}
