package terraform

import (
	"encoding/hex"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The location of a remote's module (R-TF-017, Q-TF-12, Q-TF-60, Q-TF-100): the upstream's download answer names where a version's source
// lies, and Quader decides by that location's form how it fetches the version into its own store. No location is ever handed to a
// client: a client installs every module of a remote from an archive Quader stores (the owner, 2026-12-15).
//
//	upstream's location                                              stored as, fetched from
//	git::https://github.com/<owner>/<repo>[.git][//<dir>]?ref=<ref>  archive.tar.gz: codeload.github.com's archive at the ref, without its
//	github.com/<owner>/<repo>[.git][/<dir>][//<dir>]?ref=<ref>       top directory (module_repack.go)
//	https://<host>/<path>.tar.gz|.tgz|.zip[//<dir>][?…]              archive.tar.gz or archive.zip: the archive as the host serves it
//	https://<host>/<path>[//<dir>]?archive=tar.gz|tgz|zip[&…]
//	git::https://<host>/<path>[//<dir>][?ref=<ref>]                  archive.tar.gz: the commit's tree, fetched over Git's smart HTTP
//	bitbucket.org/<owner>/<repo>[//<dir>][?ref=<ref>]                (git_source.go, git_pack.go)
//	github.com/… in any other form of both clients' GitHub detection
//	every other location                                             refused: 502 terraform_module_source_refused naming why
//
// The client is answered with Quader's archive address, and the subdirectory "//<dir>" it descends into itself. What is stored is the tree
// the client would have fetched from the location: the forms are read as Terraform's (internal/getmodules/moduleaddrs) and OpenTofu's
// (internal/getmodules/getter.go) detection and go-getter's client read them, and a form whose tree Quader cannot be sure of is refused.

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

// sourceKind is how Quader fetches a module version's source.
type sourceKind uint8

const (
	// sourceRefused is a location Quader does not fetch: its version is refused.
	sourceRefused sourceKind = iota
	// sourceGitHub is a GitHub repository at one ref, fetched as codeload's archive (Q-TF-60).
	sourceGitHub
	// sourceArchive is an archive over HTTPS, fetched and stored as it is (Q-TF-100).
	sourceArchive
	// sourceGit is a Git repository over HTTPS at a ref, fetched over the smart HTTP protocol (Q-TF-102).
	sourceGit
)

// moduleSource is what a location names, read as the clients read it.
type moduleSource struct {
	Kind sourceKind
	// GitHub is the repository of sourceGitHub.
	GitHub githubSource
	// URL is the address Quader fetches: the archive's, without the parameters archive and checksum, which go-getter takes off too; or
	// the Git repository's, without its query.
	URL string
	// Archive is the type the version's archive is stored as: ArchiveTarGz or ArchiveZip.
	Archive string
	// SHA256 is the digest a location's checksum=sha256:<hex> gives the archive, which binds the fetch.
	SHA256 []byte
	// Ref is the ref of sourceGit, "" for the repository's default branch.
	Ref string
	// Dir is the subdirectory of the module, "" for the archive's root.
	Dir string
	// Reason says why a location is refused.
	Reason string
}

// refusedSource is a location Quader does not fetch, with the reason the problem's detail names.
func refusedSource(reason string) moduleSource {
	return moduleSource{Kind: sourceRefused, Reason: reason}
}

// archiveSuffixes are the archive types of both clients' go-getter decompressors (Terraform's goGetterDecompressors, OpenTofu's), by the
// key go-getter matches against the path's suffix or the parameter archive.
func archiveSuffixes() []string {
	return []string{"tar.gz", "tgz", "zip", "gz", "bz2", "tbz2", "tar.bz2", "tar.tbz2", "xz", "tar.xz", "txz"}
}

// archiveTypeOf is the type Quader stores an archive of a decompressor's key as; "" for a type it does not read, and known false for a
// key no decompressor has.
func archiveTypeOf(key string) (stored string, known bool) {
	switch key {
	case "tar.gz", "tgz":
		return ArchiveTarGz, true
	case "zip":
		return ArchiveZip, true
	}
	return "", slices.Contains(archiveSuffixes(), key)
}

// maxGitPath bounds the path of a Git repository's address.
const maxGitPath = 1024

// parseModuleSource reads a location of an upstream's download answer (Q-TF-100).
func parseModuleSource(loc string) moduleSource {
	if g, ok := parseGitHubLocation(loc); ok {
		return moduleSource{Kind: sourceGitHub, GitHub: g, Archive: ArchiveTarGz, Dir: g.Dir}
	}
	forced, rest := forcedGetter(loc)
	if forced == "" && !strings.Contains(rest, "://") {
		// A shorthand: the detectors both clients share (Terraform's detectGitHub and detectBitBucket, OpenTofu's go-getter GitHub and
		// Bitbucket detectors) make it a Git address over HTTPS; every other one (SSH's git@host:path, S3, GCS, a path) is not fetched.
		addr, ok := detectShorthand(rest)
		if !ok {
			return refusedSource("The location " + quoteLocation(loc) + " is a shorthand that names neither github.com nor bitbucket.org: " +
				"the clients would read it as an SSH, S3, GCS or file address, which Quader does not fetch.")
		}
		forced, rest = forcedGetter(addr)
	}
	addr, dir := splitSubdir(rest)
	u, err := url.Parse(addr)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return refusedSource("The location " + quoteLocation(loc) + " is no URL Quader can fetch.")
	}
	scheme := strings.ToLower(u.Scheme)
	switch {
	case forced != "" && forced != "git":
		return refusedSource("The location " + quoteLocation(loc) + " is fetched by go-getter's getter " + strconv.Quote(forced) +
			" (S3, GCS, Mercurial, a file or an OCI registry), which Quader does not speak: it fetches archives over HTTPS and Git repositories over HTTPS.")
	case scheme != "https":
		return refusedSource("The location " + quoteLocation(loc) + " is not an HTTPS address (" + strconv.Quote(scheme) +
			"): Quader fetches a module over HTTPS only, never over SSH or cleartext.")
	case u.User != nil:
		return refusedSource("The location " + quoteLocation(loc) + " carries credentials in its address, which Quader never sends on.")
	case u.Fragment != "" || strings.Contains(addr, "#"):
		return refusedSource("The location " + quoteLocation(loc) + " has a fragment, which no client fetches as written.")
	case dir != "" && !validDirectory(dir):
		return refusedSource("The location " + quoteLocation(loc) + " names the subdirectory " + strconv.Quote(dir) +
			", which the clients would not read as written (a glob, an escape, an empty, \".\" or \"..\" segment).")
	}
	var src moduleSource
	if forced == "git" {
		src = gitSource(loc, u)
	} else {
		src = archiveSource(loc, u)
	}
	if src.Kind != sourceRefused {
		src.Dir = dir
	}
	return src
}

// forcedGetter splits go-getter's forced getter ("git::") off a location, as both clients' forcedRegexp does.
func forcedGetter(s string) (forced, rest string) {
	f, r, ok := strings.Cut(s, "::")
	if !ok || f == "" {
		return "", s
	}
	for i := 0; i < len(f); i++ {
		if !alnum(f[i]) {
			return "", s
		}
	}
	return strings.ToLower(f), r
}

// splitSubdir splits the subdirectory "//<dir>" off an address as go-getter's SourceDirSubdir and Terraform's SplitPackageSubdir do: the
// first "//" after the scheme and before the query; the query stays with the address.
func splitSubdir(s string) (addr, dir string) {
	stop := len(s)
	if i := strings.Index(s, "?"); i >= 0 {
		stop = i
	}
	offset := 0
	if i := strings.Index(s[:stop], "://"); i >= 0 {
		offset = i + 3
	}
	i := strings.Index(s[offset:stop], "//")
	if i < 0 {
		return s, ""
	}
	i += offset
	return s[:i] + s[stop:], s[i+2 : stop]
}

// detectShorthand is the address both clients make of a GitHub or Bitbucket shorthand; ok is false for every other string. GitHub's
// is Terraform's detectGitHub (OpenTofu's withoutQueryParams around go-getter's GitHubDetector reads the same):
// github.com/<o>/<r>[/<a>] becomes git::https://github.com/<o>/<r>.git//<a>, the query kept. Bitbucket's is Terraform's detectBitBucket:
// bitbucket.org/<path> becomes git::https://bitbucket.org/<path>.git; OpenTofu's go-getter detector asks Bitbucket's API whether the
// repository is Git or Mercurial, and Bitbucket serves Git alone.
func detectShorthand(s string) (string, bool) {
	addr, dir := splitSubdir(s)
	path, query, _ := strings.Cut(addr, "?")
	var out string
	switch {
	case strings.HasPrefix(path, githubHost+"/"):
		parts := strings.Split(path, "/")
		if len(parts) < 3 {
			return "", false
		}
		out = "https://" + strings.Join(parts[:3], "/")
		if !strings.HasSuffix(out, ".git") {
			out += ".git"
		}
		if len(parts) > 3 {
			dir = joinDir(strings.Join(parts[3:], "/"), dir)
		}
	case strings.HasPrefix(path, "bitbucket.org/"):
		out = "https://" + path
		if !strings.HasSuffix(out, ".git") {
			out += ".git"
		}
	default:
		return "", false
	}
	if dir != "" {
		out += "//" + dir
	}
	if query != "" {
		out += "?" + query
	}
	return "git::" + out, true
}

// joinDir joins a detected subdirectory and the one the location gave, the detected one first, as both clients join them.
func joinDir(detected, given string) string {
	switch {
	case given == "":
		return detected
	case detected == "":
		return given
	}
	return detected + "/" + given
}

// gitSource reads a forced Git address over HTTPS: a repository at a ref. go-getter's Git getter takes the parameters ref, depth and
// sshkey off and clones the address with the rest; Quader fetches the tree at the ref, which depth does not change, and refuses an SSH
// key and every other parameter.
func gitSource(loc string, u *url.URL) moduleSource {
	if !validGitPath(u.EscapedPath()) || !validHost(u.Host) {
		return refusedSource("The location " + quoteLocation(loc) + " names a Git repository whose host or path Quader does not fetch from as written.")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refusedSource("The location " + quoteLocation(loc) + " has a query that does not parse.")
	}
	for k, v := range q {
		switch {
		case k == "ref" && len(v) == 1 && (v[0] == "" || validRef(v[0])):
		case k == "depth" && len(v) == 1:
		case k == "sshkey":
			return refusedSource("The location " + quoteLocation(loc) + " carries an SSH key, which Quader never uses.")
		default:
			return refusedSource("The location " + quoteLocation(loc) + " has the parameter " + strconv.Quote(k) +
				", which Quader does not read: a Git address is fetched at its ref alone.")
		}
	}
	repo := *u
	repo.RawQuery, repo.Fragment = "", ""
	return moduleSource{Kind: sourceGit, URL: repo.String(), Archive: ArchiveTarGz, Ref: q.Get("ref")}
}

// archiveSource reads an HTTPS address: an archive by the parameter archive or by the path's suffix, as go-getter's client tells one.
// Without an archive type go-getter's HTTP getter reads another location from the answer (X-Terraform-Get or a terraform-get meta
// tag), which Quader does not follow.
func archiveSource(loc string, u *url.URL) moduleSource {
	if !validHost(u.Host) {
		return refusedSource("The location " + quoteLocation(loc) + " names a host Quader does not fetch from as written.")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refusedSource("The location " + quoteLocation(loc) + " has a query that does not parse.")
	}
	typ := q.Get("archive")
	q.Del("archive")
	if typ == "" {
		longest := 0
		for _, k := range archiveSuffixes() {
			if strings.HasSuffix(u.Path, "."+k) && len(k) > longest {
				typ, longest = k, len(k)
			}
		}
	}
	stored, known := archiveTypeOf(typ)
	switch {
	case typ == "" || !known && isFalse(typ):
		return refusedSource("The location " + quoteLocation(loc) + " names no archive (a path ending in .tar.gz, .tgz or .zip, or the " +
			"parameter archive): the clients would read yet another location from its answer, which Quader does not follow.")
	case stored == "":
		return refusedSource("The location " + quoteLocation(loc) + " names an archive of the type " + strconv.Quote(typ) +
			", which Quader does not store: it stores tar.gz, tgz and zip.")
	case strings.EqualFold(u.Hostname(), codeloadHost):
		return refusedSource("The location " + quoteLocation(loc) + " names codeload.github.com directly; Quader reads GitHub's archives " +
			"in their git::https://github.com/<owner>/<repo>?ref=<ref> form only.")
	}
	src := moduleSource{Kind: sourceArchive, Archive: stored}
	if c := q.Get("checksum"); c != "" {
		hexSum, ok := strings.CutPrefix(c, "sha256:")
		sum, err := hex.DecodeString(hexSum)
		if !ok || err != nil || len(sum) != 32 {
			return refusedSource("The location " + quoteLocation(loc) + " gives a checksum Quader does not check (it checks sha256:<64 hex digits>).")
		}
		src.SHA256 = sum
	}
	a := *u
	a.RawQuery, a.Fragment = withoutParams(u.RawQuery, "archive", "checksum"), ""
	src.URL = a.String()
	return src
}

// withoutParams is a raw query without the parameters names, every other pair as written: a signed address (an S3 or a CDN signature,
// GitLab's token) is sent with the bytes its signer saw.
func withoutParams(raw string, names ...string) string {
	var kept []string
	for _, pair := range strings.Split(raw, "&") {
		key, _, _ := strings.Cut(pair, "=")
		if k, err := url.QueryUnescape(key); pair == "" || err == nil && slices.Contains(names, k) {
			continue
		}
		kept = append(kept, pair)
	}
	return strings.Join(kept, "&")
}

// isFalse is the value of the parameter archive that turns decompression off ("false", "0", as strconv.ParseBool reads it).
func isFalse(s string) bool {
	b, err := strconv.ParseBool(s)
	return err == nil && !b
}

// validHost is a host name or address with an optional port, of ASCII letters, digits, ".", "-", ":" and the brackets of an IPv6
// address, at most 255 bytes.
func validHost(h string) bool {
	if h == "" || len(h) > 255 {
		return false
	}
	for i := 0; i < len(h); i++ {
		if c := h[i]; !alnum(c) && !strings.ContainsRune(".-:[]", rune(c)) {
			return false
		}
	}
	return true
}

// validGitPath is a repository's path: segments of ASCII letters, digits, ".", "-", "_" and "~", none empty, "." or "..".
func validGitPath(p string) bool {
	p = strings.TrimPrefix(p, "/")
	if p == "" || len(p) > maxGitPath {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		for i := 0; i < len(seg); i++ {
			if c := seg[i]; !alnum(c) && !strings.ContainsRune(".-_~", rune(c)) {
				return false
			}
		}
	}
	return true
}

// quoteLocation is a location as a problem names it: bounded, without a query, which may carry the upstream's grant, and without the
// user information of its address, which may carry a password.
func quoteLocation(loc string) string {
	addr, _, found := strings.Cut(loc, "?")
	if i := strings.Index(addr, "://"); i >= 0 {
		host := addr[i+3:]
		end := strings.Index(host, "/")
		if end < 0 {
			end = len(host)
		}
		if at := strings.LastIndex(host[:end], "@"); at >= 0 {
			addr = addr[:i+3] + "…@" + host[at+1:]
		}
	}
	if found {
		addr += "?…"
	}
	return quote(addr)
}
