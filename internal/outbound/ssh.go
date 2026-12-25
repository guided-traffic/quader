package outbound

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/errs"
)

// SSHAccess is what a request to an ssh:// URL signs in with (formats/terraform.md Q-TF-105): the private key, and the host keys the
// remote repository pins for the host and port of the request. A host that shows another key is refused before anything is sent; there
// is no trust on first use.
type SSHAccess struct {
	Signer   ssh.Signer
	HostKeys []ssh.PublicKey
}

type sshAccessKey struct{}

// WithSSH makes the ssh:// requests made with the returned context sign in with a.
func WithSSH(ctx context.Context, a SSHAccess) context.Context {
	return context.WithValue(ctx, sshAccessKey{}, a)
}

// ErrSSHHostKey is matched by errors.Is when an SSH host showed a key that is none of the pinned ones.
var ErrSSHHostKey = errors.New("the SSH host key is none of the pinned keys")

// sshTransport is the round tripper of the scheme ssh of a client's transport: a request is Git's protocol version 2 over SSH
// (gitprotocol-v2, "SSH and file transport"). It runs git-upload-pack <path> with GIT_PROTOCOL=version=2, reads the capability
// advertisement, writes the request's body (a command) and answers 200 with what the server writes after it. The connection is dialed
// as every connection of the client is, so the egress address policy and the source network apply; a proxy is not used.
type sshTransport struct {
	dial    func(ctx context.Context, network, addr string) (net.Conn, error)
	timeout time.Duration // of the handshake and the advertisement; 0: 30 s
}

// maxSSHAdvertisement bounds the capability advertisement and maxSSHStderr what of the server's errors is kept.
const (
	maxSSHAdvertisement = 64 << 10
	maxSSHStderr        = 4 << 10
)

func (t *sshTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer func() { _ = req.Body.Close() }()
	}
	a, ok := req.Context().Value(sshAccessKey{}).(SSHAccess)
	if !ok || a.Signer == nil || len(a.HostKeys) == 0 {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "No SSH key and pinned host key are configured for "+req.URL.Host+".")
	}
	port := req.URL.Port()
	if port == "" {
		port = "22"
	}
	addr := net.JoinHostPort(req.URL.Hostname(), port)
	signer, err := withoutSHA1(a.Signer)
	if err != nil {
		return nil, err
	}
	timeout := t.timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx := req.Context()
	conn, err := t.dial(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(timeout))
	cfg := &ssh.ClientConfig{
		User:              req.URL.User.Username(),
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback:   pinned(a.HostKeys),
		HostKeyAlgorithms: hostKeyAlgorithms(a.HostKeys),
		Timeout:           timeout,
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		stop()
		_ = conn.Close()
		return nil, handshakeFailure(addr, err)
	}
	client := ssh.NewClient(c, chans, reqs)
	closeAll := func() {
		stop()
		_ = client.Close()
	}
	body, err := t.exchange(client, req)
	if err != nil {
		closeAll()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	body.close = closeAll
	return &http.Response{
		Status: "200 OK", StatusCode: http.StatusOK, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header:        http.Header{"Content-Type": {"application/x-git-upload-pack-result"}},
		Body:          body,
		ContentLength: -1,
		Request:       req,
	}, nil
}

// handshakeFailure is a failed handshake or sign-in in a sentence that says why, where Quader knows it; any other error is as it was.
func handshakeFailure(addr string, err error) error {
	var none *ssh.AlgorithmNegotiationError
	switch {
	case errors.Is(err, ErrSSHHostKey):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamSSHHostKeyRefused, "The SSH host "+addr+
			" showed a host key that is none of the keys the repository pins for it; nothing was sent.", errs.WithCause(err))
	case errors.As(err, &none) && none.What == "host key" && slices.Contains(none.RequestedAlgorithms, ssh.KeyAlgoRSA):
		// The peer signs with its RSA key, which is pinned, and neither of rsaSHA2 is among what it offers.
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "The SSH host "+addr+
			" signs with its RSA key only with SHA-1, which Quader does not accept: pin an Ed25519 key of the host, or fetch over HTTPS.", errs.WithCause(err))
	case strings.Contains(err.Error(), "no common public key signature algorithm"):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The SSH host "+addr+
			" takes a sign-in with an RSA key only with SHA-1, which Quader does not use: use an Ed25519 key, or fetch over HTTPS.", errs.WithCause(err))
	case strings.Contains(err.Error(), "unable to authenticate"):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "The SSH host "+addr+" refused the repository's key.", errs.WithCause(err))
	}
	return err
}

// exchange runs git-upload-pack, reads the capability advertisement and writes the command.
func (t *sshTransport) exchange(client *ssh.Client, req *http.Request) (*sshBody, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	_ = sess.Setenv("GIT_PROTOCOL", "version=2") // a server that does not accept it answers protocol version 0, refused below
	stdin, err := sess.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &boundedBuffer{max: maxSSHStderr}
	sess.Stderr = stderr
	if err := sess.Start("git-upload-pack " + shellQuote(gitPath(req.URL.Path))); err != nil {
		return nil, err
	}
	if err := readAdvertisement(stdout); err != nil {
		// The server's message arrives on its own stream, copied as it comes: the session's end, bounded, lets it arrive first.
		waited := make(chan struct{})
		go func() { _ = sess.Wait(); close(waited) }()
		select {
		case <-waited:
		case <-time.After(time.Second):
		}
		if msg := stderr.String(); msg != "" {
			return nil, fmt.Errorf("%w: %s", err, msg)
		}
		return nil, err
	}
	if req.Body != nil {
		if _, err := io.Copy(stdin, req.Body); err != nil {
			return nil, err
		}
	}
	_ = stdin.Close() // the end of the commands: git-upload-pack answers the one it read and ends
	return &sshBody{r: stdout, sess: sess}, nil
}

// readAdvertisement reads the capability advertisement up to its flush packet; it must announce protocol version 2.
func readAdvertisement(r io.Reader) error {
	first, total := true, 0
	var hdr [4]byte
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return fmt.Errorf("ssh: reading the capability advertisement: %w", err)
		}
		n, err := strconv.ParseUint(string(hdr[:]), 16, 16)
		if err != nil {
			return errors.New("ssh: the server's answer is no pkt-line")
		}
		if n == 0 {
			if first {
				return errors.New("ssh: the server announced no capabilities")
			}
			return nil
		}
		if n < 4 || total+int(n) > maxSSHAdvertisement {
			return errors.New("ssh: the capability advertisement is malformed or too large")
		}
		total += int(n)
		line := make([]byte, n-4)
		if _, err := io.ReadFull(r, line); err != nil {
			return fmt.Errorf("ssh: reading the capability advertisement: %w", err)
		}
		if first && string(bytes.TrimSuffix(line, []byte("\n"))) != "version 2" {
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The SSH host does not speak Git's protocol version 2, which Quader fetches with.")
		}
		first = false
	}
}

// gitPath is the path git-upload-pack is asked for, as Git's own SSH transport writes it: the URL's path, "/~user/…" without its "/".
func gitPath(p string) string {
	if strings.HasPrefix(p, "/~") {
		return p[1:]
	}
	return p
}

// shellQuote quotes s for the remote shell as Git's sq_quote_buf does: in single quotes, a quote as '\” and "!" outside them.
func shellQuote(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		switch r {
		case '\'':
			b.WriteString(`'\''`)
		case '!':
			b.WriteString(`'\!'`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// pinned accepts a host key that is one of keys and refuses every other with ErrSSHHostKey.
func pinned(keys []ssh.PublicKey) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		for _, k := range keys {
			if bytes.Equal(k.Marshal(), key.Marshal()) {
				return nil
			}
		}
		return ErrSSHHostKey
	}
}

// hostKeyAlgorithms are the algorithms of the pinned keys, so that a host with several keys shows a pinned one; an RSA key's without SHA-1.
func hostKeyAlgorithms(keys []ssh.PublicKey) []string {
	var out []string
	add := func(a ...string) {
		for _, x := range a {
			found := false
			for _, y := range out {
				found = found || x == y
			}
			if !found {
				out = append(out, x)
			}
		}
	}
	for _, k := range keys {
		if k.Type() == ssh.KeyAlgoRSA {
			add(rsaSHA2()...)
			continue
		}
		add(k.Type())
	}
	return out
}

// sshBody is the answer's body: what git-upload-pack writes after the advertisement. Close ends the session and the connection.
type sshBody struct {
	r     io.Reader
	sess  *ssh.Session
	close func()
	once  sync.Once
}

func (b *sshBody) Read(p []byte) (int, error) { return b.r.Read(p) }

func (b *sshBody) Close() error {
	b.once.Do(func() {
		_ = b.sess.Close()
		if b.close != nil {
			b.close()
		}
	})
	return nil
}

// boundedBuffer keeps the first max bytes written to it.
type boundedBuffer struct {
	mu  sync.Mutex
	max int
	b   bytes.Buffer
}

func (w *boundedBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := w.max - w.b.Len(); room > 0 {
		if len(p) > room {
			w.b.Write(p[:room])
		} else {
			w.b.Write(p)
		}
	}
	return len(p), nil
}

func (w *boundedBuffer) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(w.b.String())
}
