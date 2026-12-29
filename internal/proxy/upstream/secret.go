package upstream

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// RefreshInterval is how long a resolved secretRef is used before the file is read
// again, so that a changed file takes effect within it (R-REPO-033 names 60 s as the
// bound; Q-REPO-89). A reference that failed is tried again after RetryInterval.
const (
	RefreshInterval = 10 * time.Second
	RetryInterval   = time.Second

	// maxSecretBytes bounds a file: the value limit of the document, 8 KiB, and a
	// line break.
	maxSecretBytes = repository.MaxSecretFileBytes
)

// errNotConfigured is why a file reference cannot be resolved without a directory.
var errNotConfigured = errors.New("config_as_code.secrets_dir is not set")

// resolver reads what a reference points at.
type resolver struct {
	dir      string
	readFile func(string) ([]byte, error)
}

// resolve reads a reference. The rules of R-OPS-029 are checked again here, so a
// row that was written around the API cannot route a quader file to an upstream.
func (r resolver) resolve(ref repository.SecretRef) (observability.Secret, error) {
	if why := ref.Valid(); why != "" {
		return "", errors.New("the reference is invalid: " + why)
	}
	if r.dir == "" {
		return "", errNotConfigured
	}
	b, err := r.readFile(filepath.Join(r.dir, filepath.FromSlash(ref.File)))
	if err != nil {
		return "", fmt.Errorf("the file %s cannot be read: %w", ref.File, err)
	}
	if len(b) >= maxSecretBytes {
		return "", fmt.Errorf("the file %s is larger than 8 KiB", ref.File)
	}
	val := strings.TrimRight(string(b), "\r\n")
	switch {
	case val == "":
		return "", errors.New("the value is empty")
	case strings.ContainsAny(val, "\r\n\x00"):
		return "", errors.New("the value holds a line break or NUL")
	}
	return observability.Secret(val), nil
}

// secretValue is one secret of a client: fixed, for a sealed value or an inline
// one, or a value read from somewhere (a reference, a declared account's file)
// that is read again after RefreshInterval, and after RetryInterval once it failed.
type secretValue struct {
	read func() (observability.Secret, error) // nil for a fixed value
	now  func() time.Time
	// ref is the reference the value is read from, nil for any other secret: its folder binds the value to a domain (Q-REPO-493).
	ref *repository.SecretRef
	// seen takes every value read from a declared account's file, outside the lock (the audit trail's ledger, Q-REPO-495); nil for
	// any other secret.
	seen func(observability.Secret)

	mu  sync.Mutex
	val observability.Secret
	err error
	at  time.Time
}

func newFixedSecret(v observability.Secret) *secretValue { return &secretValue{val: v} }

func newRefSecret(ref repository.SecretRef, res resolver, now func() time.Time) *secretValue {
	s := newReadSecret(func() (observability.Secret, error) { return res.resolve(ref) }, now)
	s.ref = &ref
	return s
}

// binding is the CredentialPolicy.Bound of a credential: nil unless its password is read from a reference, whose folder binds it
// to a domain (Q-REPO-493) and which travels over https only, http to a loopback address aside (Q-REPO-810). Any other hop is a 502
// upstream_secret_unavailable that names the host; the domain and the reference are for the log.
func (c *credential) binding(repo string) func(u *url.URL) error {
	if c == nil {
		return nil
	}
	var refs []repository.SecretRef
	if c.mode != repository.AuthNone && c.secret != nil && c.secret.ref != nil {
		refs = append(refs, *c.secret.ref)
	}
	// A sensitive header read from a reference is bound the same way (R-REPO-036): it goes where the credential goes.
	for _, h := range c.custom {
		if h.secret != nil && h.secret.ref != nil {
			refs = append(refs, *h.secret.ref)
		}
	}
	if len(refs) == 0 {
		return nil
	}
	return func(u *url.URL) error {
		if !repository.Confidential(u) {
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable,
				"The upstream credential of the repository "+repo+" is a mounted secret, which is sent over https only, and the host "+
					u.Hostname()+" was to be reached over plain http, so Quader did not send the request there.",
				errs.WithCause(fmt.Errorf("the reference %s is not sent in clear text", refs[0].File)))
		}
		for _, ref := range refs {
			if ref.BindsHost(u.Hostname()) {
				continue
			}
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable,
				"The upstream credential of the repository "+repo+" is bound to a domain the host "+u.Hostname()+
					" is not in, so Quader did not send the request there.",
				errs.WithCause(fmt.Errorf("the reference %s goes only to %s and the hosts below it", ref.File, ref.Domain())))
		}
		return nil
	}
}

// newFileSecret is a file of an account the configuration declares (R-REPO-077): an absolute path of the configuration, outside
// config_as_code.secrets_dir, which no secretRef can name. seen, when set, takes the value of every read that succeeds, this first one
// included (Q-REPO-495).
func newFileSecret(read func(string) ([]byte, error), path string, username bool, now func() time.Time, seen func(observability.Secret)) *secretValue {
	s := newReadSecret(func() (observability.Secret, error) { return repository.AccountFileValue(read, path, username) }, now)
	s.seen = seen
	if s.err == nil && seen != nil {
		seen(s.val)
	}
	return s
}

func newReadSecret(read func() (observability.Secret, error), now func() time.Time) *secretValue {
	s := &secretValue{read: read, now: now}
	s.val, s.err = read()
	s.at = now()
	return s
}

// get returns the current value, reading it again when it is due.
func (s *secretValue) get() (observability.Secret, error) {
	if s.read == nil {
		return s.val, nil
	}
	s.mu.Lock()
	age := s.now().Sub(s.at)
	read := (s.err == nil && age >= RefreshInterval) || (s.err != nil && age >= RetryInterval)
	if read {
		s.val, s.err = s.read()
		s.at = s.now()
	}
	val, err := s.val, s.err
	s.mu.Unlock()
	if read && err == nil && s.seen != nil {
		s.seen(val)
	}
	return val, err
}

// credential is the authentication of a client: how the password goes into the
// Authorization header (R-REPO-033). It is the only place that builds the header;
// the hop policy decides who receives it.
type credential struct {
	mode     string
	username string
	// user is the username read from a file of a declared account (R-REPO-077); nil takes username.
	user   *secretValue
	secret *secretValue // nil when no password is configured
	// custom are the custom headers of the repository (R-REPO-036), which go where the credential goes.
	custom []customHeader
}

// customHeader is one custom header: a fixed value, or a sensitive one read from its secret.
type customHeader struct {
	name   string
	value  string
	secret *secretValue // nil for a header that is not sensitive
}

// check reports why the credential cannot be used now: the failure of
// upstream_secret_unavailable, without the cause in the client-facing text.
func (c *credential) check(repo string) error {
	if c == nil {
		return nil
	}
	vals := []*secretValue{c.user, c.secret}
	for _, h := range c.custom {
		vals = append(vals, h.secret)
	}
	for _, v := range vals {
		if v == nil {
			continue
		}
		if _, err := v.get(); err != nil {
			return secretUnavailable(repo, err)
		}
	}
	return nil
}

// headers returns the custom headers and the Authorization header of the current secret, none for authMode none; nothing while a
// secret cannot be resolved (check has failed the request before it gets here).
func (c *credential) headers() http.Header {
	if c == nil {
		return nil
	}
	h := http.Header{}
	for _, ch := range c.custom {
		v := ch.value
		if ch.secret != nil {
			s, err := ch.secret.get()
			if err != nil {
				return nil
			}
			v = s.Reveal()
		}
		h.Add(ch.name, v)
	}
	if c.mode == repository.AuthNone {
		if len(h) == 0 {
			return nil
		}
		return h
	}
	var pw string
	if c.secret != nil {
		v, err := c.secret.get()
		if err != nil {
			return nil
		}
		pw = v.Reveal()
	}
	username := c.username
	if c.user != nil {
		v, err := c.user.get()
		if err != nil {
			return nil
		}
		username = v.Reveal()
	}
	switch c.mode {
	case repository.AuthBasic:
		h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(username+":"+pw)))
	case repository.AuthBearer:
		h.Set("Authorization", "Bearer "+pw)
	}
	return h
}

// fingerprint is a digest of the credential in effect now: it changes when the secret behind a reference is rotated, which
// moves no configuration version. The zero value is no credential. A token that was obtained under one credential is not
// reused under another (R-REPO-033).
func (c *credential) fingerprint() [32]byte {
	h := c.headers()
	if len(h) == 0 {
		return [32]byte{}
	}
	return sha256.Sum256([]byte(h.Get("Authorization")))
}

// secretUnavailable is the 502 of a secret that cannot be unsealed or resolved
// (R-REPO-033). The cause is for the log; the client-facing text names the
// repository and nothing about the secret.
func secretUnavailable(repo string, cause error) *errs.Error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable,
		"The upstream credential of the repository "+repo+" cannot be unsealed or resolved on this replica.",
		errs.WithCause(cause))
}

// versionNotStored is the 503 of a repository that is held in another configuration version than the stored one, or that is not stored any
// more (Q-REPO-8400): the request sent again reads the repository again.
func versionNotStored(repo string) *errs.Error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable,
		"The configuration of the repository "+repo+" changed while the request ran; send the request again.",
		errs.WithRetryAfter(time.Second), errs.WithCause(ErrVersionNotStored))
}
