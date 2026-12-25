package outbound

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/sourcestub"
)

func sshSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestR_TF_017_GitOverSSHSignsInWithTheRemotesKey: an ssh:// request runs git-upload-pack with protocol version 2 under the pinned host
// key and answers what the server writes after its advertisement (formats/terraform.md Q-TF-105); a key the host refuses is
// upstream_auth_failed, a request without a key or pinned host key is refused before a connection, and a server that does not answer
// with version 2 is upstream_error. The refused host key is the integration test's (terraformremote).
func TestR_TF_017_GitOverSSHSignsInWithTheRemotesKey(t *testing.T) {
	client := sshSigner(t)
	stub, err := sourcestub.New(sourcestub.Config{SSHClient: client.PublicKey()})
	if err != nil {
		t.Fatal(err)
	}
	run, err := stub.StartSSH("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &sshTransport{dial: (&net.Dialer{}).DialContext}
	lsRefs := "0014command=ls-refs\n0001" + "0020ref-prefix refs/tags/v5.0.0\n" + "0000"
	do := func(a *SSHAccess, path string) (*http.Response, error) {
		u, _ := url.Parse("ssh://git@127.0.0.1:" + run.Port + path)
		ctx := context.Background()
		if a != nil {
			ctx = WithSSH(ctx, *a)
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(lsRefs))
		return tr.RoundTrip(req)
	}
	// failed runs a request that must fail and closes the body of one that did not.
	failed := func(a *SSHAccess, path string) error {
		resp, err := do(a, path)
		if resp != nil {
			_ = resp.Body.Close()
		}
		return err
	}
	code := func(err error) string {
		if e, ok := errs.As(err); ok {
			return e.Code
		}
		return ""
	}
	pinnedKeys := []ssh.PublicKey{stub.HostKey()}

	resp, err := do(&SSHAccess{Signer: client, HostKeys: pinnedKeys}, sourcestub.SSHRepo)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), " refs/tags/"+sourcestub.SSHTag) {
		t.Fatalf("ls-refs over SSH answered %d %q", resp.StatusCode, body)
	}

	if err := failed(&SSHAccess{Signer: sshSigner(t), HostKeys: pinnedKeys}, sourcestub.SSHRepo); code(err) != errs.CodeUpstreamAuthFailed {
		t.Errorf("a key the host does not know: %v, want upstream_auth_failed", err)
	}
	if err := failed(nil, sourcestub.SSHRepo); code(err) != errs.CodeUpstreamAuthFailed {
		t.Errorf("no key: %v, want upstream_auth_failed", err)
	}
	if err := failed(&SSHAccess{Signer: client, HostKeys: pinnedKeys}, "/acme/none.git"); err == nil || !strings.Contains(err.Error(), "does not appear to be a git repository") {
		t.Errorf("a repository the host does not have: %v, want the server's message", err)
	}
	if err := readAdvertisement(strings.NewReader("000eversion 1\n0000")); code(err) != errs.CodeUpstreamError {
		t.Errorf("an advertisement of version 1: %v, want upstream_error", err)
	}
}

// TestR_TF_017_NoSHA1SignatureOverSSH: an RSA key signs with SHA-2 alone, the host's and Quader's own (Q-TF-790): a host that can prove
// itself with its RSA key only through SHA-1, and one that takes a sign-in only so, are refused in a sentence that says why, and with
// SHA-2 both succeed. In process, one RSA key generated, about 0.2 s.
func TestR_TF_017_NoSHA1SignatureOverSSH(t *testing.T) {
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewSignerFromKey(rk)
	if err != nil {
		t.Fatal(err)
	}
	if got := hostKeyAlgorithms([]ssh.PublicKey{key.PublicKey()}); !slices.Equal(got, []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}) {
		t.Errorf("the algorithms of a pinned RSA key: %v", got)
	}
	sha1 := []string{ssh.KeyAlgoRSA}
	sha2 := []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	for _, c := range []struct {
		name         string
		host, signIn []string // what the host signs with, and what it takes a sign-in with
		code, words  string
	}{
		{"SHA-2 both ways", sha2, sha2, errs.CodeUpstreamError, "protocol version 2"}, // signed in: the server ends the session
		{"a host that signs with SHA-1 alone", sha1, sha2, errs.CodeUpstreamUnreachable, "SHA-1"},
		{"a host that takes a sign-in with SHA-1 alone", sha2, sha1, errs.CodeUpstreamAuthFailed, "SHA-1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			hostKey, err := ssh.NewSignerWithAlgorithms(key.(ssh.AlgorithmSigner), c.host)
			if err != nil {
				t.Fatal(err)
			}
			cfg := &ssh.ServerConfig{
				PublicKeyAuthAlgorithms: c.signIn,
				PublicKeyCallback:       func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return &ssh.Permissions{}, nil },
			}
			cfg.AddHostKey(hostKey)
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = l.Close() })
			go oldGitHost(l, cfg)
			ctx := WithSSH(t.Context(), SSHAccess{Signer: key, HostKeys: []ssh.PublicKey{key.PublicKey()}})
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "ssh://git@"+l.Addr().String()+"/acme/net.git", http.NoBody)
			resp, err := (&sshTransport{dial: (&net.Dialer{}).DialContext}).RoundTrip(req)
			if resp != nil {
				_ = resp.Body.Close()
			}
			e, ok := errs.As(err)
			if !ok || e.Code != c.code || !strings.Contains(e.Detail, c.words) {
				t.Fatalf("%v, want %s with %q", err, c.code, c.words)
			}
		})
	}
}

// oldGitHost serves one connection of l and answers its command with Git's protocol version 1.
func oldGitHost(l net.Listener, cfg *ssh.ServerConfig) {
	conn, err := l.Accept()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for ch := range chans {
		c, creqs, err := ch.Accept()
		if err != nil {
			return
		}
		go func() {
			for r := range creqs {
				_ = r.Reply(r.Type == "exec", nil)
				if r.Type == "exec" {
					_, _ = io.WriteString(c, "000eversion 1\n0000")
					_ = c.Close()
				}
			}
		}()
	}
}

// TestR_TF_017_TheSSHCommandIsQuotedAsGitQuotesIt: the path git-upload-pack is asked for is the URL's, "/~user" without its "/", in
// single quotes with a quote and "!" escaped as Git's sq_quote_buf does, so that no path runs another command on the host.
func TestR_TF_017_TheSSHCommandIsQuotedAsGitQuotesIt(t *testing.T) {
	for in, want := range map[string]string{
		"/acme/net.git":     `'/acme/net.git'`,
		"/~alice/net.git":   `'~alice/net.git'`,
		"/a'b; rm -rf /":    `'/a'\''b; rm -rf /'`,
		"/x!y":              `'/x'\!'y'`,
		"/$(touch pwned)`x": "'/$(touch pwned)`x'",
	} {
		if got := shellQuote(gitPath(in)); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

// TestR_TF_017_ASourcesCredentialGoesToItsOriginAlone: the credential of a source (a location's user information, an S3 signature, a
// Google token) is set on the first hop to its origin over https, replaces the repository's credential and custom headers on every hop,
// and goes to no redirect target and to no other origin (formats/terraform.md Q-TF-106 to Q-TF-108).
func TestR_TF_017_ASourcesCredentialGoesToItsOriginAlone(t *testing.T) {
	origin, _ := url.Parse("https://sources.example.org")
	p := &CredentialPolicy{Origin: origin, Headers: creds, SendCredentials: []string{"sources.example.org", "other.example.org"}}
	sc := SourceCredential{Origin: origin, Apply: func(r *http.Request) { r.Header.Set("Authorization", "Basic c291cmNl") }}
	for _, tc := range []struct {
		name, target string
		hop          int
		want         string
	}{
		{"the first hop to the origin", "https://sources.example.org/m.tgz", 0, "Basic c291cmNl"},
		{"a redirect back to the origin", "https://sources.example.org/m.tgz", 1, ""},
		{"another origin", "https://other.example.org/m.tgz", 0, ""},
		{"the origin over http", "http://sources.example.org/m.tgz", 0, ""},
		{"another port", "https://sources.example.org:8443/m.tgz", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequestWithContext(WithSourceCredential(context.Background(), sc), http.MethodGet, tc.target, nil)
			req.Header.Set("X-Api-Key", "set by a format")
			p.Decorate(req, tc.hop)
			if got := req.Header.Get("Authorization"); got != tc.want {
				t.Errorf("Authorization %q, want %q", got, tc.want)
			}
			if req.Header.Get("X-Api-Key") != "" {
				t.Error("the repository's custom header went with the source's request")
			}
		})
	}
}
