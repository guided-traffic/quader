package repository

import (
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// The allow-lists of remote.sources (formats/terraform.md R-TF-017, Q-TF-22290): what each source key may read. An empty list leaves the
// key everything its own rights allow. An entry names one thing and everything below it, at whole path segments: acme-modules is the
// bucket with every object, acme-modules/network the objects below that folder, and neither names the bucket acme-modules-old.
//
//	remote.sources.ssh.allowedRepositories   <host>[:<port>][/<path>]
//	remote.sources.s3.allowedBuckets         <bucket>[/<folder>…]
//	remote.sources.gcs.allowedBuckets        <bucket>[/<folder>…]

const (
	fieldAllowedRepositories = "/remote/sources/ssh/allowedRepositories"
	fieldAllowedS3Buckets    = "/remote/sources/s3/allowedBuckets"
	fieldAllowedGCSBuckets   = "/remote/sources/gcs/allowedBuckets"

	maxSourceListEntries = 100
	maxSourceEntryBytes  = 1024
)

// AllowsBucket reports whether list lets the S3 or the Google key read object, written <bucket>/<object>. An object whose name has an
// empty, a "." or a ".." segment or a backslash is on no list: a store may read it as the name of another object.
func AllowsBucket(list []string, object string) bool {
	return len(list) == 0 || plainSegments(object) && slices.ContainsFunc(list, func(e string) bool { return below(e, object) })
}

// AllowsRepository reports whether list lets the SSH key read the repository at path on host and port. A repository is the same with and
// without .git, as Git looks for both.
func AllowsRepository(list []string, host string, port int, path string) bool {
	if len(list) == 0 {
		return true
	}
	path = strings.TrimPrefix(path, "/")
	repo := hostEntry(host, port) + "/" + path
	return plainSegments(path) && slices.ContainsFunc(list, func(e string) bool {
		return below(e, repo) || strings.TrimSuffix(e, ".git") == strings.TrimSuffix(repo, ".git")
	})
}

// below reports whether name is what entry names or stands below it.
func below(entry, name string) bool {
	return name == entry || strings.HasPrefix(name, entry+"/")
}

// plainSegments reports whether every segment of a path stands for itself.
func plainSegments(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.Contains(seg, `\`) {
			return false
		}
	}
	return true
}

// widened names what of next a stored list does not name, "" when next lets the key read nothing more (Q-TF-22300).
func widened(stored, next []string) string {
	switch {
	case len(stored) == 0:
		return ""
	case len(next) == 0:
		return "an empty list, which is everything"
	}
	for _, e := range next {
		if !slices.ContainsFunc(stored, func(s string) bool { return below(s, e) }) {
			return e
		}
	}
	return ""
}

// hostEntry is a host as a list names it: in lower case, with its port unless that is 22, an IPv6 address in brackets.
func hostEntry(host string, port int) string {
	host = strings.ToLower(host)
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	if port != 22 {
		return net.JoinHostPort(host, strconv.Itoa(port))
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// readEntry reads one entry of a list: canonical, or the reason and the words it is refused with.
type readEntry func(e string) (entry string, reason errs.Reason, why string)

// sourceList resolves a list of remote.sources: each entry checked and canonical, without its last "/", an entry given twice once.
func (r *remoteResolver) sourceList(at string, raw []string, read readEntry) []string {
	out := []string{}
	if len(raw) > maxSourceListEntries {
		r.v.put(errs.AtMost(at, maxSourceListEntries, errs.UnitEntries))
		return out
	}
	for i, e := range raw {
		entry, reason, why := "", errs.ReasonSyntax, ""
		e = strings.TrimSuffix(strings.TrimSpace(e), "/")
		switch {
		case e == "":
			why = "is empty: a list without entries lets the key read everything"
		case len(e) > maxSourceEntryBytes:
			why = "is longer than 1024 bytes"
		case strings.ContainsAny(e, "*?"):
			why = "holds a wildcard: an entry names everything below it by itself"
		case strings.Contains(e, "://"):
			why = "is an address: an entry has no scheme"
		case strings.IndexFunc(e, func(c rune) bool { return c != ' ' && notPrintable(c) }) >= 0:
			why = "holds a character that is not printable"
		default:
			entry, reason, why = read(e)
		}
		if why != "" {
			r.v.put(errs.InvalidValue(at+"/"+strconv.Itoa(i), reason, "the entry "+why))
			continue
		}
		if !slices.Contains(out, entry) {
			out = append(out, entry)
		}
	}
	return out
}

// bucketEntry reads <bucket>[/<folder>…].
func bucketEntry(e string) (string, errs.Reason, string) {
	bucket, _, _ := strings.Cut(e, "/")
	if len(bucket) < 3 || len(bucket) > 222 || strings.Trim(bucket, "abcdefghijklmnopqrstuvwxyz0123456789.-_") != "" {
		return "", errs.ReasonSyntax, "does not begin with a bucket's name (3 or more of a to z, 0 to 9, \".\", \"-\" and \"_\")"
	}
	if !plainSegments(e) {
		return "", errs.ReasonSyntax, "has an empty, a \".\" or a \"..\" segment, or a backslash"
	}
	return e, errs.ReasonSyntax, ""
}

// repositoryEntry reads <host>[:<port>][/<path>] for a host knownHosts pins, the only ones the key is used for.
func repositoryEntry(knownHosts string) readEntry {
	return func(e string) (string, errs.Reason, string) {
		const form = "is no repository or folder of a host (<host>[:<port>]/<path>)"
		addr, path, hasPath := strings.Cut(e, "/")
		u, err := url.Parse("ssh://" + addr)
		if err != nil || u.User != nil || u.Hostname() == "" || strings.ContainsAny(addr, " %#") || hasPath && !plainSegments(path) {
			return "", errs.ReasonSyntax, form
		}
		port := 22
		if p := u.Port(); p != "" {
			if port, err = strconv.Atoi(p); err != nil || port < 1 || port > 65535 {
				return "", errs.ReasonSyntax, form
			}
		}
		host := hostEntry(u.Hostname(), port)
		if len(PinnedKeys(knownHosts, u.Hostname(), port)) == 0 {
			return "", errs.ReasonNeedsOther, "names the host " + net.JoinHostPort(strings.ToLower(u.Hostname()), strconv.Itoa(port)) + ", for which knownHosts holds no key"
		}
		if hasPath {
			host += "/" + path
		}
		return host, errs.ReasonSyntax, ""
	}
}
