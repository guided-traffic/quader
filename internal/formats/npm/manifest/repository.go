package manifest

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// maxRepositoryURL bounds a repository URL RepositoryURL takes; a longer one names no repository.
const maxRepositoryURL = 2048

// shorthandRepository is npm's "<owner>/<repo>", which names a GitHub repository.
var shorthandRepository = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// scpRepository is git's "git@<host>:<path>".
var scpRepository = regexp.MustCompile(`^git@([A-Za-z0-9.-]+):([^/].*)$`)

// RepositoryURL normalizes a version's repository member, a string or an object with url, to the https URL a Sigstore certificate names as
// its Source Repository URI (signatures.md R-SIG-084), as npm reads the spellings package.json allows: "git+" dropped, "git://",
// "ssh://git@" and "git@<host>:" made https, "github:o/r" and "o/r" GitHub's, "gitlab:g/p" GitLab's, a trailing ".git" or "/" and a
// "#<committish>" dropped, the host lower-cased. An object is read by the exact name url, as npm's clients read it. "" for a member that
// names no repository so read: none, another JSON type, a url named twice, another scheme or shorthand (file:, bitbucket:), credentials in an https URL, a query, or no path. A local version's manifest and a remote's
// stored package document are read alike.
func RepositoryURL(raw []byte) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		o, err := untrusted.JSONObject(raw, untrusted.Limits{}, "url")
		if err != nil || json.Unmarshal(o["url"], &s) != nil {
			return ""
		}
	}
	s = strings.TrimSpace(s)
	if len(s) > maxRepositoryURL {
		return ""
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	switch {
	case strings.HasPrefix(s, "github:"):
		s = "https://github.com/" + strings.TrimPrefix(s, "github:")
	case strings.HasPrefix(s, "gitlab:"):
		s = "https://gitlab.com/" + strings.TrimPrefix(s, "gitlab:")
	case shorthandRepository.MatchString(s):
		s = "https://github.com/" + s
	}
	s = strings.TrimPrefix(s, "git+")
	if m := scpRepository.FindStringSubmatch(s); m != nil {
		s = "https://" + m[1] + "/" + m[2]
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Opaque != "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	switch {
	case u.Scheme == "https" || u.Scheme == "http":
		if u.User != nil {
			return ""
		}
	case u.Scheme == "git" && u.User == nil, u.Scheme == "ssh" && u.User != nil && u.User.String() == "git":
		host = strings.ToLower(u.Hostname())
	default:
		return ""
	}
	p := strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git")
	if strings.Trim(p, "/") == "" {
		return ""
	}
	return "https://" + host + p
}
