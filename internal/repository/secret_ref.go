package repository

import (
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// SecretRef points at a secret that lives outside the database (R-REPO-033, R-OPS-029): the file
// config_as_code.secrets_dir/<domain>/<name>, written "<domain>/<name>". The folder binds the value to a domain (Q-REPO-493): it
// is sent only to a host equal to the domain or below it on a label boundary, so the operator who mounts a partner's token under
// its domain decides where it may go, whoever chooses the upstream.
type SecretRef struct {
	File string `json:"file"`
}

var (
	secretFileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,254}$`)
	domainLabel    = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?$`)
)

// Valid reports whether the reference follows the rules of R-OPS-029: a domain folder (a lower-case host name or an IP address) and a
// plain file name in it, no other path separator and no "..". The reason is empty when it does.
func (r SecretRef) Valid() (reason string) {
	domain, name, ok := strings.Cut(r.File, "/")
	switch {
	case r.File == "":
		return "name a file as <domain>/<name>"
	case !ok || strings.Contains(name, "/"):
		return "file must be <domain>/<name>: a folder named after the domain the secret belongs to, directly under config_as_code.secrets_dir, and a file in it"
	case !validDomain(domain):
		return "the folder " + quoteName(domain) + " is not a domain: a host name in lower case or an IP address"
	case !secretFileName.MatchString(name) || strings.Contains(name, ".."):
		return "the file name in the folder must be a plain name: letters, digits, '.', '_' and '-', not starting with a dot, no \"..\""
	}
	return ""
}

// Domain is the folder of the reference: the domain its value may go to. Empty for an invalid reference.
func (r SecretRef) Domain() string {
	if r.Valid() != "" {
		return ""
	}
	d, _, _ := strings.Cut(r.File, "/")
	return d
}

// BindsHost reports whether the value may go to host (a URL's host name, without port): the reference's domain itself, or a name
// below it on a label boundary (registry.partner.example and partner.example for partner.example, never evilpartner.example). A
// domain that is an IP address binds only that address.
func (r SecretRef) BindsHost(host string) bool {
	d := r.Domain()
	if d == "" {
		return false
	}
	h := strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if da, err := netip.ParseAddr(d); err == nil {
		ha, err := netip.ParseAddr(h)
		return err == nil && ha.Unmap() == da.Unmap()
	}
	return h == d || strings.HasSuffix(h, "."+d)
}

// BindsPattern reports whether every host an extraHosts pattern (path.Match syntax with * and ?, R-REPO-043) can match is bound by
// the reference: a pattern without wildcards is a host, and one with wildcards must end in ".<name>" after its last wildcard, with
// <name> bound. "*.partner.example" is bound by partner.example, "*partner.example" is not (it matches evilpartner.example).
func (r SecretRef) BindsPattern(pattern string) bool {
	i := strings.LastIndexAny(pattern, "*?")
	if i < 0 {
		return r.BindsHost(pattern)
	}
	rest, ok := strings.CutPrefix(pattern[i+1:], ".")
	if _, err := netip.ParseAddr(r.Domain()); err == nil || !ok {
		return false
	}
	return r.BindsHost(rest)
}

// Confidential reports whether a secret may travel to u: over https, or over http to a loopback address, which leaves no machine. A
// mounted secret goes nowhere else (Q-REPO-810): the operator who mounted it never chose clear text, and without TLS nobody has verified
// that the host is the one the folder names.
func Confidential(u *url.URL) bool {
	return u.Scheme == "https" || u.Scheme == "http" && loopbackHost(u.Hostname())
}

// validDomain reports whether a folder name is a domain: an IP address in its canonical form, or a host name in lower case of
// labels of letters, digits, '-' and '_' (no empty label, no leading or trailing dot), at most 253 characters.
func validDomain(d string) bool {
	if a, err := netip.ParseAddr(d); err == nil {
		return a.Zone() == "" && a.String() == d
	}
	if d == "" || len(d) > 253 {
		return false
	}
	for l := range strings.SplitSeq(d, ".") {
		if !domainLabel.MatchString(l) {
			return false
		}
	}
	return true
}

// quoteName quotes a name for an error text, cut to 64 characters.
func quoteName(s string) string {
	if len(s) > 64 {
		s = s[:64] + "…"
	}
	return `"` + s + `"`
}
