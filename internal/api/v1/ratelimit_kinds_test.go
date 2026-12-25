package v1

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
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

// R-LIM-005, R-API-016: package_write counts what publishes. On the registry paths neither the token request nor a step of a blob's
// upload is in it, whatever its method, on the default host and on a bound one; every other unsafe route of the two formats served
// there is, and so is another format's publish. The routes are the formats' own tables, so a new step of an upload is asked here.
// Unit tier, microseconds, no data.
func TestR_LIM_005_TheClassOfWritesCountsPublishes(t *testing.T) {
	class := func(method, path string) string {
		return packageClass(httptest.NewRequest(method, path, nil), limits.ModeEnforce)
	}
	steps, publishes := 0, 0
	for _, f := range []struct {
		format formats.Format
		base   string
	}{{oci.New(), "/v2/web/docker-local/"}, {oci.New(), "/v2/"}, {ollama.New(), "/"}} {
		for _, rt := range f.format.Routes() {
			for _, ex := range rt.Examples {
				want := LimiterPackageWrite
				switch {
				case rt.Method == http.MethodGet || rt.Method == http.MethodHead:
					want = ""
				case strings.Contains(rt.Template, "/blobs/uploads/"):
					want = ""
					steps++
				default:
					publishes++
				}
				if got := class(rt.Method, f.base+ex); got != want {
					t.Errorf("%s %s%s (%s) is in the class %q, want %q", rt.Method, f.base, ex, rt.Name, got, want)
				}
			}
		}
	}
	if steps == 0 || publishes == 0 {
		t.Fatalf("the route tables gave %d steps of an upload and %d other writes", steps, publishes)
	}
	for _, tc := range []struct{ method, path, want string }{
		{"POST", "/v2/_token", ""},
		{"PUT", "/api/npm/web/npm-local/left-pad", LimiterPackageWrite},
		{"PUT", "/files/web/generic-local/blobs/uploads/a.bin", LimiterPackageWrite},
		{"PUT", "/v2/web/docker-local/app/manifests/a%2Fblobs%2Fuploads%2Fb", LimiterPackageWrite},
	} {
		if got := class(tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s is in the class %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}
