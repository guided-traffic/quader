// Package outboundproxies is the administrator's named outbound proxies (repositories-and-proxy.md R-REPO-037): the store of the
// table outbound_proxies with its sealed passwords, the operations of the management API, and the replica's snapshot that the
// outbound factory asks per request (outbound.ProxySource). A remote repository names a proxy in its document
// (remote.outboundProxy, mode named); the default of the scope repositories serves the remote repositories in mode default, the
// default of system every other outbound client but the object store's.
package outboundproxies

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// The bounds of a definition.
const (
	// MaxBypassHosts is the most host patterns that bypass one proxy.
	MaxBypassHosts = 256
	// maxURL is the longest proxy URL.
	maxURL = 2048
	// maxUsername is the longest username.
	maxUsername = 1024
	// maxPassword is the longest password value, the bound of every secret value of a request (R-REPO-033).
	maxPassword = 8 << 10
)

// scopes returns the scopes a proxy can be the default for, in their order.
func scopes() []string { return []string{outbound.ScopeRepositories, outbound.ScopeSystem} }

var (
	nameRE        = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	bypassPattern = regexp.MustCompile(`^[a-z0-9*?.\-_:\[\]]{1,253}$`)
)

// Password is the stored form of a proxy's password: none, a sealed value, or a reference to a file under
// config_as_code.secrets_dir whose folder binds it to the proxy's host (Q-REPO-493).
type Password struct {
	Set bool
	Ref *repository.SecretRef
}

// Proxy is a stored definition as the API reads it.
type Proxy struct {
	Name     string
	URL      string
	Username string
	Password Password
	// Bypass are the host patterns whose hosts are reached without the proxy, in the order given, lower case.
	Bypass []string
	// Defaults are the scopes the proxy is the default for, in the order of scopes().
	Defaults []string
	// Repositories are the remote repositories that name the proxy, as qualified names in byte order.
	Repositories []string
	Revision     int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// SecretInput is a password of a request: a value, sealed at once, or a reference.
type SecretInput struct {
	Value *observability.Secret
	Ref   *repository.SecretRef
}

// Input is a create: every member but the name may be left at its zero value.
type Input struct {
	Name     string
	URL      string
	Username string
	Password *SecretInput // nil for none
	Bypass   []string
	Defaults []string
}

// Patch is a JSON merge patch of a definition: a nil member keeps the stored value; ClearPassword removes the password.
type Patch struct {
	URL           *string
	Username      *string
	Password      *SecretInput
	ClearPassword bool
	Bypass        *[]string
	Defaults      *[]string
}

// definition is what a write stores, after the validation: the URL in its canonical form, the patterns in lower case, the scopes in
// their order, and what to do with the password.
type definition struct {
	name     string
	url      *url.URL
	username string
	password passwordWrite
	bypass   []string
	defaults []string
}

// passwordWrite is a password of a write: kept as stored, removed, a new value to seal, or a reference.
type passwordWrite struct {
	keep  bool
	value *observability.Secret
	ref   *repository.SecretRef
}

// fields collects the field errors of one write.
type fields []errs.FieldError

// add collects an entry of invalid_value: the value breaks the rule reason names, detail says how in English.
func (f *fields) add(ptr string, reason errs.Reason, detail string) {
	*f = append(*f, errs.InvalidValue(ptr, reason, detail))
}

// put adds an entry a constructor of errs made, with the parameters a screen words it with (R-API-009).
func (f *fields) put(e errs.FieldError) { *f = append(*f, e) }

func (f fields) err() error {
	if len(f) == 0 {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeValidation, "The outbound proxy breaks one or more rules.", errs.WithFields(f...))
}

// ParseURL checks a proxy URL: http or https, a host and a port, nothing else (no user information, which the username and the
// password carry, no path, query or fragment). The reason is empty when it is one.
func ParseURL(raw string) (*url.URL, string) {
	u, err := url.Parse(raw)
	switch {
	case raw == "":
		return nil, "is required"
	case len(raw) > maxURL:
		return nil, "is at most " + strconv.Itoa(maxURL) + " characters"
	case err != nil:
		return nil, "is not a URL"
	case u.Scheme != "http" && u.Scheme != "https":
		return nil, "is an http:// or https:// URL"
	case u.User != nil:
		return nil, "carries no user information: give the username and the password in their fields"
	case u.Hostname() == "":
		return nil, "names a host"
	case u.Port() == "":
		return nil, "names a port, such as http://egress.corp.example:3128"
	case (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "":
		return nil, "is the proxy's scheme, host and port only, without a path, query or fragment"
	}
	if p, err := strconv.Atoi(u.Port()); err != nil || p < 1 || p > 65535 {
		return nil, "names a port from 1 to 65535"
	}
	return &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host)}, ""
}

// validateName checks a new definition's name.
func validateName(f *fields, name string) {
	if !nameRE.MatchString(name) {
		f.put(errs.InvalidValue("/name", errs.ReasonName, "is 1 to 64 lower-case letters, digits, dots, hyphens and underscores, starting with a letter or digit"))
	}
}

// resolve checks the members of a write and returns what it stores. cur is the stored definition of an update, nil on a create.
func resolve(name, rawURL, username string, pw passwordWrite, bypass, defaults []string, cur *Proxy) (definition, error) {
	var f fields
	u, why := ParseURL(rawURL)
	if why != "" {
		f.put(errs.InvalidValue("/proxyUrl", errs.ReasonProxyURL, "the proxy URL "+why))
	}
	switch {
	case len(username) > maxUsername:
		f.put(errs.AtMost("/username", maxUsername, errs.UnitCharacters))
	case strings.ContainsAny(username, ":\r\n\x00"):
		f.put(errs.InvalidValue("/username", errs.ReasonHeaderValue, "holds no colon, line break or NUL: it travels in a Basic Proxy-Authorization header"))
	}
	checkPassword(&f, pw, u, cur)
	out := definition{name: name, url: u, username: username, password: pw}
	out.bypass = checkBypass(&f, bypass)
	out.defaults = checkDefaults(&f, defaults)
	return out, f.err()
}

// checkPassword holds a password to the rules of a secret field (R-REPO-033): a value is not empty, at most 8 KiB and without a
// line break or NUL; a reference follows R-OPS-029 and its folder binds the proxy's host, because the password goes to the proxy
// only (Q-REPO-493). A sealed password is kept only while the proxy's scheme, host and port stay: another address is another
// listener, or the same one without encryption, so the write gives it again (Q-REPO-572). A stored reference is bound by its folder.
func checkPassword(f *fields, pw passwordWrite, u *url.URL, cur *Proxy) {
	switch {
	case pw.value != nil && pw.ref != nil:
		f.add("/password", errs.ReasonSecret, "give either value or secretRef, not both")
	case pw.value != nil:
		v := pw.value.Reveal()
		switch {
		case v == "":
			f.put(errs.Required("/password/value", "must not be empty"))
		case len(v) > maxPassword:
			f.put(errs.AtMost("/password/value", maxPassword, errs.UnitBytes))
		case strings.ContainsAny(v, "\r\n\x00"):
			f.add("/password/value", errs.ReasonHeaderValue, "must not contain line breaks or NUL: it travels in a request header")
		}
	case pw.ref != nil:
		if why := pw.ref.Valid(); why != "" {
			f.add("/password/secretRef", errs.ReasonSecret, why)
		} else if u != nil && !pw.ref.BindsHost(u.Hostname()) {
			f.add("/password/secretRef", errs.ReasonCredentialHost, "the reference "+pw.ref.File+" is bound to the domain "+pw.ref.Domain()+
				" by its folder and goes only to that host or one below it; the proxy host "+u.Hostname()+" is neither")
		}
	case pw.keep && cur != nil && u != nil && cur.Password.Set:
		if old, why := ParseURL(cur.URL); why == "" && (old.Scheme != u.Scheme || old.Host != u.Host) {
			f.add("/password", errs.ReasonValueNeeded, "the stored password was given for "+old.String()+
				"; give it again for "+u.String()+", or remove it")
		}
	case pw.keep && cur != nil && u != nil && cur.Password.Ref != nil && !cur.Password.Ref.BindsHost(u.Hostname()):
		f.add("/password/secretRef", errs.ReasonCredentialHost, "the stored reference "+cur.Password.Ref.File+" is bound to the domain "+
			cur.Password.Ref.Domain()+" by its folder; the proxy host "+u.Hostname()+" is outside it")
	}
}

// checkBypass returns the patterns in lower case, once each, in the order given.
func checkBypass(f *fields, in []string) []string {
	if len(in) > MaxBypassHosts {
		f.put(errs.AtMost("/bypassHosts", MaxBypassHosts, errs.UnitEntries))
	}
	out := make([]string, 0, len(in))
	for i, raw := range in {
		p := strings.ToLower(strings.TrimSpace(raw))
		_, err := path.Match(p, "")
		if !bypassPattern.MatchString(p) || err != nil {
			f.add("/bypassHosts/"+strconv.Itoa(i), errs.ReasonHost,
				"is a host name or address, with * and ? as wildcards (*.corp.example), at most 253 characters")
			continue
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// checkDefaults returns the scopes in the order of scopes().
func checkDefaults(f *fields, in []string) []string {
	out := []string{}
	for i, s := range in {
		if !slices.Contains(scopes(), s) {
			f.put(errs.NotOneOf("/defaultScopes/"+strconv.Itoa(i), scopes()...))
		}
	}
	for _, s := range scopes() {
		if slices.Contains(in, s) {
			out = append(out, s)
		}
	}
	return out
}

// takenScopes returns the scopes of want that another definition is the default for, with its name, in the order of scopes().
func takenScopes(want []string, others map[string][]string) map[string]string {
	out := map[string]string{}
	for name, scopes := range others {
		for _, s := range scopes {
			if slices.Contains(want, s) {
				out[s] = name
			}
		}
	}
	return out
}

// passwordOf is the write of a request's password: a value or a reference, or none.
func passwordOf(in *SecretInput) passwordWrite {
	if in == nil {
		return passwordWrite{}
	}
	return passwordWrite{value: in.Value, ref: in.Ref}
}
