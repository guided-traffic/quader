package terraform

import (
	"cmp"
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
	// sourceArchive is an archive over HTTPS or HTTP, fetched and stored as it is (Q-TF-100), a tar.xz or tar.bz2 one as tar.gz
	// (Q-TF-110).
	sourceArchive
	// sourceGit is a Git repository over HTTPS or HTTP at a ref, fetched over the smart HTTP protocol (Q-TF-102), an SSH address of
	// GitHub, GitLab or Bitbucket among them (Q-TF-104).
	sourceGit
	// sourceSSH is a Git repository at a ref on any other host over SSH, fetched with the remote's pinned host keys (Q-TF-105).
	sourceSSH
	// sourceS3 is an archive in an S3 bucket (Q-TF-106).
	sourceS3
	// sourceGCS is an archive in a Google Cloud Storage bucket (Q-TF-107).
	sourceGCS
	// sourceHg is a Mercurial repository at a revision, fetched as its server's tar.gz archive (Q-TF-110).
	sourceHg
)

// moduleSource is what a location names, read as the clients read it.
type moduleSource struct {
	Kind sourceKind
	// GitHub is the repository of sourceGitHub.
	GitHub githubSource
	// URL is the address Quader fetches: the archive's, without the parameters archive and checksum, which go-getter takes off too; the
	// Git repository's, without its query; the object's of a bucket; the archive endpoint of a Mercurial repository.
	URL string
	// Archive is the type the version's archive is stored as: ArchiveTarGz or ArchiveZip.
	Archive string
	// Packed is the decompressor's key of the archive as it is fetched when it is not stored as it comes: "tar.xz" and "tar.bz2" are
	// stored as tar.gz (Q-TF-110); "" for an archive stored as fetched.
	Packed string
	// SHA256 is the digest a location's checksum=sha256:<hex> gives the archive, which binds the fetch.
	SHA256 []byte
	// Ref is the ref of sourceGit and sourceSSH, "" for the repository's default branch; the revision of sourceHg.
	Ref string
	// Dir is the subdirectory of the module, "" for the archive's root.
	Dir string
	// Region is the region an S3 request is signed for (sourceS3).
	Region string
	// Cleartext is true for a source fetched over HTTP without TLS (Q-TF-109).
	Cleartext bool
	// Secret is what the location itself gives as a credential (Q-TF-108): used for the fetch of this one location, never stored.
	Secret sourceSecret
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

// archiveTypeOf is the type Quader stores an archive of a decompressor's key as, and the key of the packing it transcodes from ("" for
// one stored as fetched); stored is "" for a type it does not read, and known false for a key no decompressor has. A single file of gz,
// bz2 or xz is no module: go-getter's decompressors of these keys refuse to unpack into a directory (decompress_gzip.go of v1.8.10).
func archiveTypeOf(key string) (stored, packed string, known bool) {
	switch key {
	case "tar.gz", "tgz":
		return ArchiveTarGz, "", true
	case "zip":
		return ArchiveZip, "", true
	case "tar.xz", "txz":
		return ArchiveTarGz, packedXz, true
	case "tar.bz2", "tbz2", "tar.tbz2":
		return ArchiveTarGz, packedBzip2, true
	}
	return "", "", slices.Contains(archiveSuffixes(), key)
}

// The packings Quader transcodes into tar.gz as an archive arrives (Q-TF-110).
const (
	packedXz    = "tar.xz"
	packedBzip2 = "tar.bz2"
)

// maxGitPath bounds the path of a Git repository's address.
const maxGitPath = 1024

// parseModuleSource is parseUpstreamSource for a location that is not fetched here, as a stored one without its credential.
func parseModuleSource(loc string) moduleSource { return parseUpstreamSource(loc, nil) }

// sentInCleartext reports whether the credential of a source reached over HTTP is sent (Q-TF-109): only one in the address's query, and
// only on the origin of the remote's own upstream up where that is reached over HTTP, where the remote's own credential goes too.
func sentInCleartext(src moduleSource, up *url.URL) bool {
	s := src.Secret
	s.Query = false
	u, err := url.Parse(src.URL)
	return err == nil && s.empty() && up != nil && strings.EqualFold(up.Scheme, "http") && strings.EqualFold(u.Scheme, "http") &&
		strings.EqualFold(u.Hostname(), up.Hostname()) && httpPort(u) == httpPort(up)
}

// httpPort is the port of an http:// address.
func httpPort(u *url.URL) string { return cmp.Or(u.Port(), "80") }

// parseUpstreamSource reads a location of the download answer of the upstream up (Q-TF-100): the forms both clients' detection makes of a
// shorthand, then the getter a forced prefix or the scheme names.
func parseUpstreamSource(loc string, up *url.URL) moduleSource {
	if g, ok := parseGitHubLocation(loc); ok {
		return moduleSource{Kind: sourceGitHub, GitHub: g, Archive: ArchiveTarGz, Dir: g.Dir}
	}
	forced, rest := forcedGetter(loc)
	if forced == "" && !strings.Contains(rest, "://") {
		// A shorthand, read by the detectors both clients share in their order (Terraform's moduleaddrs detectors, OpenTofu's
		// goGetterDetectors): GitHub, Git's SCP-like SSH address, Bitbucket, GCS, S3; a path is a file address.
		addr, ok := detectShorthand(rest)
		if !ok {
			return refusedSource("The location " + quoteLocation(loc) + " is a local path or a shorthand no client reads as a remote " +
				"address, which Quader does not fetch: a module of a remote comes from a host.")
		}
		forced, rest = forcedGetter(addr)
	}
	if forced == "file" || strings.HasPrefix(strings.ToLower(rest), "file:") {
		return refusedSource("The location " + quoteLocation(loc) + " is a file on the client's own machine, which Quader cannot fetch.")
	}
	addr, dir := splitSubdir(rest)
	u, err := url.Parse(addr)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return refusedSource("The location " + quoteLocation(loc) + " is no URL Quader can fetch.")
	}
	scheme := strings.ToLower(u.Scheme)
	switch {
	case u.Fragment != "" && forced != "gcs" || strings.Contains(addr, "#") && forced != "gcs":
		return refusedSource("The location " + quoteLocation(loc) + " has a fragment, which no client fetches as written.")
	case dir != "" && !validDirectory(dir):
		return refusedSource("The location " + quoteLocation(loc) + " names the subdirectory " + strconv.Quote(dir) +
			", which the clients would not read as written (a glob, an escape, an empty, \".\" or \"..\" segment).")
	}
	var src moduleSource
	switch {
	case forced == "git" && scheme == "ssh":
		src = sshSource(loc, u)
	case forced == "git" && (scheme == "https" || scheme == "http"):
		src = gitSource(loc, u)
	case forced == "s3":
		src = s3Source(loc, u)
	case forced == "gcs":
		src = gcsSource(loc, u)
	case forced == "hg":
		src = hgSource(loc, u)
	case forced == "" && (scheme == "https" || scheme == "http"):
		src = archiveSource(loc, u)
	case forced != "":
		return refusedSource("The location " + quoteLocation(loc) + " is fetched by go-getter's getter " + strconv.Quote(forced) +
			", which Quader does not speak (it speaks git, s3, gcs, hg and archives over HTTP).")
	default:
		return refusedSource("The location " + quoteLocation(loc) + " has the scheme " + strconv.Quote(scheme) +
			", for which neither client has a getter.")
	}
	if src.Kind == sourceRefused {
		return src
	}
	if src.Cleartext && !src.Secret.empty() && !sentInCleartext(src, up) {
		return refusedSource("The location " + quoteLocation(loc) + " carries a credential over HTTP without TLS, which Quader sends only as a " +
			"parameter of the address, and only to the remote's own upstream where that is reached over HTTP.")
	}
	src.Dir = joinDir(src.Dir, dir)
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
	} else if at := strings.LastIndex(strings.SplitN(addr, "/", 2)[0], "@"); at >= 0 {
		// An SCP-like address (user:password@host:path) keeps its user information before the first "/".
		addr = "…@" + addr[at+1:]
	}
	if found {
		addr += "?…"
	}
	return quote(addr)
}
