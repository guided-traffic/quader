// Package sourcestub is the test upstream of the module sources a remote Terraform repository fetches on hosts other than its registry
// (formats/terraform.md R-TF-017, Q-TF-105 to Q-TF-110): an S3-compatible endpoint whose private bucket checks AWS Signature Version 4,
// Google Cloud Storage's JSON API with its token endpoint, a Mercurial web server's archives, an archive behind Basic credentials, the same
// over HTTP without TLS, and Git over SSH with a pinned host key. Every module is generated in code and a few hundred bytes; every request
// is counted.
//
// Hosts, told apart by the Host header on one TLS listener (and on the plain one of StartPlain):
//
//	sources.localhost (Host)
//	  /public/<key>                         a module archive by the key's suffix: .tar.gz, .tgz, .tar.xz or .zip
//	  /private/<key>                        the same, for a request signed with Config.AWS (SigV4 checked with the AWS SDK's signer)
//	  /basic/<key>                          the same, for Basic credentials Config.BasicUser and Config.BasicPassword
//	  /hg/<repo>/archive/<rev>.tar.gz       hgweb's archive: one top directory <repo>-<rev>/ with .hg_archival.txt; the repository
//	                                        noarchive answers 403 as a server without web.allow-archive does
//	www.googleapis.com (GoogleStorageHost)  /storage/v1/b/<bucket>/o/<object>?alt=media; the bucket private needs a token of
//	                                        oauth2.googleapis.com
//	oauth2.googleapis.com (GoogleTokenHost) POST /token: a JWT of RFC 7523 signed by Config.ServiceAccount, answered with a token
//
// and on the SSH listener (StartSSH) the command git-upload-pack '<path>' of Git's protocol version 2 for the repository /acme/net.git,
// whose tag v5.0.0 holds the module, to a client that signs in with Config.SSHClient as the user git.
package sourcestub

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/ulikunitz/xz"
	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/test/gitstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The host names of the stub.
const (
	Host              = "sources.localhost"
	GoogleStorageHost = "www.googleapis.com"
	GoogleTokenHost   = "oauth2.googleapis.com" //nolint:gosec // a host name, no credential
	SSHHost           = "ssh.localhost"
)

// Hosts are the names the TLS certificate of the stub carries.
var Hosts = []string{Host, GoogleStorageHost, GoogleTokenHost}

// The repository of the SSH listener and its tag.
const (
	SSHRepo = "/acme/net.git"
	SSHTag  = "v5.0.0"
)

// MainTF is the module's one Terraform file, which every archive of the stub holds at its root.
const MainTF = "variable \"name\" {\n  type = string\n}\n"

// Config configures a Server.
type Config struct {
	// AWS is the key the bucket private accepts.
	AWS struct{ ID, Secret string }
	// ServiceAccount is the public key and the email of the service account whose tokens read the GCS bucket private.
	ServiceAccount struct {
		Email string
		Key   *rsa.PublicKey
	}
	// BasicUser and BasicPassword are the credentials of /basic/.
	BasicUser, BasicPassword string
	// SSHClient is the public key a client signs in with over SSH.
	SSHClient ssh.PublicKey
}

// Server is the stub. It is safe for concurrent use.
type Server struct {
	cfg     Config
	counter stubkit.Counter
	hostKey ssh.Signer
	git     *gitstub.Server

	mu     sync.Mutex
	tokens map[string]bool
	sshN   int
}

// New builds the stub. Its SSH host key is generated from a fixed seed, so HostKey is the same on every run.
func New(cfg Config) (*Server, error) {
	seed := sha256.Sum256([]byte("sourcestub host key"))
	hk, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seed[:]))
	if err != nil {
		return nil, err
	}
	repo := gitstub.NewRepo([]gitstub.File{{Path: "main.tf", Content: MainTF}}, SSHTag)
	git := &gitstub.Server{}
	git.Put(SSHRepo, repo)
	return &Server{cfg: cfg, hostKey: hk, git: git, tokens: map[string]bool{}}, nil
}

// HostKey is the SSH host key, as a public key.
func (s *Server) HostKey() ssh.PublicKey { return s.hostKey.PublicKey() }

// Counts are the requests the HTTP hosts saw.
func (s *Server) Counts() stubkit.Counts { return s.counter.Snapshot() }

// SSHSessions is how many SSH sessions ran a command.
func (s *Server) SSHSessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sshN
}

// Running is a listener of the stub.
type Running struct {
	// Addr is the listener's address; Port its port.
	Addr, Port string
	close      func() error
	hosts      []string
}

// DialOverride maps "host:port" of the stub's hosts on this listener's port to its address, and Google's two hosts on port 443.
func (r *Running) DialOverride() map[string]string {
	out := map[string]string{}
	for _, h := range r.hosts {
		out[h] = r.Addr
	}
	return out
}

// Close stops the listener.
func (r *Running) Close() error { return r.close() }

// Start serves the HTTP hosts over TLS on addr.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	return s.listen(addr, cfg)
}

// StartPlain serves the HTTP hosts over HTTP without TLS on addr.
func (s *Server) StartPlain(addr string) (*Running, error) { return s.listen(addr, nil) }

func (s *Server) listen(addr string, cfg *tls.Config) (*Running, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	if cfg != nil {
		srv.TLSConfig = cfg.Clone()
		go func() { _ = srv.ServeTLS(ln, "", "") }()
	} else {
		go func() { _ = srv.Serve(ln) }()
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	run := &Running{Addr: ln.Addr().String(), Port: port, close: srv.Close, hosts: []string{net.JoinHostPort(Host, port)}}
	if cfg != nil {
		run.hosts = append(run.hosts, net.JoinHostPort(GoogleStorageHost, "443"), net.JoinHostPort(GoogleTokenHost, "443"))
	}
	return run, nil
}

// StartSSH serves Git over SSH on addr; the host is SSHHost on the listener's port.
func (s *Server) StartSSH(addr string) (*Running, error) {
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() == "git" && s.cfg.SSHClient != nil && bytes.Equal(key.Marshal(), s.cfg.SSHClient.Marshal()) {
				return &ssh.Permissions{}, nil
			}
			return nil, errors.New("sourcestub: unknown key")
		},
	}
	cfg.AddHostKey(s.hostKey)
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serveSSH(c, cfg)
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return &Running{Addr: ln.Addr().String(), Port: port, close: ln.Close, hosts: []string{net.JoinHostPort(SSHHost, port)}}, nil
}

func (s *Server) serveSSH(c net.Conn, cfg *ssh.ServerConfig) {
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "sessions only")
			continue
		}
		ch, in, err := nc.Accept()
		if err != nil {
			return
		}
		go s.session(ch, in)
	}
}

// session answers env GIT_PROTOCOL=version=2 and exec git-upload-pack '<path>'.
func (s *Server) session(ch ssh.Channel, in <-chan *ssh.Request) {
	defer func() { _ = ch.Close() }()
	v2 := false
	for req := range in {
		switch req.Type {
		case "env":
			var kv struct{ Name, Value string }
			_ = ssh.Unmarshal(req.Payload, &kv)
			v2 = v2 || kv.Name == "GIT_PROTOCOL" && kv.Value == "version=2"
			_ = req.Reply(true, nil)
		case "exec":
			var cmd struct{ Command string }
			_ = ssh.Unmarshal(req.Payload, &cmd)
			_ = req.Reply(true, nil)
			s.mu.Lock()
			s.sshN++
			s.mu.Unlock()
			path, ok := strings.CutPrefix(cmd.Command, "git-upload-pack '")
			path = strings.TrimSuffix(path, "'")
			repo := s.git.Repo(path)
			status := 0
			switch {
			case !ok || repo == nil:
				_, _ = fmt.Fprintf(ch.Stderr(), "fatal: '%s' does not appear to be a git repository\n", path)
				status = 128
			case !v2:
				_, _ = io.WriteString(ch.Stderr(), "fatal: this stub speaks protocol version 2 only\n")
				status = 128
			default:
				gitstub.Advertise(ch)
				if err := repo.Serve(ch, ch); err != nil {
					status = 1
				}
			}
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(status)}))
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := stubkit.HostName(r.Host)
	cw, done := s.counter.Record(w, r, host)
	defer done()
	switch host {
	case GoogleTokenHost:
		s.serveToken(cw, r)
	case GoogleStorageHost:
		s.serveGCS(cw, r)
	default:
		s.serveSources(cw, r)
	}
}

func (s *Server) serveSources(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	area, key, _ := strings.Cut(p, "/")
	switch area {
	case "public":
	case "private":
		if !s.signed(r) {
			http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
			return
		}
	case "basic":
		if u, pw, ok := r.BasicAuth(); !ok || u != s.cfg.BasicUser || pw != s.cfg.BasicPassword {
			w.Header().Set("WWW-Authenticate", `Basic realm="sources"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	case "hg":
		s.serveHg(w, key)
		return
	default:
		http.NotFound(w, r)
		return
	}
	body, typ, err := Archive(key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// signed checks an S3 request's Signature Version 4 with the AWS SDK's signer over the headers Quader signs.
func (s *Server) signed(r *http.Request) bool {
	auth := r.Header.Get("Authorization")
	date := r.Header.Get("X-Amz-Date")
	t, err := time.Parse("20060102T150405Z", date)
	if err != nil || !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential="+s.cfg.AWS.ID+"/") {
		return false
	}
	scope := strings.Split(strings.TrimPrefix(strings.SplitN(auth, ",", 2)[0], "AWS4-HMAC-SHA256 Credential="), "/")
	if len(scope) != 5 {
		return false
	}
	region := scope[2]
	u := *r.URL
	u.Scheme, u.Host = "https", r.Host
	// The request the client signed, rebuilt from what arrived to be signed again; it is never sent.
	req := &http.Request{Method: http.MethodGet, URL: &u, Host: u.Host, Header: http.Header{}}
	req.Header.Set("X-Amz-Date", date)
	req.Header.Set("X-Amz-Content-Sha256", r.Header.Get("X-Amz-Content-Sha256"))
	creds := aws.Credentials{AccessKeyID: s.cfg.AWS.ID, SecretAccessKey: s.cfg.AWS.Secret}
	if err := v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true }).SignHTTP(context.Background(), creds, req,
		r.Header.Get("X-Amz-Content-Sha256"), "s3", region, t); err != nil {
		return false
	}
	return req.Header.Get("Authorization") == auth
}

func (s *Server) serveHg(w http.ResponseWriter, key string) {
	repo, rest, _ := strings.Cut(key, "/archive/")
	rev, ok := strings.CutSuffix(rest, ".tar.gz")
	switch {
	case repo == "noarchive":
		http.Error(w, "Archive type not allowed: gz", http.StatusForbidden)
		return
	case !ok || repo == "" || rev == "":
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	top := repo + "-" + rev + "/"
	body, err := targz([]entry{
		{top + ".hg_archival.txt", "repo: 0123456789abcdef0123456789abcdef01234567\nnode: 89abcdef0123456789abcdef0123456789abcdef\nbranch: default\n"},
		{top + "main.tf", MainTF},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-gzip")
	w.Header().Set("Content-Disposition", "attachment; filename="+repo+"-"+rev+".tar.gz")
	_, _ = w.Write(body)
}

func (s *Server) serveGCS(w http.ResponseWriter, r *http.Request) {
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/storage/v1/b/")
	bucket, obj, ok2 := strings.Cut(rest, "/o/")
	name, err := url.PathUnescape(obj)
	if !ok || !ok2 || err != nil || r.URL.Query().Get("alt") != "media" {
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
		return
	}
	if bucket == "private" {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		known := s.tokens[token]
		s.mu.Unlock()
		if !known {
			http.Error(w, `{"error":{"code":403,"message":"Anonymous caller does not have storage.objects.get access"}}`, http.StatusForbidden)
			return
		}
	}
	body, typ, err := Archive(name)
	if err != nil {
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", typ)
	_, _ = w.Write(body)
}

// serveToken issues a token for a JWT of RFC 7523 that the service account signed for Google's token endpoint.
func (s *Server) serveToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.ParseForm() != nil || r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}
	parts := strings.Split(r.PostForm.Get("assertion"), ".")
	if len(parts) != 3 || s.cfg.ServiceAccount.Key == nil {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err != nil || rsa.VerifyPKCS1v15(s.cfg.ServiceAccount.Key, crypto.SHA256, sum[:], sig) != nil {
		http.Error(w, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`, http.StatusBadRequest)
		return
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Iss, Aud, Scope string
		Exp             int64
	}
	if json.Unmarshal(raw, &c) != nil || c.Iss != s.cfg.ServiceAccount.Email || c.Aud != "https://oauth2.googleapis.com/token" ||
		!strings.Contains(c.Scope, "devstorage") || c.Exp < time.Now().Unix() {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	token := "stub-token-" + strconv.Itoa(len(s.tokens)+1)
	s.tokens[token] = true
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": token, "expires_in": 3599, "token_type": "Bearer"})
}

type entry struct{ name, body string }

// Archive is the module archive of a key by its suffix, and its content type.
func Archive(key string) ([]byte, string, error) {
	files := []entry{{"main.tf", MainTF}, {"README.md", "# net\n"}}
	switch {
	case strings.HasSuffix(key, ".tar.gz"), strings.HasSuffix(key, ".tgz"):
		b, err := targz(files)
		return b, "application/x-gzip", err
	case strings.HasSuffix(key, ".tar.xz"):
		t, err := tarOf(files)
		if err != nil {
			return nil, "", err
		}
		var buf bytes.Buffer
		zw, err := xz.NewWriter(&buf)
		if err != nil {
			return nil, "", err
		}
		_, _ = zw.Write(t)
		err = zw.Close()
		return buf.Bytes(), "application/x-xz", err
	case strings.HasSuffix(key, ".zip"):
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for _, f := range files {
			w, err := zw.Create(f.name)
			if err != nil {
				return nil, "", err
			}
			_, _ = io.WriteString(w, f.body)
		}
		err := zw.Close()
		return buf.Bytes(), "application/zip", err
	}
	return nil, "", errors.New("no archive")
}

func tarOf(files []entry) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg, ModTime: time.Unix(1700000000, 0)}); err != nil {
			return nil, err
		}
		_, _ = io.WriteString(tw, f.body)
	}
	err := tw.Close()
	return buf.Bytes(), err
}

func targz(files []entry) ([]byte, error) {
	t, err := tarOf(files)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(t)
	err = zw.Close()
	return buf.Bytes(), err
}
