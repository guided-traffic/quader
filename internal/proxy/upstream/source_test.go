package upstream

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_TF_017_AnS3RequestIsSignedAsTheAWSSignerSignsIt: the in-house Signature Version 4 of an S3 GET is the AWS SDK's, with and without
// a session token, for a key with a space and a query (formats/terraform.md Q-TF-107).
func TestR_TF_017_AnS3RequestIsSignedAsTheAWSSignerSignsIt(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	for _, key := range []AWSKey{
		{ID: "AKID" + "EXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"},
		{ID: "ASIA" + "EXAMPLE", Secret: "c2VjcmV0", Token: "session-token/with+chars="},
	} {
		target := "https://acme-modules.s3.eu-central-1.amazonaws.com/net/v1.0.0%20final.tar.xz?versionId=3%2Fa&a=b"
		ours, _ := http.NewRequest(http.MethodGet, target, nil)
		signS3(ours, key, "eu-central-1", now)

		theirs, _ := http.NewRequest(http.MethodGet, target, nil)
		theirs.Header.Set("X-Amz-Content-Sha256", emptySHA256)
		err := v4.NewSigner().SignHTTP(context.Background(), aws.Credentials{AccessKeyID: key.ID, SecretAccessKey: key.Secret, SessionToken: key.Token},
			theirs, emptySHA256, "s3", "eu-central-1", now, func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true })
		if err != nil {
			t.Fatal(err)
		}
		if got, want := ours.Header.Get("Authorization"), theirs.Header.Get("Authorization"); got != want {
			t.Errorf("token %t:\n ours   %s\n theirs %s", key.Token != "", got, want)
		}
	}
}

// sourceClient is a client of the upstream registry.example.org with the extra host sources.example.org and an SSH host pinned on port
// 2222.
func sourceClient(t *testing.T) *Client {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	origin, _ := url.Parse("https://registry.example.org/")
	return &Client{
		key: "tf-remote", origin: origin,
		settings: repository.RemoteSettings{ExtraHosts: []repository.ExtraHost{{Pattern: "sources.example.org"}}},
		policy:   &outbound.CredentialPolicy{Origin: origin},
		src:      sources{knownHosts: "[git.example.org]:2222 " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp)))},
	}
}

// TestR_TF_017_TheHostsASourceIsFetchedFrom: an ssh:// source goes to a host and port the remote pins a key for, and nowhere else; a
// cleartext source the format marked goes to the upstream's host or an extra host over http; every other source keeps the rules of
// [Client.Allowed] (formats/terraform.md R-TF-017, Q-TF-105, Q-TF-110).
func TestR_TF_017_TheHostsASourceIsFetchedFrom(t *testing.T) {
	c := sourceClient(t)
	plain := SourceAccess{Cleartext: true}
	for _, tc := range []struct {
		name, target string
		access       SourceAccess
		want         string
	}{
		{"a pinned SSH host and port", "ssh://git@git.example.org:2222/acme/net.git", SourceAccess{}, ""},
		{"the SSH host on a port it is not pinned for", "ssh://git@git.example.org/acme/net.git", SourceAccess{}, errs.CodeForeignHostDenied},
		{"an SSH host nobody pinned", "ssh://git@other.example.org:2222/acme/net.git", SourceAccess{}, errs.CodeForeignHostDenied},
		{"cleartext to an extra host", "http://sources.example.org/m.tgz", plain, ""},
		{"cleartext the format did not mark", "http://sources.example.org/m.tgz", SourceAccess{}, errs.CodeInsecureRedirect},
		{"cleartext to a host nobody named", "http://evil.example.net/m.tgz", plain, errs.CodeForeignHostDenied},
		{"https to a host nobody named", "https://evil.example.net/m.tgz", SourceAccess{}, errs.CodeForeignHostDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, _ := url.Parse(tc.target)
			err := c.AllowedSource(u, tc.access)
			got := ""
			if e, ok := errs.As(err); ok {
				got = e.Code
			} else if err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Errorf("%v, want %q", err, tc.want)
			}
		})
	}
}

// authorizationOf is the Authorization header the first hop of a request to target carries in ctx.
func authorizationOf(t *testing.T, ctx context.Context, c *Client, target string) string {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	c.policy.Decorate(req, 0)
	return req.Header.Get("Authorization")
}

// TestR_TF_017_TheCredentialOfASource: which credential the first hop of a source's request carries (formats/terraform.md Q-TF-106 to
// Q-TF-108): the location's own user information or AWS key to the location's host; the remote's S3 key to an S3 host of AWS and to an
// extra host with sendCredentials, never to another; nothing over http; and an SSH source without a key is refused.
func TestR_TF_017_TheCredentialOfASource(t *testing.T) {
	c := sourceClient(t)
	c.src.s3 = &AWSKey{ID: "AKID" + "REMOTE", Secret: "remote-secret"}
	own := AWSKey{ID: "AKID" + "LOCATION", Secret: "location-secret"}
	for _, tc := range []struct {
		name, target string
		access       SourceAccess
		want         string // a prefix of the Authorization header; empty: none
	}{
		{"the location's user information", "https://sources.example.org/basic/m.tgz", SourceAccess{Basic: url.UserPassword("u", "p")}, "Basic dTpw"},
		{"user information over http", "http://sources.example.org/basic/m.tgz", SourceAccess{Basic: url.UserPassword("u", "p"), Cleartext: true}, ""},
		{
			"the remote's key to an S3 host of AWS", "https://acme.s3.eu-central-1.amazonaws.com/m.tgz",
			SourceAccess{Sign: SignS3, Region: "eu-central-1"},
			"AWS4-HMAC-SHA256 Credential=AKIDREMOTE/",
		},
		{"the remote's key to an endpoint the administrator did not trust", "https://sources.example.org/private/m.tgz", SourceAccess{Sign: SignS3, Region: "us-east-1"}, ""},
		{
			"the location's key to its own endpoint", "https://sources.example.org/private/m.tgz",
			SourceAccess{Sign: SignS3, Region: "us-east-1", AWS: own},
			"AWS4-HMAC-SHA256 Credential=AKIDLOCATION/",
		},
		{"GCS without a service account", "https://www.googleapis.com/storage/v1/b/acme/o/m.zip?alt=media", SourceAccess{Sign: SignGCS}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, _ := url.Parse(tc.target)
			ctx, err := c.SourceContext(context.Background(), u, tc.access)
			if err != nil {
				t.Fatal(err)
			}
			if got := authorizationOf(t, ctx, c, tc.target); tc.want == "" && got != "" || !strings.HasPrefix(got, tc.want) {
				t.Errorf("Authorization %q, want %q", got, tc.want)
			}
		})
	}
	trusted := *c
	trusted.policy = &outbound.CredentialPolicy{Origin: c.origin, SendCredentials: []string{"sources.example.org"}}
	u, _ := url.Parse("https://sources.example.org/private/m.tgz")
	ctx, _ := trusted.SourceContext(context.Background(), u, SourceAccess{Sign: SignS3, Region: "us-east-1"})
	if got := authorizationOf(t, ctx, &trusted, u.String()); !strings.HasPrefix(got, "AWS4-HMAC-SHA256 Credential=AKIDREMOTE/") {
		t.Errorf("an extra host with sendCredentials: Authorization %q, want the remote's key", got)
	}
	sshURL, _ := url.Parse("ssh://git@git.example.org:2222/acme/net.git")
	if _, err := c.SourceContext(context.Background(), sshURL, SourceAccess{}); err == nil {
		t.Error("an SSH source without a key got a context")
	} else if e, _ := errs.As(err); e.Code != errs.CodeUpstreamAuthFailed {
		t.Errorf("an SSH source without a key: %v, want upstream_auth_failed", err)
	}
	weak, err := rsa.GenerateKey(rand.Reader, 1024) //nolint:gosec // the short key the rule refuses (Q-TF-790)
	if err != nil {
		t.Fatal(err)
	}
	short := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(weak)})
	if _, err := c.SourceContext(context.Background(), sshURL, SourceAccess{SSHKey: short}); err == nil || !strings.Contains(err.Error(), "fewer than 2048 bits") {
		t.Errorf("a location's own RSA key of 1024 bits: %v, want a refusal that names its length", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestR_TF_017_AServiceAccountMintsItsOwnToken: a GCS source of a remote with a service account carries a token Google's token endpoint
// issued for an RS256 JWT of RFC 7523 the account's key signed (issuer the account, audience the endpoint, Cloud Storage's read-only
// scope); the token is minted once and kept while it lives, and goes to Google's storage hosts alone (formats/terraform.md Q-TF-108).
func TestR_TF_017_AServiceAccountMintsItsOwnToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	c := sourceClient(t)
	c.src.gcs = &serviceAccount{email: "reader@acme.iam.gserviceaccount.com", keyID: "k1", key: key}
	exchanges := 0
	c.exchange = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		exchanges++
		if r.URL.String() != repository.GoogleTokenURI || r.Header.Get("Authorization") != "" {
			t.Errorf("token request to %s with Authorization %q", r.URL, r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		parts := strings.Split(form.Get("assertion"), ".")
		if form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || len(parts) != 3 {
			t.Fatalf("token request %s", body)
		}
		sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
			t.Errorf("the assertion's signature: %v", err)
		}
		raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
		var cl struct {
			Iss, Scope, Aud string
			Iat, Exp        int64
		}
		_ = json.Unmarshal(raw, &cl)
		if cl.Iss != "reader@acme.iam.gserviceaccount.com" || cl.Aud != repository.GoogleTokenURI || cl.Scope != gcsScope || cl.Exp-cl.Iat != 3600 {
			t.Errorf("claims %s", raw)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"access_token":"ya29.minted","expires_in":3599}`)), Request: r}, nil
	})}
	for _, target := range []string{
		"https://www.googleapis.com/storage/v1/b/acme/o/m.zip?alt=media",
		"https://storage.googleapis.com/storage/v1/b/acme/o/m.zip?alt=media",
	} {
		u, _ := url.Parse(target)
		ctx, err := c.SourceContext(context.Background(), u, SourceAccess{Sign: SignGCS})
		if err != nil {
			t.Fatal(err)
		}
		if got := authorizationOf(t, ctx, c, target); got != "Bearer ya29.minted" {
			t.Errorf("%s: Authorization %q", target, got)
		}
	}
	if exchanges != 1 {
		t.Errorf("%d token requests, want 1", exchanges)
	}
	u, _ := url.Parse("https://sources.example.org/gcs/m.zip")
	ctx, _ := c.SourceContext(context.Background(), u, SourceAccess{Sign: SignGCS})
	if got := authorizationOf(t, ctx, c, u.String()); got != "" {
		t.Errorf("a host that is not Google's: Authorization %q", got)
	}
}

// TestR_TF_017_AKeyReadsOnlyWhatItsListNames: with an allow-list the remote's S3 key and its Google token go only with a request for an
// object the list names, whichever way the address writes the bucket; any other object is asked for anonymous and the refusal says so; an
// SSH repository the list does not name is refused before a connection, unless the location brings its own key (formats/terraform.md
// Q-TF-22290).
func TestR_TF_017_AKeyReadsOnlyWhatItsListNames(t *testing.T) {
	c := sourceClient(t)
	c.policy.SendCredentials = []string{"sources.example.org"}
	c.src.s3 = &AWSKey{ID: "AKID" + "REMOTE", Secret: "remote-secret"}
	c.src.gcs = &serviceAccount{token: "ya29.kept", expires: time.Now().Add(time.Hour)}
	c.src.s3Buckets, c.src.gcsBuckets = []string{"acme-modules/net", "acme.dotted"}, []string{"acme-modules/net"}
	c.src.sshRepositories = []string{"git.example.org:2222/acme"}
	own := AWSKey{ID: "AKID" + "LOCATION", Secret: "location-secret"}
	s3, gcs := SourceAccess{Sign: SignS3, Region: "eu-central-1"}, SourceAccess{Sign: SignGCS}
	for _, tc := range []struct {
		target   string
		access   SourceAccess
		want     string // a prefix of the Authorization header; empty: none
		withheld bool
	}{
		{"https://acme-modules.s3.eu-central-1.amazonaws.com/net/m.tgz", s3, "AWS4-HMAC-SHA256 Credential=AKIDREMOTE/", false},
		{"https://acme-modules.s3.eu-central-1.amazonaws.com/state/m.tgz", s3, "", true},
		{"https://payroll.s3.eu-central-1.amazonaws.com/acme-modules/net/m.tgz", s3, "", true},
		{"https://acme.dotted.s3.payroll.s3.eu-central-1.amazonaws.com/m.tgz", s3, "", true},
		{"https://s3.eu-central-1.amazonaws.com/acme.dotted/m.tgz", s3, "AWS4-HMAC-SHA256 Credential=AKIDREMOTE/", false},
		{"https://s3.eu-central-1.amazonaws.com/pay.roll/m.tgz", s3, "", true},
		{"https://s3-eu-west-1.amazonaws.com/acme-modules/net/m.tgz", s3, "", true},
		{"https://sources.example.org/acme-modules/net/m.tgz", s3, "AWS4-HMAC-SHA256 Credential=AKIDREMOTE/", false},
		{"https://sources.example.org/acme-modules/net/../../payroll/m.tgz", s3, "", true},
		{"https://payroll.s3.eu-central-1.amazonaws.com/m.tgz", SourceAccess{Sign: SignS3, Region: "eu-central-1", AWS: own}, "AWS4-HMAC-SHA256 Credential=AKIDLOCATION/", false},
		{"https://cdn.example.net/payroll/m.tgz", s3, "", false},
		{"https://www.googleapis.com/storage/v1/b/acme-modules/o/net%2Fm.zip?alt=media", gcs, "Bearer ya29.kept", false},
		{"https://www.googleapis.com/storage/v1/b/payroll/o/net%2Fm.zip?alt=media", gcs, "", true},
	} {
		u, _ := url.Parse(tc.target)
		ctx, err := c.SourceContext(context.Background(), u, tc.access)
		if err != nil {
			t.Fatal(err)
		}
		if got := authorizationOf(t, ctx, c, tc.target); tc.want == "" && got != "" || !strings.HasPrefix(got, tc.want) {
			t.Errorf("%s: Authorization %q, want %q", tc.target, got, tc.want)
		}
		if why := c.KeyWithheld(u, tc.access); (why != "") != tc.withheld {
			t.Errorf("%s: withheld %q, want one: %t", tc.target, why, tc.withheld)
		}
	}
	for target, want := range map[string]string{
		"ssh://git@git.example.org:2222/acme/net.git":     "",
		"ssh://git@git.example.org:2222/payroll/net.git":  errs.CodeTerraformModuleSourceRefused,
		"ssh://git@git.example.org:2222/acme-old/net.git": errs.CodeTerraformModuleSourceRefused,
	} {
		u, _ := url.Parse(target)
		got := ""
		if e, ok := errs.As(c.AllowedSource(u, SourceAccess{})); ok {
			got = e.Code
		}
		if got != want {
			t.Errorf("%s: %q, want %q", target, got, want)
		}
		if err := c.AllowedSource(u, SourceAccess{SSHKey: []byte("the location's own")}); err != nil {
			t.Errorf("%s with the location's own key: %v", target, err)
		}
	}
}
