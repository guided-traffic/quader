package terraform

import (
	"net/url"
	"strings"
)

// The location of a remote's module (R-TF-017, Q-TF-12, Q-TF-60): the upstream's download answer names where a version's source lies,
// and Quader decides by that location's form whether it serves the version itself or passes the location to the client.
//
//	upstream's location                                          Quader's answer
//	git::https://github.com/<owner>/<repo>[.git]?ref=<ref>  ──▶   <repo URL>v1/modules/<ns>/<name>/<system>/<version>/archive.tar.gz?<grant>,
//	github.com/<owner>/<repo>[.git]?ref=<ref>                     the archive fetched once from codeload.github.com and stored
//	                                                              without its top directory (module_repack.go)
//	every other location                                    ──▶   the location unchanged: the client fetches it itself (H-2963)
//
// Only these two forms name a public GitHub repository at one ref with nothing else to the address: a subdirectory (//sub), a parameter
// beside ref, a user, a port, an SSH address or no ref at all passes through, so that what the client would have fetched and what Quader
// stores are the same tree.

// The GitHub hosts of a translated location: the repository's host and the host of its archives.
const (
	githubHost   = "github.com"
	codeloadHost = "codeload.github.com"
)

// githubSource is a GitHub repository at one ref, the source of a translated location.
type githubSource struct {
	Owner, Repo, Ref string
}

// CodeloadURL is the address of the repository's archive at the ref: a gzip-compressed tar archive with one top directory
// <repo>-<ref or commit>/, the tree at the ref below it.
func (g githubSource) CodeloadURL() string {
	return "https://" + codeloadHost + "/" + g.Owner + "/" + g.Repo + "/tar.gz/" + g.Ref
}

// parseGitHubLocation reads a location of an upstream's download answer; ok is true for a location Quader serves as a stored archive.
func parseGitHubLocation(loc string) (githubSource, bool) {
	rest, ok := strings.CutPrefix(loc, "git::")
	if ok {
		if !strings.HasPrefix(rest, "https://") {
			return githubSource{}, false
		}
	} else {
		// The shorthand go-getter's GitHub detector reads as git::https://github.com/...
		if !strings.HasPrefix(strings.ToLower(rest), githubHost+"/") {
			return githubSource{}, false
		}
		rest = "https://" + rest
	}
	u, err := url.Parse(rest)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Opaque != "" || !strings.EqualFold(u.Host, githubHost) {
		return githubSource{}, false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 1 || len(q["ref"]) != 1 {
		return githubSource{}, false
	}
	seg := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(seg) != 2 || u.RawPath != "" {
		// a subdirectory, a deeper path or an escaped segment
		return githubSource{}, false
	}
	g := githubSource{Owner: seg[0], Repo: strings.TrimSuffix(seg[1], ".git"), Ref: q.Get("ref")}
	if !validOwner(g.Owner) || !validRepo(g.Repo) || !validRef(g.Ref) {
		return githubSource{}, false
	}
	return g, true
}

// validOwner is a GitHub account: 1 to 39 ASCII letters, digits and "-", not starting with "-".
func validOwner(s string) bool {
	if s == "" || len(s) > 39 || s[0] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !alnum(c) && c != '-' {
			return false
		}
	}
	return true
}

// validRepo is a GitHub repository name: 1 to 100 ASCII letters, digits, ".", "-" and "_", neither "." nor "..".
func validRepo(s string) bool {
	if s == "" || len(s) > 100 || s == "." || s == ".." {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !alnum(c) && c != '.' && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// validRef is a ref codeload's path carries as it is: a commit, a tag or a branch of 1 to 255 ASCII letters, digits, ".", "-", "_" and
// "/", whose segments are neither empty, ".", nor "..", and which does not start with "-".
func validRef(s string) bool {
	if s == "" || len(s) > 255 || s[0] == '-' {
		return false
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		for i := 0; i < len(seg); i++ {
			if c := seg[i]; !alnum(c) && c != '.' && c != '-' && c != '_' {
				return false
			}
		}
	}
	return true
}
