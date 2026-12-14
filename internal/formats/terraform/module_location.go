package terraform

import (
	"net/url"
	"strings"
)

// The location of a remote's module (R-TF-017, Q-TF-12, Q-TF-60): the upstream's download answer names where a version's source lies,
// and Quader decides by that location's form whether it serves the version itself or passes the location to the client.
//
//	upstream's location                                               Quader's answer
//	git::https://github.com/<owner>/<repo>[.git][//<dir>]?ref=<ref>   <repo URL>v1/modules/<ns>/<name>/<system>/<version>/archive.tar.gz[//<dir>]?<grant>:
//	github.com/<owner>/<repo>[.git][/<dir>][//<dir>]?ref=<ref>  ──▶   the repository's archive at the ref, fetched once from codeload.github.com and
//	                                                                  stored whole without its top directory (module_repack.go); the client
//	                                                                  descends into <dir> itself
//	every other location                                        ──▶   the location unchanged: the client fetches it itself (H-2963)
//
// Only these forms name a public GitHub repository at one ref, as Terraform's and OpenTofu's detection of a module source reads them: the
// shorthand's path below the repository and the part after "//" are both the subdirectory, joined. A parameter beside ref, a user, a port,
// an SSH address, no ref at all, and a subdirectory outside the plain grammar of directoryName pass through, so that what the client would
// have fetched and what Quader serves are the same tree.

// The GitHub hosts of a translated location: the repository's host and the host of its archives.
const (
	githubHost   = "github.com"
	codeloadHost = "codeload.github.com"
)

// maxDirectory bounds the subdirectory of a translated location.
const maxDirectory = 255

// githubSource is a GitHub repository at one ref, the source of a translated location, and the subdirectory of the repository that is
// the module ("" for its root).
type githubSource struct {
	Owner, Repo, Ref, Dir string
}

// CodeloadURL is the address of the repository's archive at the ref: a gzip-compressed tar archive with one top directory
// <repo>-<ref or commit>/, the tree at the ref below it. A subdirectory changes nothing of it: the archive is the whole repository.
func (g githubSource) CodeloadURL() string {
	return "https://" + codeloadHost + "/" + g.Owner + "/" + g.Repo + "/tar.gz/" + g.Ref
}

// withDirectory adds the subdirectory dir to an archive address as go-getter reads one: "//<dir>" after the path, before the query, which
// the client moves back to the address before it fetches (so the grant's query is sent and the path it covers is the archive's). "" leaves
// the address as it is.
func withDirectory(addr, dir string) string {
	if dir == "" {
		return addr
	}
	path, query, found := strings.Cut(addr, "?")
	if !found {
		return path + "//" + dir
	}
	return path + "//" + dir + "?" + query
}

// parseGitHubLocation reads a location of an upstream's download answer; ok is true for a location Quader serves as a stored archive.
func parseGitHubLocation(loc string) (githubSource, bool) {
	addr, query, _ := strings.Cut(loc, "?")
	forced := strings.HasPrefix(addr, "git::")
	var rest string
	if forced {
		var ok bool
		if rest, ok = strings.CutPrefix(addr, "git::https://"); !ok {
			return githubSource{}, false
		}
	} else {
		// The shorthand Terraform's and OpenTofu's GitHub detector reads as git::https://github.com/<owner>/<repo>.git//<rest>.
		if !strings.HasPrefix(strings.ToLower(addr), githubHost+"/") {
			return githubSource{}, false
		}
		rest = addr
	}
	// go-getter cuts the subdirectory at the first "//" before the query.
	rest, sub, hasSub := strings.Cut(rest, "//")
	if hasSub && sub == "" {
		return githubSource{}, false
	}
	u, err := url.Parse("https://" + rest + "?" + query)
	if err != nil || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" || !strings.EqualFold(u.Host, githubHost) {
		return githubSource{}, false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 1 || len(q["ref"]) != 1 {
		return githubSource{}, false
	}
	seg := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(seg) < 2 || (forced && len(seg) != 2) {
		// the forced form names the repository alone before "//": a deeper path is another Git address
		return githubSource{}, false
	}
	g := githubSource{Owner: seg[0], Repo: strings.TrimSuffix(seg[1], ".git"), Ref: q.Get("ref")}
	dir := seg[2:]
	if hasSub {
		dir = append(dir, strings.Split(sub, "/")...)
	}
	if len(dir) > 0 {
		if g.Dir = strings.Join(dir, "/"); !validDirectory(g.Dir) {
			return githubSource{}, false
		}
	}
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
	return s != "" && s[0] != '-' && plainPath(s, 255)
}

// validDirectory is a subdirectory both clients join to the unpacked archive as it is written: at most maxDirectory bytes of segments of
// ASCII letters, digits, ".", "-" and "_", none empty, "." or "..". A glob, an escaped or a cleaned path (a "/" at its end, "a/../b") is
// none: the clients would read it otherwise than as written.
func validDirectory(s string) bool {
	return plainPath(s, maxDirectory)
}

// plainPath is a "/"-separated path of 1 to limit bytes whose segments are non-empty runs of ASCII letters, digits, ".", "-" and "_",
// neither "." nor "..".
func plainPath(s string, limit int) bool {
	if s == "" || len(s) > limit {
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
