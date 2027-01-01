package terraform

import (
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
)

// The source forms beyond GitHub's archive (R-TF-017, the owner's decisions of 2026-12-15: "SSH + S3 + GCS", and the credentials, HTTP,
// Mercurial and archive types after them). Each is read as both clients' detection and go-getter v1.8.10's getters read it, and fetched
// by Quader into its own store:
//
//	git::ssh://git@github.com/<path>, git@gitlab.com:<path>, … of GitHub, GitLab, Bitbucket  the same repository over HTTPS (Q-TF-104)
//	git::ssh://<user>@<host>[:<port>]/<path>, <user>@<host>:<path> (user git)               Git over SSH, pinned host keys (Q-TF-105)
//	s3::https://s3[-<region>].amazonaws.com/<bucket>/<key>, <bucket>.s3….amazonaws.com/<key>  the object, signed or anonymous (Q-TF-106)
//	gcs::https://www.googleapis.com/storage/v1/<bucket>/<object>[#<generation>]               the object over the JSON API (Q-TF-107)
//	hg::https://<host>/<path>[?rev=<rev>]                                                     the server's archive of the revision (Q-TF-110)
//	http://…                                                                                  as https://, marked unencrypted (Q-TF-109)
//	user information, token=, sshkey=, aws_access_key_*                                       used for that one fetch (Q-TF-108)

// The hosts whose SSH addresses Quader fetches over HTTPS: their HTTPS and SSH addresses name one repository by the same path
// (GitHub's "About remote repositories", GitLab's ssh_url_to_repo and http_url_to_repo, Bitbucket's "Clone a Git repository").
func sshForges() []string { return []string{"github.com", "gitlab.com", "bitbucket.org"} }

// sourceSecret is what a location gives as a credential (Q-TF-108). It is used for the fetch of that one location and never stored: the
// stored download answer holds the location without it (stripLocationSecrets).
type sourceSecret struct {
	// User is the user information of an HTTP address, sent as Basic credentials to its host alone.
	User *url.Userinfo
	// Query is true when the fetched address carries a credential parameter (token=, a signature), sent as written.
	Query bool
	// SSHKey is the private key of sshkey=, base64 as go-getter reads it.
	SSHKey []byte
	// AWS is the key of aws_access_key_id, aws_access_key_secret and aws_access_token.
	AWS awsKey
}

// awsKey is an access key of AWS.
type awsKey struct{ ID, Secret, Token string }

func (s sourceSecret) empty() bool {
	return s.User == nil && !s.Query && s.SSHKey == nil && s.AWS == (awsKey{})
}

// secretParams are the parameters of a location that carry a credential, compared in lower case: an upstream's token, go-getter's SSH key
// and AWS key, the signatures of a signed address of S3, Google Cloud Storage and Azure, and the download grant of another Quader, which
// opens the archive for whoever holds the address (R-EP-021).
func secretParams() []string {
	return []string{
		"token", "access_token", "private_token", "sshkey", "aws_access_key_id", "aws_access_key_secret", "aws_access_token",
		"sig", "signature", "x-amz-signature", "x-amz-credential", "x-amz-security-token", "x-goog-signature", "x-goog-credential",
		"qdr_exp", "qdr_tid", "qdr_sig",
	}
}

func isSecretParam(name string) bool {
	k, err := url.QueryUnescape(name)
	if err != nil {
		k = name
	}
	k = strings.ToLower(k)
	for _, p := range secretParams() {
		if k == p {
			return true
		}
	}
	return false
}

// stripLocationSecrets is the location as it is stored (Q-TF-108): without the user information of its address (an SSH address keeps
// its user name, which is no secret) and without a credential parameter, everything else as written. had reports whether anything was
// taken off.
func stripLocationSecrets(loc string) (stripped string, had bool) {
	addr, query, hasQuery := strings.Cut(loc, "?")
	if i := strings.Index(addr, "://"); i >= 0 {
		auth := addr[i+3:]
		end := strings.IndexAny(auth, "/#")
		if end < 0 {
			end = len(auth)
		}
		if at := strings.LastIndex(auth[:end], "@"); at >= 0 {
			user := auth[:at]
			scheme := addr[:i]
			if j := strings.LastIndex(scheme, "::"); j >= 0 {
				scheme = scheme[j+2:]
			}
			keep := ""
			if strings.EqualFold(scheme, "ssh") {
				name, _, pw := strings.Cut(user, ":")
				if !pw {
					keep = user + "@"
				} else {
					keep = name + "@"
				}
			}
			if keep != user+"@" {
				addr, had = addr[:i+3]+keep+auth[at+1:], true
			}
		}
	}
	if !hasQuery {
		return addr, had
	}
	var kept []string
	for _, pair := range strings.Split(query, "&") {
		key, _, _ := strings.Cut(pair, "=")
		if key != "" && isSecretParam(key) {
			had = true
			continue
		}
		kept = append(kept, pair)
	}
	if q := strings.Join(kept, "&"); q != "" {
		return addr + "?" + q, had
	}
	return addr, had
}

// detectShorthand is the address both clients' detectors make of a location without a scheme, in their order (Terraform's moduleaddrs
// detectors, OpenTofu's goGetterDetectors over go-getter's): GitHub, Git's SCP-like SSH address with the user git, Bitbucket, GCS, S3.
// ok is false for every other string, which both read as a file path. The subdirectory is split off before and joined after, as
// Terraform's detectRemoteSourceShorthands does.
func detectShorthand(s string) (string, bool) {
	addr, dir := splitSubdir(s)
	path, query, hasQuery := strings.Cut(addr, "?")
	var out string
	switch {
	case strings.HasPrefix(path, githubHost+"/"):
		// Terraform's detectGitHub (OpenTofu's withoutQueryParams around go-getter's GitHubDetector reads the same):
		// github.com/<o>/<r>[/<a>] becomes git::https://github.com/<o>/<r>.git//<a>, the query kept.
		parts := strings.Split(path, "/")
		if len(parts) < 3 {
			return "", false
		}
		out = "git::https://" + strings.Join(parts[:3], "/")
		if !strings.HasSuffix(out, ".git") {
			out += ".git"
		}
		if len(parts) > 3 {
			dir = joinDir(strings.Join(parts[3:], "/"), dir)
		}
	case scpUser(addr) == "git":
		// go-getter's GitDetector and detectSSH: <user>@<host>:<path> becomes git::ssh://git@<host>/<path>, its query re-encoded.
		u, ok := scpAddress(addr)
		if !ok {
			return "", false
		}
		out = "git::" + u.String()
		if dir != "" {
			return withDirectory(out, dir), true
		}
		return out, true
	case strings.HasPrefix(path, "bitbucket.org/"):
		// Terraform's detectBitBucket: bitbucket.org/<path> becomes git::https://bitbucket.org/<path>.git; OpenTofu's go-getter detector
		// asks Bitbucket's API whether the repository is Git or Mercurial, and Bitbucket serves Git alone.
		out = "git::https://" + path
		if !strings.HasSuffix(out, ".git") {
			out += ".git"
		}
	case strings.Contains(addr, ".googleapis.com/"):
		// go-getter's GCSDetector: <host>/storage/<version>/<bucket>/<object> becomes gcs::https://www.googleapis.com/storage/…
		parts := strings.Split(addr, "/")
		if len(parts) < 5 {
			return "", false
		}
		out = "gcs::https://www.googleapis.com/storage/" + parts[2] + "/" + parts[3] + "/" + strings.Join(parts[4:], "/")
		query, hasQuery = "", false
	case strings.Contains(addr, ".amazonaws.com/"):
		u, ok := detectS3(addr)
		if !ok {
			return "", false
		}
		out = "s3::" + u
		query, hasQuery = "", false
	default:
		return "", false
	}
	if dir != "" {
		out += "//" + dir
	}
	if hasQuery {
		out += "?" + query
	}
	return out, true
}

// scpUser is the user of an SCP-like address as go-getter's sshPattern ^(?:([^@]+)@)?([^:]+):/?(.+)$ reads it; "" for none or no match.
func scpUser(s string) string {
	at := strings.IndexByte(s, '@')
	if at <= 0 {
		return ""
	}
	host, path, ok := strings.Cut(s[at+1:], ":")
	if !ok || host == "" || strings.TrimPrefix(path, "/") == "" {
		return ""
	}
	return s[:at]
}

// scpAddress is go-getter's detectSSH: the URL ssh://<user>@<host>/<path>, the query parsed and encoded again.
func scpAddress(s string) (*url.URL, bool) {
	at := strings.IndexByte(s, '@')
	host, path, _ := strings.Cut(s[at+1:], ":")
	path = strings.TrimPrefix(path, "/")
	path, rawQuery, hasQuery := strings.Cut(path, "?")
	u := &url.URL{Scheme: "ssh", User: url.User(s[:at]), Host: host, Path: path}
	if hasQuery {
		q, err := url.ParseQuery(rawQuery)
		if err != nil {
			return nil, false
		}
		u.RawQuery = q.Encode()
	}
	return u, true
}

// detectS3 is go-getter's S3Detector: the path style of <region>.amazonaws.com/<bucket>/…, <bucket>.<region>.amazonaws.com/… and
// <bucket>.s3.<region>.amazonaws.com/…, written as https://….
func detectS3(s string) (string, bool) {
	parts := strings.Split(s, "/")
	if len(parts) < 2 {
		return "", false
	}
	host := strings.Split(parts[0], ".")
	rest := strings.Join(parts[1:], "/")
	switch {
	case len(host) == 3:
		return "https://" + host[0] + ".amazonaws.com/" + rest, true
	case len(host) == 4:
		return "https://" + host[1] + ".amazonaws.com/" + host[0] + "/" + rest, true
	case len(host) == 5 && host[1] == "s3":
		return "https://s3." + host[2] + ".amazonaws.com/" + host[0] + "/" + rest, true
	}
	return "", false
}

// gitSource reads a forced Git address over HTTPS or HTTP: a repository at a ref. go-getter's Git getter takes the parameters ref, depth
// and sshkey off and clones the address with the rest; Quader fetches the tree at the ref, which depth does not change, and refuses every
// other parameter. The user information is the location's credential (Q-TF-108); an SSH key means nothing to an HTTP address.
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
		default:
			return refusedSource("The location " + quoteLocation(loc) + " has the parameter " + strconv.Quote(k) +
				", which Quader does not read: a Git address is fetched at its ref alone.")
		}
	}
	repo := *u
	repo.RawQuery, repo.Fragment, repo.User = "", "", nil
	return moduleSource{
		Kind: sourceGit, URL: repo.String(), Archive: ArchiveTarGz, Ref: q.Get("ref"),
		Cleartext: strings.EqualFold(u.Scheme, "http"), Secret: sourceSecret{User: u.User},
	}
}

// sshSource reads a forced Git address over SSH. One of GitHub, GitLab or Bitbucket is the same repository over HTTPS (Q-TF-104); any
// other host is fetched over SSH with the remote's pinned host keys and private key, or the location's sshkey (Q-TF-105).
func sshSource(loc string, u *url.URL) moduleSource {
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return refusedSource("The location " + quoteLocation(loc) + " names an SSH port that is no number of 1 to 65535.")
		}
	}
	for _, f := range sshForges() {
		if host == f && (port == "" || port == "22") {
			https := &url.URL{Scheme: "https", Host: f, Path: u.Path, RawPath: u.RawPath, RawQuery: u.RawQuery}
			src := gitSource(loc, https)
			src.Secret = sourceSecret{} // an SSH key of the location means nothing to the HTTPS address
			return src
		}
	}
	if !validGitPath(u.EscapedPath()) || !validHost(u.Host) {
		return refusedSource("The location " + quoteLocation(loc) + " names a Git repository whose host or path Quader does not fetch from as written.")
	}
	user := u.User.Username()
	if _, pw := u.User.Password(); pw || user == "" || !plainPath(user, 64) || strings.Contains(user, "/") {
		return refusedSource("The location " + quoteLocation(loc) + " names no SSH user, or one with a password: Quader signs in over SSH " +
			"with a key as a user the address names.")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refusedSource("The location " + quoteLocation(loc) + " has a query that does not parse.")
	}
	var secret sourceSecret
	for k, v := range q {
		switch {
		case k == "ref" && len(v) == 1 && (v[0] == "" || validRef(v[0])):
		case k == "depth" && len(v) == 1:
		case k == "sshkey" && len(v) == 1:
			key, err := base64.StdEncoding.DecodeString(v[0])
			if err != nil || len(key) == 0 || len(key) > maxSSHKeyBytes {
				return refusedSource("The location " + quoteLocation(loc) + " has an sshkey that is no base64 key of at most 16 KiB.")
			}
			secret.SSHKey = key
		default:
			return refusedSource("The location " + quoteLocation(loc) + " has the parameter " + strconv.Quote(k) +
				", which Quader does not read: a Git address is fetched at its ref alone.")
		}
	}
	repo := url.URL{Scheme: "ssh", User: url.User(user), Host: u.Host, Path: u.Path, RawPath: u.RawPath}
	return moduleSource{Kind: sourceSSH, URL: repo.String(), Archive: ArchiveTarGz, Ref: q.Get("ref"), Secret: secret}
}

// maxSSHKeyBytes bounds the private key of a location's sshkey; the remote's own is bounded by its secret field (8 KiB).
const maxSSHKeyBytes = 16 << 10

// locationArchive is the archive type of an address: the parameter archive, else the longest decompressor key the path ends in, as go-getter's
// client tells one. ok is false with the reason for a location Quader does not store.
func locationArchive(loc, path, param string) (stored, packed string, reason string) {
	typ := param
	if typ == "" {
		longest := 0
		for _, k := range archiveSuffixes() {
			if strings.HasSuffix(path, "."+k) && len(k) > longest {
				typ, longest = k, len(k)
			}
		}
	}
	stored, packed, known := archiveTypeOf(typ)
	switch {
	case typ == "" || !known && isFalse(typ):
		return "", "", "The location " + quoteLocation(loc) + " names no archive (a path ending in .tar.gz, .tgz, .tar.xz, .tar.bz2 or " +
			".zip, or the parameter archive): the clients would read yet another location from its answer, or a folder of objects, which " +
			"Quader does not follow."
	case stored == "":
		return "", "", "The location " + quoteLocation(loc) + " names an archive of the type " + strconv.Quote(typ) +
			", which is no module: go-getter unpacks a single compressed file into no directory."
	}
	return stored, packed, ""
}

// checksumOf reads checksum=sha256:<hex>, which binds the fetch; another type is refused.
func checksumOf(loc, c string) ([]byte, string) {
	if c == "" {
		return nil, ""
	}
	hexSum, ok := strings.CutPrefix(c, "sha256:")
	sum, err := hex.DecodeString(hexSum)
	if !ok || err != nil || len(sum) != 32 {
		return nil, "The location " + quoteLocation(loc) + " gives a checksum Quader does not check (it checks sha256:<64 hex digits>)."
	}
	return sum, ""
}

// archiveSource reads an HTTPS or HTTP address of an archive. Without an archive type go-getter's HTTP getter reads another location from
// the answer (X-Terraform-Get or a terraform-get meta tag), which Quader does not follow. The user information is the location's
// credential, and so is a credential parameter, which stays in the address the host expects (Q-TF-108).
func archiveSource(loc string, u *url.URL) moduleSource {
	if !validHost(u.Host) {
		return refusedSource("The location " + quoteLocation(loc) + " names a host Quader does not fetch from as written.")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refusedSource("The location " + quoteLocation(loc) + " has a query that does not parse.")
	}
	stored, packed, why := locationArchive(loc, u.Path, q.Get("archive"))
	if why != "" {
		return refusedSource(why)
	}
	if strings.EqualFold(u.Hostname(), codeloadHost) {
		return refusedSource("The location " + quoteLocation(loc) + " names codeload.github.com directly; Quader reads GitHub's archives " +
			"in their git::https://github.com/<owner>/<repo>?ref=<ref> form only.")
	}
	sum, why := checksumOf(loc, q.Get("checksum"))
	if why != "" {
		return refusedSource(why)
	}
	src := moduleSource{
		Kind: sourceArchive, Archive: stored, Packed: packed, SHA256: sum, Cleartext: strings.EqualFold(u.Scheme, "http"),
		Secret: sourceSecret{User: u.User},
	}
	for k := range q {
		if isSecretParam(k) {
			src.Secret.Query = true
		}
	}
	a := *u
	a.RawQuery, a.Fragment, a.User = withoutParams(u.RawQuery, "archive", "checksum"), "", nil
	src.URL = a.String()
	return src
}

// The DNS suffixes of AWS's partitions whose S3 endpoints Quader addresses as AWS's (go-getter matches endpoints.DefaultPartitions).
func awsSuffixes() []string { return []string{"amazonaws.com.cn", "amazonaws.com"} }

// s3Source reads an s3:: address as go-getter's S3Getter.parseUrl does: on an AWS host the region and the bucket from the host or the
// path, on any other host (an S3-compatible endpoint) the bucket from the path and the region from the parameter region. The object is
// fetched with a GET of S3's REST API, signed with the remote's key or the location's, or anonymous (Q-TF-106). A key without an archive
// type names a folder whose objects go-getter copies one by one, which Quader does not fetch.
func s3Source(loc string, u *url.URL) moduleSource {
	if !validHost(u.Host) {
		return refusedSource("The location " + quoteLocation(loc) + " names a host Quader does not fetch from as written.")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refusedSource("The location " + quoteLocation(loc) + " has a query that does not parse.")
	}
	if q.Has("aws_profile") {
		return refusedSource("The location " + quoteLocation(loc) + " names an AWS profile of the client's own machine, which Quader does not have.")
	}
	var bucket, key, region string
	host := strings.ToLower(u.Host)
	aws := ""
	for _, sfx := range awsSuffixes() {
		if strings.HasSuffix(host, sfx) {
			aws = sfx
			break
		}
	}
	bad := refusedSource("The location " + quoteLocation(loc) + " is no S3 address the clients read (s3::https://s3[-<region>].amazonaws.com/" +
		"<bucket>/<key>, s3::https://<bucket>.s3-<region>.amazonaws.com/<key>, or an endpoint's https://<host>/<bucket>/<key>?region=…).")
	if aws != "" {
		hp := strings.Split(strings.TrimSuffix(host, aws), ".")
		switch len(hp) {
		case 2:
			region = strings.TrimPrefix(strings.TrimPrefix(hp[0], "s3-"), "s3")
			if region == "" {
				region = "us-east-1"
			}
			p := strings.SplitN(u.Path, "/", 3)
			if len(p) < 3 {
				return bad
			}
			bucket, key = p[1], p[2]
		case 3, 4:
			if len(hp) == 3 {
				region = strings.TrimPrefix(strings.TrimPrefix(hp[1], "s3-"), "s3")
			} else {
				region = hp[2]
			}
			p := strings.SplitN(u.Path, "/", 2)
			if region == "" || len(p) < 2 {
				return bad
			}
			bucket, key = hp[0], p[1]
		default:
			return bad
		}
	} else {
		p := strings.SplitN(u.Path, "/", 3)
		if len(p) != 3 {
			return bad
		}
		bucket, key, region = p[1], p[2], q.Get("region")
		if region == "" {
			region = "us-east-1"
		}
	}
	if !validBucket(bucket) || key == "" || len(key) > 1024 || hasControl(key) || !plainPath(region, 64) || strings.Contains(region, "/") {
		return bad
	}
	stored, packed, why := locationArchive(loc, key, q.Get("archive"))
	if why != "" {
		return refusedSource(why)
	}
	sum, why := checksumOf(loc, q.Get("checksum"))
	if why != "" {
		return refusedSource(why)
	}
	obj := &url.URL{Scheme: "https", Path: "/" + key}
	switch {
	case aws != "" && !strings.Contains(bucket, "."):
		obj.Host = bucket + ".s3." + region + "." + aws
	case aws != "":
		// A bucket with a dot fails the TLS name of the virtual host; the path style serves it.
		obj.Host, obj.Path = "s3."+region+"."+aws, "/"+bucket+"/"+key
	default:
		obj.Scheme, obj.Host, obj.Path = strings.ToLower(u.Scheme), u.Host, "/"+bucket+"/"+key
	}
	if v := q.Get("version"); v != "" {
		obj.RawQuery = "versionId=" + url.QueryEscape(v)
	}
	src := moduleSource{
		Kind: sourceS3, URL: obj.String(), Archive: stored, Packed: packed, SHA256: sum, Region: region,
		Cleartext: obj.Scheme == "http",
		Secret:    sourceSecret{AWS: awsKey{ID: q.Get("aws_access_key_id"), Secret: q.Get("aws_access_key_secret"), Token: q.Get("aws_access_token")}},
	}
	return src
}

// validBucket is a bucket name of S3 or Google Cloud Storage: 3 to 63 (GCS: up to 222 with dots) lower-case letters, digits, ".", "-"
// and "_".
func validBucket(s string) bool {
	if len(s) < 3 || len(s) > 222 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// gcsSource reads a gcs:: address as go-getter's GCSGetter.parseURL does: a host *.googleapis.com, the path
// /storage/<version>/<bucket>/<object>, the fragment the object's generation. The object is fetched over the JSON API with alt=media,
// with the remote's service account or anonymous (Q-TF-107).
func gcsSource(loc string, u *url.URL) moduleSource {
	host := strings.ToLower(u.Hostname())
	p := strings.SplitN(u.Path, "/", 5)
	if !strings.HasSuffix(host, ".googleapis.com") || len(strings.Split(host, ".")) != 3 || len(p) != 5 || u.Port() != "" ||
		!validBucket(p[3]) || p[4] == "" || len(p[4]) > 1024 || hasControl(p[4]) {
		return refusedSource("The location " + quoteLocation(loc) + " is no GCS address the clients read " +
			"(gcs::https://www.googleapis.com/storage/v1/<bucket>/<object>).")
	}
	if u.Fragment != "" {
		if _, err := strconv.ParseInt(u.Fragment, 10, 64); err != nil {
			return refusedSource("The location " + quoteLocation(loc) + " names a generation that is no number.")
		}
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refusedSource("The location " + quoteLocation(loc) + " has a query that does not parse.")
	}
	stored, packed, why := locationArchive(loc, p[4], q.Get("archive"))
	if why != "" {
		return refusedSource(why)
	}
	sum, why := checksumOf(loc, q.Get("checksum"))
	if why != "" {
		return refusedSource(why)
	}
	obj := url.URL{
		Scheme: "https", Host: host, Path: "/storage/v1/b/" + p[3] + "/o/" + p[4],
		RawPath: "/storage/v1/b/" + p[3] + "/o/" + url.PathEscape(p[4]), RawQuery: "alt=media",
	}
	if u.Fragment != "" {
		obj.RawQuery += "&generation=" + u.Fragment
	}
	return moduleSource{Kind: sourceGCS, URL: obj.String(), Archive: stored, Packed: packed, SHA256: sum}
}

// hgSource reads an hg:: address: a Mercurial repository at the revision of rev, "default" without one (go-getter's HgGetter runs
// hg update, which after hg clone -U moves to the default branch's head). Quader fetches hgweb's /archive/<rev>.tar.gz, which a server
// offers when its web.allow-archive lists gz (Mercurial's webcommands.archive; 403 otherwise), and stores it without its top directory
// <repo>-<rev>/ and without .hg_archival.txt, the archive's own record (Q-TF-110).
func hgSource(loc string, u *url.URL) moduleSource {
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return refusedSource("The location " + quoteLocation(loc) + " is a Mercurial repository over " + strconv.Quote(scheme) +
			": Quader fetches one through its web server's archive, over HTTPS or HTTP.")
	}
	if !validGitPath(u.EscapedPath()) || !validHost(u.Host) {
		return refusedSource("The location " + quoteLocation(loc) + " names a Mercurial repository whose host or path Quader does not fetch from as written.")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refusedSource("The location " + quoteLocation(loc) + " has a query that does not parse.")
	}
	for k, v := range q {
		if k != "rev" || len(v) != 1 || v[0] != "" && (!validRef(v[0]) || strings.Contains(v[0], "/")) {
			return refusedSource("The location " + quoteLocation(loc) + " has the parameter " + strconv.Quote(k) +
				", which Quader does not read: a Mercurial address is fetched at its rev, a revision without \"/\".")
		}
	}
	rev := q.Get("rev")
	if rev == "" {
		rev = "default"
	}
	a := url.URL{Scheme: scheme, Host: u.Host, Path: strings.TrimSuffix(u.Path, "/") + "/archive/" + rev + ".tar.gz"}
	return moduleSource{
		Kind: sourceHg, URL: a.String(), Archive: ArchiveTarGz, Packed: packedHg, Ref: rev, Cleartext: scheme == "http",
		Secret: sourceSecret{User: u.User},
	}
}

// packedHg marks a Mercurial archive, stored without its top directory and its .hg_archival.txt.
const packedHg = "hg"
