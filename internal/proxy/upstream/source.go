package upstream

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// SourceAccess is what an upstream request of a remote needs beside itself when it fetches a source its upstream's document names on
// another host (formats.SourceAccess, which formathost turns into this; formats/terraform.md R-TF-017, Q-TF-104 to Q-TF-110).
type SourceAccess struct {
	// Cleartext lets the request go over HTTP without TLS although the upstream is reached over HTTPS; no credential goes with it.
	Cleartext bool
	// Basic is the location's own user information, sent to the request's host on its first hop and nowhere else.
	Basic *url.Userinfo
	// SSHKey is the location's own private key of an ssh:// request.
	SSHKey []byte
	// Sign names the store whose key signs the request: SignS3 or SignGCS.
	Sign string
	// Region is the AWS region an S3 request is signed for.
	Region string
	// AWS is the location's own AWS key.
	AWS AWSKey
	// Note is the format's own, carried to the answer's request and never sent.
	Note string
}

// AWSKey is an AWS access key.
type AWSKey struct{ ID, Secret, Token string }

// The values of SourceAccess.Sign.
const (
	SignS3  = "s3"
	SignGCS = "gcs"
)

type sourceAccessKey struct{}

// WithSourceAccess returns ctx carrying a.
func WithSourceAccess(ctx context.Context, a SourceAccess) context.Context {
	return context.WithValue(ctx, sourceAccessKey{}, a)
}

// SourceAccessOf is the access of WithSourceAccess; false when ctx carries none.
func SourceAccessOf(ctx context.Context) (SourceAccess, bool) {
	a, ok := ctx.Value(sourceAccessKey{}).(SourceAccess)
	return a, ok
}

// sources is the remote's own access to the sources (remote.sources), resolved when the client is built: each key and the allow-list of
// what it may read, which is empty for everything the key can (Q-TF-22290).
type sources struct {
	knownHosts      string
	sshSigner       ssh.Signer
	sshRepositories []string
	s3              *AWSKey
	s3Buckets       []string
	gcs             *serviceAccount
	gcsBuckets      []string
}

// serviceAccount is a Google service account's key and the token last minted with it.
type serviceAccount struct {
	email, keyID string
	key          *rsa.PrivateKey

	mu      sync.Mutex
	token   string
	expires time.Time
}

// resolveSources reads remote.sources and the rows of its secrets: a secret that does not open or parse fails the build as a password
// does, so that a broken key is the repository's 502 upstream_secret_unavailable and never an anonymous request.
func (c *Clients) resolveSources(id int64, key string, s repository.RemoteSettings, rows []repository.StoredSecret) (sources, error) {
	var out sources
	if s.Sources == nil {
		return out, nil
	}
	out.knownHosts, out.sshRepositories = s.Sources.SSH.KnownHosts, s.Sources.SSH.AllowedRepositories
	out.s3Buckets, out.gcsBuckets = s.Sources.S3.AllowedBuckets, s.Sources.GCS.AllowedBuckets
	if s.Sources.SSH.PrivateKey != nil {
		v, err := c.secretOf(id, key, rows, repository.FieldSourcesSSHKey)
		if err != nil {
			return out, err
		}
		val, _ := v.get()
		if out.sshSigner, err = outbound.ParseSSHKey([]byte(val.Reveal())); err != nil {
			return out, fmt.Errorf("the stored SSH key %w", err)
		}
	}
	if s.Sources.S3.SecretAccessKey != nil {
		v, err := c.secretOf(id, key, rows, repository.FieldSourcesS3Secret)
		if err != nil {
			return out, err
		}
		val, _ := v.get()
		out.s3 = &AWSKey{ID: s.Sources.S3.AccessKeyID, Secret: val.Reveal()}
	}
	if s.Sources.GCS.ServiceAccountKey != nil {
		v, err := c.secretOf(id, key, rows, repository.FieldSourcesGCSKey)
		if err != nil {
			return out, err
		}
		val, _ := v.get()
		sa, err := parseServiceAccount(val.Reveal())
		if err != nil {
			return out, err
		}
		out.gcs = sa
	}
	return out, nil
}

func parseServiceAccount(v string) (*serviceAccount, error) {
	k, why := repository.ParseServiceAccountKey(v)
	if why != "" {
		return nil, errors.New("the stored service account key " + why)
	}
	return &serviceAccount{email: k.ClientEmail, keyID: k.PrivateKeyID, key: k.RSA}, nil
}

// hasSources reports whether the settings hold a secret of remote.sources, whose rows the build reads.
func hasSources(s repository.RemoteSettings) bool {
	return s.Sources != nil && (s.Sources.SSH.PrivateKey != nil || s.Sources.S3.SecretAccessKey != nil || s.Sources.GCS.ServiceAccountKey != nil)
}

// AllowedSource is [Client.Allowed] for the request of a source (formats/terraform.md R-TF-017): an ssh:// address is allowed for a
// host and port remote.sources.ssh.knownHosts pins, which is the list of the SSH hosts the remote fetches from; an http:// address the
// format marked Cleartext is allowed on the hosts of [Client.Allowed] although the upstream is reached over https. Every other address
// is [Client.Allowed]'s. A repository the SSH key's allow-list does not name is refused here, before a connection: there is no anonymous
// SSH (Q-TF-22290). A location's own sshkey is not the remote's key and asks no list.
func (c *Client) AllowedSource(u *url.URL, a SourceAccess) error {
	switch {
	case strings.EqualFold(u.Scheme, "ssh"):
		if len(c.pinned(u)) == 0 {
			return errs.E(errs.UpstreamFailed, errs.CodeForeignHostDenied, "The upstream document points to the SSH host "+sshAddr(u)+
				", for which the repository "+c.key+" pins no host key (remote.sources.ssh.knownHosts).", refusedTarget(u))
		}
		if len(a.SSHKey) == 0 && !repository.AllowsRepository(c.src.sshRepositories, u.Hostname(), sshPort(u), u.Path) {
			return errs.E(errs.UpstreamFailed, errs.CodeTerraformModuleSourceRefused, "Quader did not sign in to "+sshAddr(u)+": the repository "+
				strconv.Quote(strings.TrimPrefix(u.Path, "/"))+" is not among those the SSH key of "+c.key+
				" may read (remote.sources.ssh.allowedRepositories).")
		}
		return nil
	case a.Cleartext && strings.EqualFold(u.Scheme, "http"):
		return c.allowedHost(u)
	}
	return c.Allowed(u)
}

func sshAddr(u *url.URL) string { return u.Hostname() + ":" + strconv.Itoa(sshPort(u)) }

// sshPort is the port of an ssh:// address: 22 without one, 0, which nothing pins, for one that is no number.
func sshPort(u *url.URL) int {
	p := u.Port()
	if p == "" {
		return 22
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		return 0
	}
	return n
}

// pinned are the host keys the remote pins for the host and port of u.
func (c *Client) pinned(u *url.URL) []ssh.PublicKey {
	return repository.PinnedKeys(c.src.knownHosts, u.Hostname(), sshPort(u))
}

// SourceContext is the context a source's request is sent with: a, read back from the answer's request (the format's note), and the
// credential of the source on the request's first hop, which replaces the remote's (outbound.WithSourceCredential, outbound.WithSSH):
//
//   - ssh://: the location's sshkey, else the key of remote.sources.ssh, with the host keys pinned for the host;
//   - the location's user information: Basic credentials to its host;
//   - s3: the location's AWS key, else the key of remote.sources.s3 for an S3 host of AWS or an extra host with sendCredentials, over
//     https; anonymous otherwise;
//   - gcs: a token of the service account of remote.sources.gcs for Google's storage hosts, over https; anonymous without one.
//
// The remote's S3 key and its token go only with a request for an object their allow-list names; any other object is asked for anonymous,
// as a public one is (Q-TF-22290, [Client.KeyWithheld]).
func (c *Client) SourceContext(ctx context.Context, u *url.URL, a SourceAccess) (context.Context, error) {
	ctx = WithSourceAccess(ctx, a)
	https := strings.EqualFold(u.Scheme, "https")
	switch {
	case strings.EqualFold(u.Scheme, "ssh"):
		signer := c.src.sshSigner
		if len(a.SSHKey) > 0 {
			s, err := outbound.ParseSSHKey(a.SSHKey)
			if err != nil {
				return ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The key in the module's address (sshkey) "+err.Error()+".", errs.WithCause(err))
			}
			signer = s
		}
		if signer == nil {
			return ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The repository "+c.key+
				" has no SSH key (remote.sources.ssh.privateKey) to sign in to "+sshAddr(u)+" with.")
		}
		return outbound.WithSSH(ctx, outbound.SSHAccess{Signer: signer, HostKeys: c.pinned(u)}), nil
	case a.Basic != nil && https:
		user := a.Basic.Username()
		pass, _ := a.Basic.Password()
		return withSource(ctx, u, func(r *http.Request) { r.SetBasicAuth(user, pass) }), nil
	case a.Sign == SignS3 && https:
		key := a.AWS
		if key.ID == "" {
			if c.src.s3 == nil || !c.s3Host(u) || !repository.AllowsBucket(c.src.s3Buckets, s3Object(u)) {
				return ctx, nil
			}
			key = *c.src.s3
		}
		region := a.Region
		return withSource(ctx, u, func(r *http.Request) { signS3(r, key, region, time.Now()) }), nil
	case a.Sign == SignGCS && https && c.src.gcs != nil && googleStorageHost(u.Hostname()) && repository.AllowsBucket(c.src.gcsBuckets, gcsObject(u)):
		token, err := c.gcsToken(ctx)
		if err != nil {
			return ctx, err
		}
		return withSource(ctx, u, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }), nil
	}
	return ctx, nil
}

func withSource(ctx context.Context, u *url.URL, apply func(*http.Request)) context.Context {
	o := *u
	return outbound.WithSourceCredential(ctx, outbound.SourceCredential{Origin: &o, Apply: apply})
}

// KeyWithheld says, for the refusal of a source's request to u, that the remote's key would have gone with it but for its allow-list; ""
// when no list held a key back.
func (c *Client) KeyWithheld(u *url.URL, a SourceAccess) string {
	if !strings.EqualFold(u.Scheme, "https") {
		return ""
	}
	const why = " Quader asked for it without the remote's "
	switch {
	case a.Sign == SignS3 && a.AWS.ID == "" && c.src.s3 != nil && c.s3Host(u) && !repository.AllowsBucket(c.src.s3Buckets, s3Object(u)):
		return why + "S3 key, whose allowed buckets (remote.sources.s3.allowedBuckets) do not name it."
	case a.Sign == SignGCS && c.src.gcs != nil && googleStorageHost(u.Hostname()) && !repository.AllowsBucket(c.src.gcsBuckets, gcsObject(u)):
		return why + "service account, whose allowed buckets (remote.sources.gcs.allowedBuckets) do not name it."
	}
	return ""
}

// s3Object is the object of an S3 request as <bucket>/<key>, read from the address that is sent: <bucket>.s3.<region>.<partition> names
// the bucket in its host, s3.<region>.<partition> and an S3-compatible endpoint in its path (formats/terraform.md Q-TF-106). "" for
// another host of AWS, which no allow-list names.
func s3Object(u *url.URL) string {
	h := strings.ToLower(u.Hostname())
	path := strings.TrimPrefix(u.Path, "/")
	if !slices.ContainsFunc(repository.S3Domains(), func(d string) bool { return strings.HasSuffix(h, d) }) {
		return path
	}
	// The last ".s3." ends the bucket: a bucket's own name may hold one.
	if i := strings.LastIndex(h, ".s3."); i >= 0 {
		return h[:i] + "/" + path
	}
	if strings.HasPrefix(h, "s3.") {
		return path
	}
	return ""
}

// gcsObject is the object of a request of the JSON API, /storage/v1/b/<bucket>/o/<object>, as <bucket>/<object>; "" for another address.
func gcsObject(u *url.URL) string {
	rest, ok := strings.CutPrefix(u.Path, "/storage/v1/b/")
	bucket, object, named := strings.Cut(rest, "/o/")
	if !ok || !named || strings.Contains(bucket, "/") {
		return ""
	}
	return bucket + "/" + object
}

// s3Host reports whether the remote's S3 key may go to u: an S3 host of AWS, or an extra host with sendCredentials (an S3-compatible
// endpoint the administrator trusts with it).
func (c *Client) s3Host(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	for _, sfx := range repository.S3Domains() {
		if strings.HasSuffix(h, sfx) && (strings.Contains(h, ".s3.") || strings.Contains(h, ".s3-") || strings.HasPrefix(h, "s3.") || strings.HasPrefix(h, "s3-")) {
			return true
		}
	}
	return c.policy != nil && outbound.HostIn(c.policy.SendCredentials, h)
}

// googleStorageHost reports whether h is a host of Google's storage JSON API.
func googleStorageHost(h string) bool {
	return slices.Contains(repository.GoogleStorageHosts(), strings.ToLower(h))
}

// The scope and lifetime of a service account's token (Google's "Using OAuth 2.0 for Server to Server Applications").
const (
	gcsScope     = "https://www.googleapis.com/auth/devstorage.read_only"
	gcsTokenLife = time.Hour
)

// gcsToken is a token of the remote's service account: the one minted last while it has a minute left, else a new one from Google's
// token endpoint for a JWT the key signs (RFC 7523). The exchange goes through the remote's client, without the remote's credential and
// following no redirect; the token is kept in the client's memory and never stored.
func (c *Client) gcsToken(ctx context.Context) (string, error) {
	sa := c.src.gcs
	sa.mu.Lock()
	defer sa.mu.Unlock()
	now := time.Now()
	if sa.token != "" && now.Add(time.Minute).Before(sa.expires) {
		return sa.token, nil
	}
	assertion, err := sa.assertion(now)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	rctx := outbound.WithCredentialInBody(outbound.WithoutCredentials(ctx))
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, repository.GoogleTokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	refused := func(why string) error {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "Google did not issue a token for the service account of the repository "+
			c.key+" (remote.sources.gcs): "+why+".")
	}
	resp, err := c.ExchangeHTTP().Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", refused("its token endpoint answered " + strconv.Itoa(resp.StatusCode))
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&t); err != nil || t.AccessToken == "" || strings.ContainsAny(t.AccessToken, "\r\n") {
		return "", refused("its token endpoint answered no token")
	}
	life := time.Duration(t.ExpiresIn) * time.Second
	if life <= 0 || life > gcsTokenLife {
		life = gcsTokenLife
	}
	sa.token, sa.expires = t.AccessToken, now.Add(life)
	return sa.token, nil
}

// assertion is the JWT of RFC 7523 the service account signs with RS256: issuer the account, audience Google's token endpoint, the
// read-only scope of Cloud Storage, an hour long.
func (sa *serviceAccount) assertion(now time.Time) (string, error) {
	header := map[string]string{"alg": "RS256", "typ": "JWT"}
	if sa.keyID != "" {
		header["kid"] = sa.keyID
	}
	claims := map[string]any{
		"iss": sa.email, "scope": gcsScope, "aud": repository.GoogleTokenURI,
		"iat": now.Unix(), "exp": now.Add(gcsTokenLife).Unix(),
	}
	h, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	cl, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString(h) + "." + enc.EncodeToString(cl)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, sa.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + enc.EncodeToString(sig), nil
}
