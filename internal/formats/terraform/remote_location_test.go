package terraform

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// TestR_TF_017_NoLocationOutsideQuaderReachesAClient: whatever location the upstream's download answer names, a remote's download answer
// names Quader's archive of the version or refuses the version with terraform_module_source_refused; the upstream's location never
// reaches the client (R-TF-017, the owner's rule of 2026-12-15, Q-TF-100). Unit over the kit's fake upstream; microseconds.
func TestR_TF_017_NoLocationOutsideQuaderReachesAClient(t *testing.T) {
	ctx := context.Background()
	base := "v1/modules/" + moduleUpstreamPkg + "/"
	quader := formattest.DefaultBaseURL + "/api/terraform/it/main/" + base + moduleGitHub + "/"
	for _, loc := range []string{
		moduleGitHubLoc,
		"https://registry.upstream.test/archives/network-1.0.0.tar.gz?sig=x",
		"https://cdn.example.com/network.zip",
		"git::https://git.example.com/acme/network.git?ref=v1.0.0",
		"bitbucket.org/acme/network?ref=v1.0.0",
		"git::ssh://git@git.example.com/acme/network.git?ref=v1.0.0",
		"git@github.com:acme/network.git?ref=v1.0.0",
		"s3::https://s3.amazonaws.com/bucket/network.zip",
		"gcs::https://www.googleapis.com/storage/v1/bucket/network.zip",
		"hg::https://hg.example.com/network",
		"http://cdn.example.com/network.tar.gz",
		"https://user:secret@cdn.example.com/network.tar.gz",
		"https://cdn.example.com/network",
		"https://cdn.example.com/network.tar.xz",
	} {
		m := moduleUpstream()
		m.Docs[LocationPath(moduleUpstreamPkg, moduleGitHub)] = locationDoc(loc)
		h := moduleRemoteHost(m, nil)
		r, _ := h.Serve(ctx, http.MethodGet, base+moduleGitHub+"/download", nil, false)
		got := r.Header().Get("X-Terraform-Get")
		switch {
		case r.Code == http.StatusNoContent && strings.HasPrefix(got, quader+"archive."):
		case r.Code == http.StatusBadGateway && got == "" && strings.Contains(r.Body.String(), "terraform_module_source_refused"):
		default:
			t.Errorf("%s: %d X-Terraform-Get %q %s, want Quader's archive or the refusal", loc, r.Code, got, r.Body)
		}
	}
}

// TestR_TF_017_EveryLocationFormIsFetchedOrRefused: every form of an upstream's location, read as Terraform's and OpenTofu's detection
// and go-getter's client read it, is a GitHub source Quader fetches from codeload.github.com, an HTTPS archive, a Git repository over HTTPS
// at a ref, or refused with the reason the problem names. The address Quader fetches decides who gets the remote's credential: the
// upstream's own host does, every other host is reached only as an extraHosts entry and without it (R-REPO-043). Microseconds.
func TestR_TF_017_EveryLocationFormIsFetchedOrRefused(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	for _, tc := range []struct {
		loc  string
		kind sourceKind
		// url is the address Quader fetches; typ the stored archive's type; ref and dir the Git ref and the module's subdirectory
		url, typ, ref, dir string
		// credential is true for an address on the upstream's host, the only one the remote's credential goes to
		credential bool
		// reason is a part of a refusal's detail
		reason string
	}{
		// GitHub, fetched from codeload.github.com
		{loc: moduleGitHubLoc, kind: sourceGitHub, url: "https://codeload.github.com/acme/terraform-aws-network/tar.gz/" + moduleCommit, typ: ArchiveTarGz},
		// HTTPS archives
		{loc: upstreamOrigin + "/archives/net-1.0.0.tar.gz", kind: sourceArchive, url: upstreamOrigin + "/archives/net-1.0.0.tar.gz", typ: ArchiveTarGz, credential: true},
		{loc: upstreamOrigin + "/archives/net.tgz//modules/vpc", kind: sourceArchive, url: upstreamOrigin + "/archives/net.tgz", typ: ArchiveTarGz, dir: "modules/vpc", credential: true},
		{loc: "https://cdn.example.com/net.zip?X-Amz-Signature=s", kind: sourceArchive, url: "https://cdn.example.com/net.zip?X-Amz-Signature=s", typ: ArchiveZip},
		{loc: "https://cdn.example.com/net?archive=tgz&token=t", kind: sourceArchive, url: "https://cdn.example.com/net?token=t", typ: ArchiveTarGz},
		{
			loc:  "https://cdn.example.com/net.zip?X-Amz-Credential=a%2Fb&checksum=sha256:" + sum + "&X-Amz-Date=1",
			kind: sourceArchive, url: "https://cdn.example.com/net.zip?X-Amz-Credential=a%2Fb&X-Amz-Date=1", typ: ArchiveZip,
		},
		{loc: "https://cdn.example.com/net.tar.gz?checksum=sha256:" + sum, kind: sourceArchive, url: "https://cdn.example.com/net.tar.gz", typ: ArchiveTarGz},
		// GitLab's module registry: a location on its own host with the file route's token and archive=tgz
		{
			loc: upstreamOrigin + "/api/v4/packages/terraform/modules/v1/acme/net/aws/1.0.0/file?token=jwt&archive=tgz", kind: sourceArchive,
			url: upstreamOrigin + "/api/v4/packages/terraform/modules/v1/acme/net/aws/1.0.0/file?token=jwt", typ: ArchiveTarGz, credential: true,
		},
		// Git over HTTPS
		{loc: "git::https://git.example.com/acme/net.git?ref=v1.0.0", kind: sourceGit, url: "https://git.example.com/acme/net.git", typ: ArchiveTarGz, ref: "v1.0.0"},
		{loc: "git::https://git.example.com/acme/net.git//modules/vpc?ref=v1.0.0&depth=1", kind: sourceGit, url: "https://git.example.com/acme/net.git", typ: ArchiveTarGz, ref: "v1.0.0", dir: "modules/vpc"},
		{loc: "git::https://gitlab.com/acme/net.git", kind: sourceGit, url: "https://gitlab.com/acme/net.git", typ: ArchiveTarGz},
		{loc: "git::" + upstreamOrigin + "/acme/net.git?ref=" + moduleCommit, kind: sourceGit, url: upstreamOrigin + "/acme/net.git", typ: ArchiveTarGz, ref: moduleCommit, credential: true},
		{loc: "bitbucket.org/acme/net//vpc?ref=v1", kind: sourceGit, url: "https://bitbucket.org/acme/net.git", typ: ArchiveTarGz, ref: "v1", dir: "vpc"},
		{loc: "github.com/acme/net/modules/vpc?ref=v1&depth=1", kind: sourceGit, url: "https://github.com/acme/net.git", typ: ArchiveTarGz, ref: "v1", dir: "modules/vpc"},
		{loc: "git::https://github.com/acme/net", kind: sourceGit, url: "https://github.com/acme/net", typ: ArchiveTarGz},
		// refused
		{loc: "git::ssh://git@git.example.com/acme/net.git?ref=v1", reason: "not an HTTPS address"},
		{loc: "git@github.com:acme/net.git?ref=v1", reason: "shorthand"},
		{loc: "gitlab.com/acme/net?ref=v1", reason: "shorthand"},
		{loc: "./modules/vpc", reason: "shorthand"},
		{loc: "s3::https://s3.amazonaws.com/bucket/net.zip", reason: `getter "s3"`},
		{loc: "gcs::https://www.googleapis.com/storage/v1/bucket/net.zip", reason: `getter "gcs"`},
		{loc: "hg::https://hg.example.com/net", reason: `getter "hg"`},
		{loc: "http://cdn.example.com/net.tar.gz", reason: "not an HTTPS address"},
		{loc: "git::http://git.example.com/acme/net.git", reason: "not an HTTPS address"},
		{loc: "https://user:secret@cdn.example.com/net.tar.gz", reason: "credentials"},
		{loc: "git::https://user@git.example.com/acme/net.git", reason: "credentials"},
		{loc: "git::https://git.example.com/acme/net.git?ref=v1&sshkey=a2V5", reason: "SSH key"},
		{loc: "git::https://git.example.com/acme/net.git?ref=v1&x=1", reason: `parameter "x"`},
		{loc: "git::https://git.example.com/acme/../net.git?ref=v1", reason: "host or path"},
		{loc: "https://cdn.example.com/net", reason: "names no archive"},
		{loc: "https://cdn.example.com/net.tar.gz?archive=false", reason: "names no archive"},
		{loc: "https://cdn.example.com/net.tar.xz", reason: `type "tar.xz"`},
		{loc: "https://codeload.github.com/acme/net/tar.gz/v1?archive=tgz", reason: "codeload.github.com directly"},
		{loc: "https://cdn.example.com/net.tar.gz?checksum=md5:00", reason: "checksum"},
		{loc: "https://cdn.example.com/net.tar.gz#x", reason: "fragment"},
		{loc: "https://cdn.example.com/net.tar.gz//a/../b", reason: "subdirectory"},
	} {
		src := parseModuleSource(tc.loc)
		if src.Kind != tc.kind {
			t.Errorf("%s: kind %d (%s), want %d", tc.loc, src.Kind, src.Reason, tc.kind)
			continue
		}
		if tc.kind == sourceRefused {
			if !strings.Contains(src.Reason, tc.reason) || strings.Contains(src.Reason, "secret") || strings.Contains(src.Reason, "jwt") {
				t.Errorf("%s: reason %q, want it to name %q and no query or credential", tc.loc, src.Reason, tc.reason)
			}
			continue
		}
		addr := src.URL
		if tc.kind == sourceGitHub {
			addr = src.GitHub.CodeloadURL()
		}
		u, _ := url.Parse(addr)
		if addr != tc.url || src.Archive != tc.typ || src.Ref != tc.ref || src.Dir != tc.dir || (u.Host == "registry.upstream.test") != tc.credential {
			t.Errorf("%s: %s %s ref %q dir %q, want %s %s ref %q dir %q (credential %v)", tc.loc, addr, src.Archive, src.Ref, src.Dir,
				tc.url, tc.typ, tc.ref, tc.dir, tc.credential)
		}
	}
	if src := parseModuleSource("https://cdn.example.com/net.tar.gz?checksum=sha256:" + sum); hex.EncodeToString(src.SHA256) != sum {
		t.Errorf("checksum=sha256: binds %x, want %s", src.SHA256, sum)
	}
}

// TestR_TF_017_TheRequestsOfAModulesSource: the URL map of a version's download answer names where its archive comes from (R-REPO-043),
// and the requests are built from the stored download answer: GET of an HTTPS archive, Git's ls-refs and then the fetch of the commit
// the stored refs name, both a POST of protocol version 2 to the repository's upload-pack; a refused location and a missing answer build
// none. Microseconds.
func TestR_TF_017_TheRequestsOfAModulesSource(t *testing.T) {
	ctx := context.Background()
	const (
		gitLoc = "git::https://git.example.com/acme/net.git?ref=v1.0.0"
		commit = "89abcdef0123456789abcdef0123456789abcdef"
	)
	refs := []byte(`{"refs":[{"name":"refs/tags/v1.0.0","oid":"` + moduleCommit + `","peeled":"` + commit + `"}]}`)
	o := hostOptions()
	o.Class, o.RemoteURL = formats.Remote, upstreamOrigin+"/"
	mem := o.Data.(*memStore)
	h := formattest.NewHost(Format{}, o)
	rc := fillContext(h)
	set := func(docs map[string][]byte) {
		mem.mu.Lock()
		defer mem.mu.Unlock()
		if mem.documents == nil {
			mem.documents = map[string][]byte{}
		}
		for p, d := range docs {
			mem.documents[p] = d
		}
	}
	set(map[string][]byte{
		LocationPath(moduleUpstreamPkg, "1.0.0"): locationDoc("https://cdn.example.com/net.zip//vpc?token=t"),
		LocationPath(moduleUpstreamPkg, "2.0.0"): locationDoc(gitLoc),
		RefsPath(moduleUpstreamPkg, "2.0.0"):     refs,
		LocationPath(moduleUpstreamPkg, "3.0.0"): locationDoc(moduleRefusedLoc),
	})

	pack := "https://git.example.com/acme/net.git/git-upload-pack"
	for _, tc := range []struct {
		path, method, url, body string
		code                    string
	}{
		{path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip), method: http.MethodGet, url: "https://cdn.example.com/net.zip?token=t"},
		{path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz), code: "not_found"},
		{path: RefsPath(moduleUpstreamPkg, "2.0.0"), method: http.MethodPost, url: pack, body: "command=ls-refs"},
		{path: ArchivePath(moduleUpstreamPkg, "2.0.0", ArchiveTarGz), method: http.MethodPost, url: pack, body: "want " + commit},
		{path: ArchivePath(moduleUpstreamPkg, "3.0.0", ArchiveTarGz), code: "terraform_module_source_refused"},
		{path: ArchivePath(moduleUpstreamPkg, "4.0.0", ArchiveTarGz), code: "upstream_error"},
	} {
		s, _ := ParsePath(tc.path)
		req, err := moduleSourceRequest(ctx, rc, s)
		if tc.code != "" {
			if e, ok := errs.As(err); !ok || e.Code != tc.code {
				t.Errorf("%s: %v, want %s", tc.path, err, tc.code)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.path, err)
			continue
		}
		var body []byte
		if req.Body != nil {
			body, _ = io.ReadAll(req.Body)
		}
		if req.Method != tc.method || req.URL.String() != tc.url || !strings.Contains(string(body), tc.body) ||
			(tc.method == http.MethodPost && req.Header.Get("Git-Protocol") != "version=2") {
			t.Errorf("%s: %s %s %q %v, want %s %s with %q", tc.path, req.Method, req.URL, body, req.Header, tc.method, tc.url, tc.body)
		}
	}

	for loc, want := range map[string][]formats.URLMapping{
		"https://cdn.example.com/net.zip//vpc?token=t": {{Path: formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip)}, Upstream: "https://cdn.example.com/net.zip?token=t"}},
		gitLoc: {
			{Path: formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz)}, Upstream: pack},
			{Path: formats.Path{Path: RefsPath(moduleUpstreamPkg, "1.0.0")}, Upstream: pack},
		},
	} {
		p, err := prepareModule(formats.Path{Path: LocationPath(moduleUpstreamPkg, "1.0.0")}, locationDoc(loc))
		if err != nil || !slices.Equal(p.Mappings, want) {
			t.Errorf("%s maps %+v (%v), want %+v", loc, p.Mappings, err, want)
		}
	}
}

// TestR_TF_017_AZipArchiveOfAnHTTPSLocationIsChecked: an HTTPS location's zip is stored as archive.zip and checked as an uploaded zip is
// (R-TF-004): the testdata module passes with the location's subdirectory recorded on it (Q-TF-99), a zip with a symbolic link and a
// tar.gz stored under the zip's name are refused before a byte is stored. Microseconds; archives of testdata, under 2 KiB each.
func TestR_TF_017_AZipArchiveOfAnHTTPSLocationIsChecked(t *testing.T) {
	ctx := context.Background()
	o := hostOptions()
	o.Class, o.RemoteURL = formats.Remote, upstreamOrigin+"/"
	o.Data.(*memStore).documents = map[string][]byte{LocationPath(moduleUpstreamPkg, "1.0.0"): locationDoc("https://cdn.example.com/net.zip//modules/vpc")}
	h := formattest.NewHost(Format{}, o)
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip)}
	for name, ok := range map[string]bool{"module.zip": true, "symlink.zip": false, "module.tar.gz": false} {
		ins, err := (remoteAdapter{}).InspectFill(ctx, fillContext(h), path, formattest.Spool(fixture(name)))
		switch {
		case ok && (err != nil || ins.Payload.(*remoteModuleArchive).archive != ArchiveZip || ins.Properties[rows.PropertySubdirectory] != "modules/vpc"):
			t.Errorf("%s: %v %+v, want it stored as archive.zip with its subdirectory", name, err, ins)
		case !ok && errs.KindOf(err) != errs.UpstreamFailed:
			t.Errorf("%s: %v, want 502", name, err)
		}
	}
}

// TestR_TF_017_AForgesTarGzArchiveOfAnHTTPSLocationIsStored: the archive a forge answers for a tag (`git archive`, as GitLab writes it)
// starts with a PAX global header that names the commit; go-getter passes it over, so it is stored as it arrives, with the location's
// subdirectory recorded (Q-TF-99), and a global header in an archive of the uploads stays refused (R-TF-004). Microseconds; one archive
// of five entries, under 1 KiB.
func TestR_TF_017_AForgesTarGzArchiveOfAnHTTPSLocationIsStored(t *testing.T) {
	ctx := context.Background()
	top := "terraform-aws-network-" + moduleCommit
	o := hostOptions()
	o.Class, o.RemoteURL = formats.Remote, upstreamOrigin+"/"
	o.Data.(*memStore).documents = map[string][]byte{
		LocationPath(moduleUpstreamPkg, "1.0.0"): locationDoc("https://gitlab.example.com/acme/network/-/archive/v1.0.0/network-v1.0.0.tar.gz//" + top),
	}
	h := formattest.NewHost(Format{}, o)
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz)}
	ins, err := (remoteAdapter{}).InspectFill(ctx, fillContext(h), path, formattest.Spool(githubArchive()))
	if err != nil || ins.Payload.(*remoteModuleArchive).archive != ArchiveTarGz || ins.Properties[rows.PropertySubdirectory] != top {
		t.Fatalf("%v %+v, want it stored as archive.tar.gz with its subdirectory", err, ins)
	}
	if _, err := tarNames(ctx, bytes.NewReader(githubArchive()), Format{}.Descriptor().Limits, nil); err == nil {
		t.Errorf("an uploaded archive with a global header: %v, want it refused", err)
	}
}
