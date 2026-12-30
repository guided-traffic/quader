package ollamastub

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The kinds a request is counted as (stubkit.Entry.Kind).
const (
	KindManifest = "manifest"
	KindBlob     = "blob"
	KindToken    = "token" //nolint:gosec // the name of a route, not a credential
	KindStorage  = "storage"
	KindResolve  = "resolve"
	KindRedirect = "redirect"
	KindCDN      = "cdn"
	KindConnect  = "connect"
	KindOther    = "other"
)

// The Hub's answers of 2026-12-12 ([V-live]).
const (
	// MsgHubLogin is the 401 of an unknown or private repository to an anonymous request.
	MsgHubLogin = "Invalid username or password."
	// MsgHubQuant is the 400 of a tag that names no quantisation of the repository.
	MsgHubQuant = `The specified tag is not a valid quantization scheme. Please use another tag or "latest"`
)

// LinkLife is how long a link to the object store lives, as registry.ollama.ai's R2 links do (X-Amz-Expires=86400).
const LinkLife = 24 * time.Hour

const controlPrefix = "/-/stub/"

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	host := stubkit.HostName(r.Host)
	var kind string
	var serve func(http.ResponseWriter, *http.Request)
	switch host {
	case s.cfg.R2Host:
		kind, serve = KindStorage, s.serveStorage
	case s.cfg.CDNHost:
		kind, serve = KindCDN, s.serveCDN
	case s.cfg.HFCoHost:
		kind, serve = KindRedirect, s.serveHFCo
	case s.cfg.AuthHost:
		kind, serve = KindOther, notFound
		if r.URL.Path == "/v2/token" {
			kind, serve = KindToken, s.serveToken
		}
	case s.cfg.HubHost:
		kind, serve = s.hubRoute(r)
	default:
		kind, serve = s.registryRoute(r)
	}
	cw, done := s.counter.Record(w, relabel(r), kind)
	defer done()
	s.cfg.Logger.Info("request", "method", r.Method, "host", r.Host, "path", r.URL.EscapedPath(), "query", r.URL.RawQuery, "kind", kind)
	if s.Mode().Down {
		writeRegistryError(cw, http.StatusServiceUnavailable, "UNAVAILABLE", "the test upstream is down")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		cw.Header().Set("Allow", "GET, HEAD")
		writeRegistryError(cw, http.StatusMethodNotAllowed, "UNSUPPORTED", "the test upstream serves reads only")
		return
	}
	serve(cw, r)
}

// target is what a path below /v2/ names: the name, "manifests" or "blobs", and the reference.
func target(p string) (name, what, ref string, ok bool) {
	rest, found := strings.CutPrefix(p, "/v2/")
	if !found {
		return "", "", "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 4 || parts[0] == "" || parts[1] == "" || parts[3] == "" || (parts[2] != "manifests" && parts[2] != "blobs") {
		return "", "", "", false
	}
	return parts[0] + "/" + parts[1], parts[2], parts[3], true
}

func (s *Server) registryRoute(r *http.Request) (string, func(http.ResponseWriter, *http.Request)) {
	if r.URL.Path == "/v2/token" {
		return KindToken, s.serveToken
	}
	name, what, ref, ok := target(r.URL.Path)
	if !ok {
		return KindOther, notFound
	}
	kind := KindManifest
	if what == "blobs" {
		kind = KindBlob
	}
	return kind, func(w http.ResponseWriter, r *http.Request) {
		if s.challenged(r, kind) {
			s.challenge(w, r)
			return
		}
		m := s.lookup(name, false)
		if kind == KindManifest {
			s.serveRegistryManifest(w, r, m, ref)
		} else {
			s.serveRegistryBlob(w, r, m, ref)
		}
	}
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "404 page not found", http.StatusNotFound)
}

func (s *Server) serveRegistryManifest(w http.ResponseWriter, r *http.Request, m *model, ref string) {
	mf := s.manifestOf(m, ref)
	if mf == nil {
		writeRegistryError(w, http.StatusNotFound, "MANIFEST_UNKNOWN", "manifest unknown")
		return
	}
	h := w.Header()
	h.Set("Content-Type", s.typeOf(m, mf))
	h.Set("Content-Length", strconv.Itoa(len(mf.Body)))
	h.Set("Vary", "Accept, User-Agent")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(mf.Body)
	}
}

// typeOf is the type a manifest is served as: its own, or a list's while Mode.Mislabel names the model.
func (s *Server) typeOf(m *model, mf *Manifest) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.mode.Mislabel, func(n string) bool { return strings.EqualFold(n, m.name) }) {
		return MediaList
	}
	return mf.MediaType
}

func (s *Server) manifestOf(m *model, ref string) *Manifest {
	if m == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := m.tag(ref)
	if !ok {
		return nil
	}
	return m.manifests[d]
}

// has reports whether a model holds a blob.
func (s *Server) has(m *model, digest string) bool {
	if m == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := m.blobs[digest]
	return ok
}

func (s *Server) serveRegistryBlob(w http.ResponseWriter, r *http.Request, m *model, digest string) {
	if !s.has(m, digest) {
		writeRegistryError(w, http.StatusNotFound, "BLOB_UNKNOWN", "blob unknown to registry")
		return
	}
	body, _ := s.body(digest)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	if r.Method == http.MethodHead {
		h.Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		return
	}
	h.Set("Location", s.storageURL(r.Host, digest))
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusTemporaryRedirect)
}

const amzDate = "20060102T150405Z"

// storageURL is the presigned link of a blob in the object store, in the form of registry.ollama.ai's R2 links.
func (s *Server) storageURL(requestHost, digest string) string {
	hexd := strings.TrimPrefix(digest, "sha256:")
	p := "/ollama/docker/registry/v2/blobs/sha256/" + hexd[:2] + "/" + hexd + "/data"
	date := s.cfg.Now().UTC().Format(amzDate)
	return "https://" + withPort(s.cfg.R2Host, requestHost) + p + "?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Credential=ollamastub%2F" +
		date[:8] + "%2Fauto%2Fs3%2Faws4_request&X-Amz-Date=" + date + "&X-Amz-Expires=" + strconv.Itoa(int(LinkLife/time.Second)) +
		"&X-Amz-SignedHeaders=host&X-Amz-Signature=" + linkSignature("r2", p, date)
}

func linkSignature(kind, p, stamp string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "ollamastub %s\n%s\n%s", kind, p, stamp))
	return hex.EncodeToString(sum[:])
}

// writeXML is the object store's error shape.
func writeXML(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, msg)
}

// noSecondAuth refuses a request to the object store or the CDN that carries Authorization, as an object store refuses a second way of
// authentication beside the signed link: a credential that reached it fails the fill instead of passing unseen (R-REPO-039).
func noSecondAuth(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Authorization") == "" {
		return false
	}
	writeXML(w, http.StatusBadRequest, "InvalidArgument", "Only one auth mechanism allowed; the signed link or the Authorization header")
	return true
}

func (s *Server) serveStorage(w http.ResponseWriter, r *http.Request) {
	if noSecondAuth(w, r) {
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/ollama/docker/registry/v2/blobs/sha256/"), "/")
	if len(parts) != 3 || parts[2] != "data" || !strings.HasPrefix(parts[1], parts[0]) {
		writeXML(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
		return
	}
	q := r.URL.Query()
	date := q.Get("X-Amz-Date")
	signed, err := time.Parse(amzDate, date)
	if err != nil || subtle.ConstantTimeCompare([]byte(q.Get("X-Amz-Signature")), []byte(linkSignature("r2", r.URL.Path, date))) != 1 {
		writeXML(w, http.StatusForbidden, "SignatureDoesNotMatch", "The request signature we calculated does not match the signature you provided.")
		return
	}
	if s.cfg.Now().After(signed.Add(LinkLife)) {
		writeXML(w, http.StatusForbidden, "AccessDenied", "Request has expired")
		return
	}
	s.serveBytes(w, r, "sha256:"+parts[1])
}

// serveBytes answers a blob's bytes with Range honoured.
func (s *Server) serveBytes(w http.ResponseWriter, r *http.Request, digest string) {
	body, ok := s.body(digest)
	if !ok {
		writeXML(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// serveHFCo redirects every request of hf.co to the Hub, as hf.co answers.
func (s *Server) serveHFCo(w http.ResponseWriter, r *http.Request) {
	u := url.URL{Scheme: "https", Host: withPort(s.cfg.HubHost, r.Host), Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery}
	w.Header().Set("Content-Type", "text/html")
	w.Header().Set("Location", u.String())
	w.WriteHeader(http.StatusTemporaryRedirect)
}

func (s *Server) hubRoute(r *http.Request) (string, func(http.ResponseWriter, *http.Request)) {
	if name, what, ref, ok := target(r.URL.Path); ok {
		if what == "manifests" {
			return KindManifest, func(w http.ResponseWriter, r *http.Request) { s.serveHubManifest(w, r, name, ref) }
		}
		return KindBlob, func(w http.ResponseWriter, r *http.Request) { s.serveHubBlob(w, r, name, ref) }
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(parts) == 5 && parts[2] == "resolve" {
		return KindResolve, func(w http.ResponseWriter, r *http.Request) {
			s.serveResolve(w, r, parts[0]+"/"+parts[1], parts[3], parts[4])
		}
	}
	return KindOther, notFound
}

// hubModel finds a Hub repository; for a name in another case than the canonical one it redirects to the canonical path and reports
// nil, and for an unknown or private one it answers the Hub's 401.
func (s *Server) hubModel(w http.ResponseWriter, r *http.Request, name string) *model {
	m := s.lookup(name, true)
	if m == nil || m.private {
		w.Header().Set("WWW-Authenticate", `Bearer realm="Authentication required", charset="UTF-8"`)
		writeHubError(w, http.StatusUnauthorized, MsgHubLogin)
		return nil
	}
	if name != m.name {
		w.Header().Set("Location", strings.Replace(r.URL.EscapedPath(), "/"+name+"/", "/"+m.name+"/", 1))
		w.WriteHeader(http.StatusTemporaryRedirect)
		return nil
	}
	return m
}

func (s *Server) serveHubManifest(w http.ResponseWriter, r *http.Request, name, quant string) {
	m := s.hubModel(w, r, name)
	if m == nil {
		return
	}
	mf := s.manifestOf(m, quant)
	if mf == nil {
		writeHubError(w, http.StatusBadRequest, MsgHubQuant)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(mf.Body)))
	h.Set("Vary", "Origin,User-Agent")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(mf.Body)
	}
}

func (s *Server) serveHubBlob(w http.ResponseWriter, r *http.Request, name, digest string) {
	m := s.hubModel(w, r, name)
	if m == nil {
		return
	}
	s.mu.Lock()
	b := m.blobs[digest]
	s.mu.Unlock()
	switch {
	case b == nil:
		writeHubError(w, http.StatusNotFound, "Blob not found")
	case b.file != "":
		w.Header().Set("Location", "/"+m.name+"/resolve/main/"+b.file)
		w.WriteHeader(http.StatusTemporaryRedirect)
	default:
		body, _ := s.body(digest)
		h := w.Header()
		h.Set("Content-Type", "application/octet-stream; charset=utf-8")
		h.Set("Content-Length", strconv.Itoa(len(body)))
		h.Set("Location", "?__sign="+linkSignature("sign", r.URL.Path, "")[:32])
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(body) //nolint:gosec // G705: a blob of the generated corpus, served as application/octet-stream
		}
	}
}

// serveResolve redirects a GGUF of a Hub repository to the CDN.
func (s *Server) serveResolve(w http.ResponseWriter, r *http.Request, name, rev, file string) {
	m := s.hubModel(w, r, name)
	if m == nil {
		return
	}
	digest := ""
	s.mu.Lock()
	for d, b := range m.blobs {
		if b.file == file {
			digest = d
		}
	}
	s.mu.Unlock()
	if digest == "" || rev != "main" {
		writeHubError(w, http.StatusNotFound, "Entry not found")
		return
	}
	p := "/repos/" + strings.ToLower(strings.ReplaceAll(m.name, "/", "--")) + "/" + strings.TrimPrefix(digest, "sha256:")
	exp := strconv.FormatInt(s.cfg.Now().Add(time.Hour).Unix(), 10)
	w.Header().Set("Location", "https://"+withPort(s.cfg.CDNHost, r.Host)+p+"?Expires="+exp+"&Signature="+linkSignature("cdn", p, exp)[:32])
	w.WriteHeader(http.StatusFound)
}

func (s *Server) serveCDN(w http.ResponseWriter, r *http.Request) {
	if noSecondAuth(w, r) {
		return
	}
	q := r.URL.Query()
	exp, err := strconv.ParseInt(q.Get("Expires"), 10, 64)
	if err != nil || subtle.ConstantTimeCompare([]byte(q.Get("Signature")), []byte(linkSignature("cdn", r.URL.Path, q.Get("Expires"))[:32])) != 1 {
		writeXML(w, http.StatusForbidden, "AccessDenied", "The signature of the link does not match.")
		return
	}
	if s.cfg.Now().Unix() > exp {
		writeXML(w, http.StatusForbidden, "AccessDenied", "Request has expired")
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/repos/"), "/")
	if len(parts) != 2 {
		writeXML(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
		return
	}
	s.serveBytes(w, r, "sha256:"+parts[1])
}

func writeJSON(w http.ResponseWriter, status int, contentType string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// writeRegistryError is the registry's error shape, as registry.ollama.ai answers it.
func writeRegistryError(w http.ResponseWriter, status int, code, msg string) {
	type entry struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	writeJSON(w, status, "application/json", map[string][]entry{"errors": {{Code: code, Message: msg}}})
}

// writeHubError is the Hub's error shape.
func writeHubError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, "application/json; charset=utf-8", map[string]string{"error": msg})
}

// withPort is host with the port of the Host header the request came with, if it had one.
func withPort(host, requestHost string) string {
	if _, port, err := net.SplitHostPort(requestHost); err == nil && port != "" {
		return net.JoinHostPort(host, port)
	}
	return host
}
