package ollama

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The remote's own key (R-OLL-011, Q-OLL-10). Every Ollama remote holds an ed25519 key, generated in the transaction that creates it and
// sealed in ollama_remote_keys (internal/formatdata/ollama). When the upstream answers 401 with a Bearer challenge whose realm is on the
// upstream's own host, the remote asks the realm for a token as Ollama does (server/auth.go): GET <realm>?nonce&scope&service&ts, signed
// with the key; it never signs for a realm on another host, which is Ollama's own rule. The data port signs: the private key never
// reaches the format.
//
//	upstream ─▶ 401 Bearer realm="https://<upstream host>/v2/token",service="ollama",scope="-"
//	remote   ─▶ GET https://<upstream host>/v2/token?nonce=…&scope=-&service=ollama&ts=<unix>
//	            Authorization: <base64 ssh-ed25519 wire key>:<base64 signature over "GET,<that URL>,<base64(hex(sha256("")))>">
//	upstream ─▶ 200 {"token":"…"}; the request is sent again with Authorization: Bearer …

// SignsTokenRequest implements [formats.TokenSigner]: the engine sends the signature of TokenRequest as it is and no credential with it.
func (remoteAdapter) SignsTokenRequest() {}

const (
	// maxTokenBytes bounds a token of an upstream's realm: a longer one is refused.
	maxTokenBytes = 16 << 10
	// maxChallengeBytes bounds the challenge that is read.
	maxChallengeBytes = 8 << 10
)

// challenge is one challenge of a WWW-Authenticate field: its scheme in lower case and its parameters, names in lower case.
type challenge struct {
	scheme string
	params map[string]string
}

func isChallengeToken(c byte) bool {
	switch {
	case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		return true
	}
	return strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}

// parseChallenges reads the challenges of one WWW-Authenticate value (RFC 9110 11.6.1): a scheme, then comma-separated name=value
// parameters whose value is a token or a quoted string. A value above the bound reads as none.
func parseChallenges(s string) []challenge {
	if len(s) > maxChallengeBytes {
		return nil
	}
	var out []challenge
	i := 0
	blank := func() {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
	}
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == ',') {
			i++
		}
		j := i
		for j < len(s) && isChallengeToken(s[j]) {
			j++
		}
		if j == i {
			return out
		}
		tok := s[i:j]
		i = j
		blank()
		if i >= len(s) || s[i] != '=' || len(out) == 0 {
			out = append(out, challenge{scheme: strings.ToLower(tok), params: map[string]string{}})
			continue
		}
		i++
		blank()
		val := quotedOrToken(s, &i)
		if last := &out[len(out)-1]; last.params[strings.ToLower(tok)] == "" {
			last.params[strings.ToLower(tok)] = val
		}
	}
}

// quotedOrToken reads a parameter's value at *i, a quoted string or a token, and moves *i past it.
func quotedOrToken(s string, i *int) string {
	var val strings.Builder
	if *i < len(s) && s[*i] == '"' {
		*i++
		for *i < len(s) && s[*i] != '"' {
			if s[*i] == '\\' && *i+1 < len(s) {
				*i++
			}
			val.WriteByte(s[*i])
			*i++
		}
		*i++
		return val.String()
	}
	for *i < len(s) && s[*i] != ',' && s[*i] != ' ' && s[*i] != '\t' {
		val.WriteByte(s[*i])
		*i++
	}
	return val.String()
}

// bearerChallenge finds the Bearer challenge of an answer: its realm, service and scope.
func bearerChallenge(h http.Header) (c challenge, ok bool) {
	for _, v := range h.Values("Www-Authenticate") {
		for _, c := range parseChallenges(v) {
			if c.scheme == "bearer" {
				return c, true
			}
		}
	}
	return challenge{}, false
}

// sameHost reports whether two URLs name one host and effective port.
func sameHost(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if strings.EqualFold(u.Scheme, "http") {
			return "80"
		}
		return "443"
	}
	return a != nil && b != nil && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}

// authFailed is the answer to a challenge the remote does not follow: 502 upstream_auth_failed.
func authFailed(why string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, why)
}

// tokenScope is the scope of a token request. A challenge that names a repository's scope is asked for the repository the request is
// for, never for the one of a remembered challenge (Q-OCI-82); any other scope, registry.ollama.ai's "-" among them, is asked as the
// challenge names it, as Ollama asks it.
func tokenScope(rc formats.RemoteContext, orig *http.Request, p formats.Path, named string) string {
	if !strings.HasPrefix(named, "repository:") {
		return named
	}
	if t, err := parseTarget(p); err == nil {
		name, _ := upstreamSpelling(context.Background(), t)
		return "repository:" + name + ":pull"
	}
	if orig != nil && orig.URL != nil {
		base := strings.TrimSuffix(rc.Upstream.Path, "/") + "/" + apiRoot + "/"
		if rest, ok := strings.CutPrefix(orig.URL.Path, base); ok {
			if segs := strings.Split(rest, "/"); len(segs) >= 3 {
				return "repository:" + segs[0] + "/" + segs[1] + ":pull"
			}
		}
	}
	return named
}

// TokenRequest answers the upstream's Bearer challenge with Ollama's signed token request (R-OLL-011). A realm on a host other than the
// upstream's is not followed: 502 upstream_auth_failed, as Ollama refuses it. A challenge that is no Bearer challenge is no handshake.
func (remoteAdapter) TokenRequest(ctx context.Context, rc formats.RemoteContext, orig *http.Request, p formats.Path, _ int, h http.Header) (*http.Request, string, bool, error) {
	c, ok := bearerChallenge(h)
	if !ok {
		return nil, "", false, nil
	}
	realm, err := url.Parse(c.params["realm"])
	if err != nil || (realm.Scheme != "http" && realm.Scheme != "https") || realm.Host == "" || realm.User != nil {
		return nil, "", false, authFailed("The upstream asks for a sign-in that is no address of a token service (Hugging Face asks so for a model " +
			"that does not exist or is private); the remote signs only for a token service on the upstream's own host.")
	}
	if !sameHost(realm, rc.Upstream) {
		return nil, "", false, authFailed("The upstream's token service is on " + realm.Host + ", not on the upstream's own host " +
			rc.Upstream.Host + "; the remote signs no token request for another host, as Ollama signs none.")
	}
	if rc.Repo == nil {
		return nil, "", false, authFailed("The remote's key cannot be read for this request.")
	}
	st, err := portOf(rc.Data)
	if err != nil {
		return nil, "", false, err
	}
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	scope := tokenScope(rc, orig, p, c.params["scope"])
	q := url.Values{
		"nonce": {base64.RawURLEncoding.EncodeToString(nonce)}, "scope": {scope}, "service": {c.params["service"]},
		"ts": {strconv.FormatInt(time.Now().Unix(), 10)},
	}
	realm.RawQuery, realm.Fragment = q.Encode(), ""
	signed, err := st.SignTokenRequest(ctx, rc.Repo.NumericID(), realm.String())
	if err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return nil, "", false, authFailed("The remote holds no key of its own to sign the upstream's token request with.")
		}
		return nil, "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realm.String(), nil)
	if err != nil {
		return nil, "", false, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	req.Header.Set("Authorization", signed)
	req.Header.Set("Accept", "application/json")
	// The key names what the token is for: the engine leaves the query, whose nonce and time are new for every request, out of it.
	return req, "service=" + c.params["service"] + "&scope=" + scope, true, nil
}

// ReadToken reads the realm's 2xx answer, {"token":…}, and when it names one expires_in in seconds. A token that is empty, longer than
// 16 KiB or no header field value is refused.
func (remoteAdapter) ReadToken(_ context.Context, _ formats.RemoteContext, _ int, body []byte) (string, time.Duration, error) {
	var doc struct {
		Token       string  `json:"token"`
		AccessToken string  `json:"access_token"`
		ExpiresIn   float64 `json:"expires_in"`
	}
	bad := func(why string) error {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's token service "+why+".")
	}
	if err := untrusted.UnmarshalJSON(body, untrusted.Limits{DocumentBytes: 64 << 10}, &doc); err != nil {
		return "", 0, bad("answered with something that is no token document")
	}
	tok := doc.Token
	if tok == "" {
		tok = doc.AccessToken
	}
	switch {
	case tok == "":
		return "", 0, bad("answered without a token")
	case len(tok) > maxTokenBytes:
		return "", 0, bad("answered with a token longer than 16 KiB")
	}
	for i := 0; i < len(tok); i++ {
		if tok[i] <= ' ' || tok[i] >= 0x7f {
			return "", 0, bad("answered with a token that is no header value")
		}
	}
	var ttl time.Duration
	if doc.ExpiresIn > 0 && doc.ExpiresIn < float64(24*time.Hour/time.Second) {
		ttl = time.Duration(doc.ExpiresIn * float64(time.Second))
	}
	return "Bearer " + tok, ttl, nil
}
