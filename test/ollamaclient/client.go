// Package ollamaclient is a client of Ollama's request sequences for the integration areas of the Ollama format (formats/ollama.md), as
// Ollama's server sends them at the commit the spec names: makeRequestWithRetry and getAuthorizationToken of server/images.go and
// server/auth.go, auth.Sign, the GGUF download of server/download.go, the resolve of transfer/download.go and the GGUF upload of
// server/upload.go. It speaks plain HTTP to one address whatever host a URL names, so the hosts of the model names and of every Location
// Quader answers are the bound hosts themselves.
package ollamaclient

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/md5" //nolint:gosec // Ollama's etag of a push, not a security check
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// MediaManifest and the layer types are the ones Ollama writes (manifest/).
const (
	MediaManifest = "application/vnd.docker.distribution.manifest.v2+json"
	MediaList     = "application/vnd.ollama.manifest.list.v2+json"
	MediaConfig   = "application/vnd.docker.container.image.v1+json"
	MediaGGUF     = "application/vnd.ollama.image.model"
	MediaTemplate = "application/vnd.ollama.image.template"
	MediaParams   = "application/vnd.ollama.image.params"
)

// Answer is one response, its body read.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte
}

// Client is one Ollama server as one test sees it: its key, the registry token it holds, and what it sent. t is the test a failure
// is reported against; a subtest takes its own view with For.
type Client struct {
	t *testing.T
	*server
}

// server is what every view of a Client shares.
type server struct {
	hc  *http.Client
	key ssh.Signer
	// Token is the registry token the server holds; Tokens counts the token requests it sent.
	Token  string
	Tokens int
}

// For is the same server seen from the subtest t: a failure is reported against t and stops t's goroutine (Q-ARCH-1327). The token
// and the count of token requests are shared.
func (o *Client) For(t *testing.T) *Client {
	if o == nil {
		return nil
	}
	return &Client{t: t, server: o.server}
}

// New is an Ollama server with the key that sends every request to addr, in plain HTTP whatever the scheme of its URL: a URL on
// https names the host a TLS terminator in front of addr would answer for (a Bastion's base URL), and Ollama signs it as it is.
func New(t *testing.T, addr string, key ssh.Signer) *Client {
	d := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return d.DialContext(ctx, network, addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	hc := &http.Client{
		Transport: plain{tr}, Timeout: 30 * time.Second,
		// Ollama follows a same-origin redirect of a blob's discovery; Quader answers none, and a redirect is an answer to look at.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Client{t: t, server: &server{key: key, hc: hc}}
}

// plain sends a request of either scheme in plain HTTP, with the URL's host as its Host; one on https carries X-Forwarded-Proto and
// X-Forwarded-Host, as the TLS terminator in front of addr would send them.
type plain struct{ rt http.RoundTripper }

func (p plain) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" {
		return p.rt.RoundTrip(r)
	}
	c := r.Clone(r.Context())
	c.URL.Scheme = "http"
	c.Header.Set("X-Forwarded-Proto", "https")
	c.Header.Set("X-Forwarded-Host", r.URL.Host)
	return p.rt.RoundTrip(c)
}

// Send is one request: with the registry token as Bearer when bearer is set, as makeRequest adds it; the body is read whole.
func (o *Client) Send(method, rawURL string, body io.Reader, length int64, hdr http.Header, bearer bool) Answer {
	o.t.Helper()
	r, err := http.NewRequestWithContext(o.t.Context(), method, rawURL, body)
	if err != nil {
		o.t.Fatal(err)
	}
	for k, vs := range hdr {
		r.Header[k] = vs
	}
	if length >= 0 && body != nil {
		r.ContentLength = length
	}
	r.Header.Set("User-Agent", "ollama/0.40.22 (amd64 linux) Go/go1.26.0")
	if bearer && o.Token != "" {
		r.Header.Set("Authorization", "Bearer "+o.Token)
	}
	resp, err := o.hc.Do(r)
	if err != nil {
		o.t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		o.t.Fatalf("%s %s: the body: %v", method, rawURL, err)
	}
	return Answer{Status: resp.StatusCode, Header: resp.Header, Body: b}
}

// Call is makeRequestWithRetry: the request with the token Ollama holds, and on a 401 the token the challenge names, then the request
// once more. A token request that fails ends the call with its answer, which Ollama prints.
func (o *Client) Call(method, rawURL string, body []byte, hdr http.Header) Answer {
	o.t.Helper()
	var a Answer
	for range 2 {
		a = o.Send(method, rawURL, bytes.NewReader(body), int64(len(body)), hdr, true)
		if a.Status != http.StatusUnauthorized {
			return a
		}
		u, _ := url.Parse(rawURL)
		ta, ok := o.Authorize(a.Header.Get("WWW-Authenticate"), u.Host)
		if !ok {
			return ta
		}
	}
	return a
}

var challengeParam = regexp.MustCompile(`(\w+)="([^"]*)"`)

// Authorize is getAuthorizationToken: the realm of a Bearer challenge on the request's own host (Ollama refuses another), the query
// service, each entry of the scope, ts and nonce sorted, signed with the server's key over "GET,<url>,<base64(hex(sha256("")))>" and sent as
// "Authorization: <key blob>:<signature>"; the answer's token is the one the next requests send.
func (o *Client) Authorize(challenge, host string) (Answer, bool) {
	o.t.Helper()
	params := map[string]string{}
	for _, m := range challengeParam.FindAllStringSubmatch(challenge, -1) {
		params[m[1]] = m[2]
	}
	realm, err := url.Parse(params["realm"])
	if err != nil || realm.Host != host {
		o.t.Fatalf("the challenge %q names a realm on another host than %s, which Ollama refuses", challenge, host)
	}
	q := realm.Query()
	q.Add("service", params["service"])
	for s := range strings.SplitSeq(params["scope"], " ") { // each entry on its own, as Ollama asks for a mount's two (server/auth.go)
		q.Add("scope", s)
	}
	q.Add("ts", strconv.FormatInt(time.Now().Unix(), 10))
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	q.Add("nonce", base64.RawURLEncoding.EncodeToString(nonce))
	realm.RawQuery = q.Encode()
	empty := sha256.Sum256(nil)
	signed := fmt.Sprintf("%s,%s,%s", http.MethodGet, realm.String(), base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(empty[:]))))
	sig, err := o.key.Sign(rand.Reader, []byte(signed))
	if err != nil {
		o.t.Fatal(err)
	}
	blob := bytes.Fields(ssh.MarshalAuthorizedKey(o.key.PublicKey()))[1]
	o.Tokens++
	a := o.Send(http.MethodGet, realm.String(), nil, 0, http.Header{"Authorization": {string(blob) + ":" + base64.StdEncoding.EncodeToString(sig.Blob)}}, false)
	if a.Status != http.StatusOK {
		return a, false
	}
	var tok struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(a.Body, &tok); err != nil || tok.Token == "" {
		o.t.Fatalf("the token answer %q: %v", a.Body, err)
	}
	o.Token = tok.Token
	return a, true
}

// Manifest is pullModelManifest: GET of the tag with Ollama's Accept.
func (o *Client) Manifest(base, name, tag string) Answer {
	o.t.Helper()
	return o.Call(http.MethodGet, base+"/v2/"+name+"/manifests/"+tag, nil, http.Header{"Accept": {MediaList + ", " + MediaManifest}})
}

// Discover is the HEAD and the discovery GET of server/download.go: the blob's size, and the Location of the GET's answer, which must be a
// 200 or a 307; the body is not read by Ollama.
func (o *Client) Discover(base, name, digest string) (size int64, location string) {
	o.t.Helper()
	u := base + "/v2/" + name + "/blobs/" + digest
	head := o.Call(http.MethodHead, u, nil, nil)
	if head.Status != http.StatusOK {
		o.t.Fatalf("HEAD %s: %d", u, head.Status)
	}
	size, _ = strconv.ParseInt(head.Header.Get("Content-Length"), 10, 64)
	get := o.Call(http.MethodGet, u, nil, nil)
	location = get.Header.Get("Location")
	if (get.Status != http.StatusOK && get.Status != http.StatusTemporaryRedirect) || location == "" {
		o.t.Fatalf("the discovery GET %s: %d Location %q %s", u, get.Status, location, get.Body)
	}
	return size, location
}

// Parts reads a blob of the size from the Location in n ranges, without Authorization as downloadChunk sends them, and writes each
// part's body whatever its status, as Ollama does; it returns the file and the parts' statuses.
func (o *Client) Parts(location string, size int64, n int) ([]byte, []int) {
	o.t.Helper()
	var file []byte
	var codes []int
	step := (size + int64(n) - 1) / int64(n)
	for start := int64(0); start < size; start += step {
		end := min(start+step, size) - 1
		a := o.Send(http.MethodGet, location, nil, 0, http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", start, end)}}, false)
		file = append(file, a.Body...)
		codes = append(codes, a.Status)
	}
	return file, codes
}

// PullBlob is the GGUF download: the discovery, then three parts from its Location; the file's digest is checked at the end.
func (o *Client) PullBlob(base, name, digest string) []byte {
	o.t.Helper()
	size, loc := o.Discover(base, name, digest)
	file, codes := o.Parts(loc, size, 3)
	if Sha(file) != digest {
		o.t.Fatalf("the file of %s read from %s (parts %v) has the digest %s", digest, loc, codes, Sha(file))
	}
	return file
}

// PushBlob is uploadBlob of the GGUF path: a HEAD, the POST that opens a session, PATCHes of at most part bytes with Content-Range
// "<start>-<end>" to the location each answer names, and a PUT ?digest=&etag= without a body. It returns the answer that ended it: the
// HEAD's 200, the PUT's 201, or the first refusal.
func (o *Client) PushBlob(base, name string, data []byte, part int) Answer {
	o.t.Helper()
	digest := Sha(data)
	if a := o.Call(http.MethodHead, base+"/v2/"+name+"/blobs/"+digest, nil, nil); a.Status == http.StatusOK {
		return a
	}
	a := o.Call(http.MethodPost, base+"/v2/"+name+"/blobs/uploads/", nil, nil)
	if a.Status != http.StatusAccepted {
		return a
	}
	next := UploadLocation(a)
	sum := md5.New() //nolint:gosec // Ollama's etag
	parts := 0
	for off := 0; off < len(data); off += part {
		chunk := data[off:min(off+part, len(data))]
		sum.Write(chunk)
		parts++
		a = o.Call(http.MethodPatch, next, chunk, http.Header{
			"Content-Type": {"application/octet-stream"}, "X-Redirect-Uploads": {"1"},
			"Content-Range": {fmt.Sprintf("%d-%d", off, off+len(chunk)-1)},
		})
		if a.Status != http.StatusAccepted {
			return a
		}
		next = UploadLocation(a)
	}
	u, err := url.Parse(next)
	if err != nil {
		o.t.Fatal(err)
	}
	q := u.Query()
	q.Add("digest", digest)
	q.Add("etag", fmt.Sprintf("%x-%d", sum.Sum(nil), parts))
	u.RawQuery = q.Encode()
	return o.Call(http.MethodPut, u.String(), nil, http.Header{"Content-Type": {"application/octet-stream"}})
}

// UploadLocation is the session's URL an answer names: Docker-Upload-Location, else Location.
func UploadLocation(a Answer) string {
	if l := a.Header.Get("Docker-Upload-Location"); l != "" {
		return l
	}
	return a.Header.Get("Location")
}

// Layer is a config or a layer of a model.
type Layer struct {
	MediaType string
	Data      []byte
}

// Model is a model's blobs, config first, and its manifest.
type Model struct {
	Blobs    []Layer
	Manifest []byte
}

// NewModel is a model of a config, a GGUF of ggufSize bytes and a template, each made its own by the seed.
func NewModel(seed string, ggufSize int, template []byte) Model {
	cfg := Layer{MediaConfig, []byte(`{"model_format":"gguf","model_family":"llama","model_type":"8B","file_type":"Q4_K_M","seed":"` + seed + `"}`)}
	blobs := []Layer{cfg, {MediaGGUF, GGUF(seed, ggufSize)}, {MediaTemplate, template}}
	type desc struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Size      int    `json:"size"`
	}
	ls := make([]desc, 0, len(blobs)-1)
	for _, b := range blobs[1:] {
		ls = append(ls, desc{b.MediaType, Sha(b.Data), len(b.Data)})
	}
	m, err := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": MediaManifest,
		"config": desc{cfg.MediaType, Sha(cfg.Data), len(cfg.Data)}, "layers": ls,
	})
	if err != nil {
		panic(err)
	}
	return Model{Blobs: blobs, Manifest: m}
}

// GGUF is a GGUF file of version 3 of size bytes: no tensors, the one key general.architecture, and the seed's bytes after it.
func GGUF(seed string, size int) []byte {
	var b bytes.Buffer
	b.WriteString("GGUF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(3))
	_ = binary.Write(&b, binary.LittleEndian, uint64(0)) // tensors
	_ = binary.Write(&b, binary.LittleEndian, uint64(1)) // keys
	str := func(s string) {
		_ = binary.Write(&b, binary.LittleEndian, uint64(len(s)))
		b.WriteString(s)
	}
	str("general.architecture")
	_ = binary.Write(&b, binary.LittleEndian, uint32(8)) // a string
	str("llama")
	for b.Len() < size {
		b.WriteString(seed)
	}
	return b.Bytes()[:size]
}

// Push is `ollama push` of a model: each blob through the GGUF path in one PATCH, as Ollama sends a blob below its least part of 100 MB,
// then the manifest under the tag.
func (o *Client) Push(base, name, tag string, m Model) Answer {
	o.t.Helper()
	for _, b := range m.Blobs {
		if a := o.PushBlob(base, name, b.Data, len(b.Data)); a.Status != http.StatusCreated && a.Status != http.StatusOK {
			return a
		}
	}
	return o.Call(http.MethodPut, base+"/v2/"+name+"/manifests/"+tag, m.Manifest, http.Header{"Content-Type": {MediaManifest}})
}

// Sha is the registry's digest of bytes, "sha256:<hex>".
func Sha(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

// ServerKey is an Ollama server's key made from a phrase: `~/.ollama/id_ed25519` of a server.
func ServerKey(t *testing.T, phrase string) ssh.Signer {
	t.Helper()
	seed := sha256.Sum256([]byte(phrase))
	s, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seed[:]))
	if err != nil {
		t.Fatal(err)
	}
	return s
}
