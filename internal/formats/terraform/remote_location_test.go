package terraform

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/bastion/iface"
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
// and go-getter's getters read it, is a GitHub source Quader fetches from codeload.github.com, an archive over HTTPS or HTTP, a Git
// repository over HTTPS, HTTP or SSH at a ref, an object of S3 or Google Cloud Storage, a Mercurial server's archive, or refused with the
// reason the problem names (Q-TF-104 to Q-TF-110). The address Quader fetches decides who gets the remote's credential: the upstream's
// own host does, every other host is reached only as an extraHosts entry and without it (R-REPO-043). Microseconds.
func TestR_TF_017_EveryLocationFormIsFetchedOrRefused(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	for _, tc := range []struct {
		loc  string
		kind sourceKind
		// url is the address Quader fetches; typ the stored archive's type; ref and dir the Git ref and the module's subdirectory
		url, typ, ref, dir string
		// credential is true for an address on the upstream's host, the only one the remote's credential goes to
		credential bool
		// clear marks a fetch without TLS, packed an archive stored as other bytes than fetched, secret a location's own credential
		clear, secret bool
		packed        string
		// reason is a part of a refusal's detail
		reason string
	}{
		// GitHub, fetched from codeload.github.com
		{loc: moduleGitHubLoc, kind: sourceGitHub, url: "https://codeload.github.com/acme/terraform-aws-network/tar.gz/" + moduleCommit, typ: ArchiveTarGz},
		// HTTPS archives
		{loc: upstreamOrigin + "/archives/net-1.0.0.tar.gz", kind: sourceArchive, url: upstreamOrigin + "/archives/net-1.0.0.tar.gz", typ: ArchiveTarGz, credential: true},
		{loc: upstreamOrigin + "/archives/net.tgz//modules/vpc", kind: sourceArchive, url: upstreamOrigin + "/archives/net.tgz", typ: ArchiveTarGz, dir: "modules/vpc", credential: true},
		{loc: "https://cdn.example.com/net.zip?X-Amz-Signature=s", kind: sourceArchive, url: "https://cdn.example.com/net.zip?X-Amz-Signature=s", typ: ArchiveZip, secret: true},
		{loc: "https://cdn.example.com/net?archive=tgz&token=t", kind: sourceArchive, url: "https://cdn.example.com/net?token=t", typ: ArchiveTarGz, secret: true},
		{
			loc:  "https://cdn.example.com/net.zip?X-Amz-Credential=a%2Fb&checksum=sha256:" + sum + "&X-Amz-Date=1",
			kind: sourceArchive, url: "https://cdn.example.com/net.zip?X-Amz-Credential=a%2Fb&X-Amz-Date=1", typ: ArchiveZip, secret: true,
		},
		{loc: "https://cdn.example.com/net.tar.gz?checksum=sha256:" + sum, kind: sourceArchive, url: "https://cdn.example.com/net.tar.gz", typ: ArchiveTarGz},
		// GitLab's module registry: a location on its own host with the file route's token and archive=tgz
		{
			loc: upstreamOrigin + "/api/v4/packages/terraform/modules/v1/acme/net/aws/1.0.0/file?token=jwt&archive=tgz", kind: sourceArchive,
			url: upstreamOrigin + "/api/v4/packages/terraform/modules/v1/acme/net/aws/1.0.0/file?token=jwt", typ: ArchiveTarGz, credential: true, secret: true,
		},
		// the archive types of go-getter's decompressors that hold a directory (Q-TF-110)
		{loc: "https://cdn.example.com/net.tar.xz", kind: sourceArchive, url: "https://cdn.example.com/net.tar.xz", typ: ArchiveTarGz, packed: packedXz},
		{loc: "https://cdn.example.com/net.txz", kind: sourceArchive, url: "https://cdn.example.com/net.txz", typ: ArchiveTarGz, packed: packedXz},
		{loc: "https://cdn.example.com/net.tbz2", kind: sourceArchive, url: "https://cdn.example.com/net.tbz2", typ: ArchiveTarGz, packed: packedBzip2},
		{loc: "https://cdn.example.com/net?archive=tar.bz2", kind: sourceArchive, url: "https://cdn.example.com/net", typ: ArchiveTarGz, packed: packedBzip2},
		// HTTP without TLS (Q-TF-109) and a location's own credential (Q-TF-108)
		{loc: "http://cdn.example.com/net.tar.gz", kind: sourceArchive, url: "http://cdn.example.com/net.tar.gz", typ: ArchiveTarGz, clear: true},
		{loc: "https://user:secret@cdn.example.com/net.tar.gz", kind: sourceArchive, url: "https://cdn.example.com/net.tar.gz", typ: ArchiveTarGz, secret: true},
		// Git over HTTPS and HTTP
		{loc: "git::https://git.example.com/acme/net.git?ref=v1.0.0", kind: sourceGit, url: "https://git.example.com/acme/net.git", typ: ArchiveTarGz, ref: "v1.0.0"},
		{loc: "git::https://git.example.com/acme/net.git//modules/vpc?ref=v1.0.0&depth=1", kind: sourceGit, url: "https://git.example.com/acme/net.git", typ: ArchiveTarGz, ref: "v1.0.0", dir: "modules/vpc"},
		{loc: "git::https://gitlab.com/acme/net.git", kind: sourceGit, url: "https://gitlab.com/acme/net.git", typ: ArchiveTarGz},
		{loc: "git::" + upstreamOrigin + "/acme/net.git?ref=" + moduleCommit, kind: sourceGit, url: upstreamOrigin + "/acme/net.git", typ: ArchiveTarGz, ref: moduleCommit, credential: true},
		{loc: "bitbucket.org/acme/net//vpc?ref=v1", kind: sourceGit, url: "https://bitbucket.org/acme/net.git", typ: ArchiveTarGz, ref: "v1", dir: "vpc"},
		{loc: "github.com/acme/net/modules/vpc?ref=v1&depth=1", kind: sourceGit, url: "https://github.com/acme/net.git", typ: ArchiveTarGz, ref: "v1", dir: "modules/vpc"},
		{loc: "git::https://github.com/acme/net", kind: sourceGit, url: "https://github.com/acme/net", typ: ArchiveTarGz},
		{loc: "git::http://git.example.com/acme/net.git", kind: sourceGit, url: "http://git.example.com/acme/net.git", typ: ArchiveTarGz, clear: true},
		{loc: "git::https://user@git.example.com/acme/net.git", kind: sourceGit, url: "https://git.example.com/acme/net.git", typ: ArchiveTarGz, secret: true},
		{loc: "git::https://git.example.com/acme/net.git?ref=v1&sshkey=a2V5", kind: sourceGit, url: "https://git.example.com/acme/net.git", typ: ArchiveTarGz, ref: "v1"},
		// SSH on GitHub, GitLab and Bitbucket: the same repository over HTTPS (Q-TF-104)
		{loc: "git@github.com:acme/net.git?ref=v1", kind: sourceGit, url: "https://github.com/acme/net.git", typ: ArchiveTarGz, ref: "v1"},
		{loc: "git::ssh://git@gitlab.com/acme/group/net.git?ref=v1", kind: sourceGit, url: "https://gitlab.com/acme/group/net.git", typ: ArchiveTarGz, ref: "v1"},
		{loc: "git@bitbucket.org:acme/net.git//vpc?ref=v1", kind: sourceGit, url: "https://bitbucket.org/acme/net.git", typ: ArchiveTarGz, ref: "v1", dir: "vpc"},
		{loc: "git::ssh://git@github.com:22/acme/net.git?sshkey=a2V5", kind: sourceGit, url: "https://github.com/acme/net.git", typ: ArchiveTarGz},
		// SSH on any other host (Q-TF-105)
		{loc: "git::ssh://git@git.example.com/acme/net.git?ref=v1", kind: sourceSSH, url: "ssh://git@git.example.com/acme/net.git", typ: ArchiveTarGz, ref: "v1"},
		{loc: "git@git.example.com:acme/net.git//vpc", kind: sourceSSH, url: "ssh://git@git.example.com/acme/net.git", typ: ArchiveTarGz, dir: "vpc"},
		{loc: "git::ssh://deploy@git.example.com:2222/net.git?sshkey=a2V5", kind: sourceSSH, url: "ssh://deploy@git.example.com:2222/net.git", typ: ArchiveTarGz, secret: true},
		// S3 (Q-TF-106), as go-getter's S3Getter reads its address
		{loc: "s3::https://s3.amazonaws.com/modules/net.zip", kind: sourceS3, url: "https://modules.s3.us-east-1.amazonaws.com/net.zip", typ: ArchiveZip},
		{loc: "s3::https://s3-eu-west-1.amazonaws.com/my.modules/net/v1.tar.gz?version=3", kind: sourceS3, url: "https://s3.eu-west-1.amazonaws.com/my.modules/net/v1.tar.gz?versionId=3", typ: ArchiveTarGz},
		{loc: "s3::https://modules.s3-eu-west-1.amazonaws.com/net.zip//vpc", kind: sourceS3, url: "https://modules.s3.eu-west-1.amazonaws.com/net.zip", typ: ArchiveZip, dir: "vpc"},
		{loc: "s3::https://modules.s3.eu-central-1.amazonaws.com/net.tgz", kind: sourceS3, url: "https://modules.s3.eu-central-1.amazonaws.com/net.tgz", typ: ArchiveTarGz},
		{loc: "modules.s3-eu-west-1.amazonaws.com/net.zip", kind: sourceS3, url: "https://modules.s3.eu-west-1.amazonaws.com/net.zip", typ: ArchiveZip},
		{loc: "s3::https://minio.example.com/modules/net.zip?region=eu-1", kind: sourceS3, url: "https://minio.example.com/modules/net.zip", typ: ArchiveZip},
		{loc: "s3::http://minio.example.com:9000/modules/net.zip", kind: sourceS3, url: "http://minio.example.com:9000/modules/net.zip", typ: ArchiveZip, clear: true},
		{loc: "s3::https://s3.amazonaws.com/modules/net.zip?aws_access_key_id=a&aws_access_key_secret=b", kind: sourceS3, url: "https://modules.s3.us-east-1.amazonaws.com/net.zip", typ: ArchiveZip, secret: true},
		// Google Cloud Storage (Q-TF-107)
		{loc: "gcs::https://www.googleapis.com/storage/v1/modules/net/v1.zip", kind: sourceGCS, url: "https://www.googleapis.com/storage/v1/b/modules/o/net%2Fv1.zip?alt=media", typ: ArchiveZip},
		{loc: "www.googleapis.com/storage/v1/modules/net.tar.gz#17", kind: sourceGCS, url: "https://www.googleapis.com/storage/v1/b/modules/o/net.tar.gz?alt=media&generation=17", typ: ArchiveTarGz},
		// Mercurial through the server's archive (Q-TF-110)
		{loc: "hg::https://hg.example.com/net?rev=v1.0", kind: sourceHg, url: "https://hg.example.com/net/archive/v1.0.tar.gz", typ: ArchiveTarGz, ref: "v1.0", packed: packedHg},
		{loc: "hg::https://hg.example.com/net//vpc", kind: sourceHg, url: "https://hg.example.com/net/archive/default.tar.gz", typ: ArchiveTarGz, ref: "default", dir: "vpc", packed: packedHg},
		// refused
		{loc: "gitlab.com/acme/net?ref=v1", reason: "shorthand"},
		{loc: "./modules/vpc", reason: "shorthand"},
		{loc: "file::/srv/modules/net", reason: "client's own machine"},
		{loc: "svn::https://svn.example.com/net", reason: `getter "svn"`},
		{loc: "git::ssh://git:pw@git.example.com/acme/net.git", reason: "password"},
		{loc: "git::ssh://git@git.example.com:99999/acme/net.git", reason: "port"},
		{loc: "git::ssh://git@git.example.com/acme/net.git?sshkey=!!", reason: "sshkey"},
		{loc: "http://user:secret@cdn.example.com/net.tar.gz", reason: "without TLS"},
		{loc: "git::http://git.example.com/acme/net.git?sshkey=a2V5&ref=v1", reason: "", kind: sourceGit, url: "http://git.example.com/acme/net.git", typ: ArchiveTarGz, ref: "v1", clear: true},
		{loc: "s3::https://s3.amazonaws.com/modules/net.zip?aws_profile=ops", reason: "AWS profile"},
		{loc: "s3::https://s3.amazonaws.com/modules/net", reason: "names no archive"},
		{loc: "s3::https://s3.amazonaws.com/modules", reason: "no S3 address"},
		{loc: "gcs::https://storage.example.com/storage/v1/modules/net.zip", reason: "no GCS address"},
		{loc: "gcs::https://www.googleapis.com/storage/v1/modules/net.zip#latest", reason: "generation"},
		{loc: "hg::ssh://hg.example.com/net", reason: "Mercurial repository over"},
		{loc: "hg::https://hg.example.com/net?rev=a/b", reason: `parameter "rev"`},
		{loc: "git::https://git.example.com/acme/net.git?ref=v1&x=1", reason: `parameter "x"`},
		{loc: "git::https://git.example.com/acme/../net.git?ref=v1", reason: "host or path"},
		{loc: "https://cdn.example.com/net", reason: "names no archive"},
		{loc: "https://cdn.example.com/net.tar.gz?archive=false", reason: "names no archive"},
		{loc: "https://cdn.example.com/net.gz", reason: `type "gz"`},
		{loc: "https://cdn.example.com/net.xz", reason: `type "xz"`},
		{loc: "https://cdn.example.com/net.bz2", reason: `type "bz2"`},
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
		if src.Cleartext != tc.clear || src.Packed != tc.packed || src.Secret.empty() == tc.secret {
			t.Errorf("%s: cleartext %v packed %q secret %+v, want %v %q %v", tc.loc, src.Cleartext, src.Packed, src.Secret, tc.clear, tc.packed, tc.secret)
		}
	}
	if src := parseModuleSource("https://cdn.example.com/net.tar.gz?checksum=sha256:" + sum); hex.EncodeToString(src.SHA256) != sum {
		t.Errorf("checksum=sha256: binds %x, want %s", src.SHA256, sum)
	}
}

// TestR_TF_017_ALocationsCredentialIsNeverStored: the stored download answer holds the location without its user information (an SSH
// address keeps its user name) and without a credential parameter, and says that it left one out (Q-TF-108). Microseconds.
func TestR_TF_017_ALocationsCredentialIsNeverStored(t *testing.T) {
	for loc, want := range map[string]string{
		"https://user:pw@cdn.example.com/net.tar.gz?archive=tgz":                                     "https://cdn.example.com/net.tar.gz?archive=tgz",
		"git::https://tok@git.example.com/acme/net.git//vpc?ref=v1":                                  "git::https://git.example.com/acme/net.git//vpc?ref=v1",
		"git::ssh://git:pw@git.example.com/net.git":                                                  "git::ssh://git@git.example.com/net.git",
		"git::ssh://git@git.example.com/net.git?ref=v1&sshkey=a2V5":                                  "git::ssh://git@git.example.com/net.git?ref=v1",
		"https://cdn.example.com/net.zip?Token=t&checksum=sha256:00":                                 "https://cdn.example.com/net.zip?checksum=sha256:00",
		"s3::https://s3.amazonaws.com/b/n.zip?aws_access_key_id=a&aws_access_key_secret=b&version=2": "s3::https://s3.amazonaws.com/b/n.zip?version=2",
		"https://cdn.example.com/net.zip?X-Amz-Signature=s&X-Amz-Date=1":                             "https://cdn.example.com/net.zip?X-Amz-Date=1",
		"https://quader.example.org/net.zip?qdr_exp=1&qdr_tid=t&qdr_sig=s":                           "https://quader.example.org/net.zip",
		"https://quader.example.org/net.zip?foo=1&qdr_sig=s&bar=2":                                   "https://quader.example.org/net.zip?foo=1&bar=2",
	} {
		got, had := stripLocationSecrets(loc)
		if got != want || !had {
			t.Errorf("%s stored as %s (%v), want %s", loc, got, had, want)
		}
	}
	for _, loc := range []string{"git@github.com:acme/net.git?ref=v1", "git::ssh://git@git.example.com/net.git", moduleGitHubLoc} {
		if got, had := stripLocationSecrets(loc); got != loc || had {
			t.Errorf("%s stored as %s (%v), want it as it is", loc, got, had)
		}
	}
}

// TestR_TF_017_ACredentialOverHTTPGoesToTheUpstreamsOwnOriginAlone: a location with a credential in its query is fetched over HTTP only from
// the scheme, host and port of the remote's own upstream, the fetch is marked unencrypted, and every other location with a credential over
// HTTP is refused (Q-TF-109). Microseconds.
func TestR_TF_017_ACredentialOverHTTPGoesToTheUpstreamsOwnOriginAlone(t *testing.T) {
	o := hostOptions()
	o.Class, o.RemoteURL = formats.Remote, "http://quader.test/"
	rc := fillContext(formattest.NewHost(Format{}, o))
	path := ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip)
	s, _ := ParsePath(path)
	for _, tc := range []struct {
		name, upstream, loc string
		fetched             bool
	}{
		{"the upstream's own origin", "http://quader.test/api/terraform/it/mods/", "http://quader.test/net.zip?qdr_sig=s", true},
		{"the same origin with its port written out", "http://quader.test/", "http://Quader.test:80/net.zip?qdr_sig=s", true},
		{"another host", "http://quader.test/", "http://cdn.example.com/net.zip?qdr_sig=s", false},
		{"another port", "http://quader.test/", "http://quader.test:8080/net.zip?qdr_sig=s", false},
		{"an upstream over HTTPS", "https://quader.test/", "http://quader.test/net.zip?qdr_sig=s", false},
		{"user information", "http://quader.test/", "http://u:p@quader.test/net.zip", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o.Data.(*memStore).documents = map[string][]byte{LocationPath(moduleUpstreamPkg, "1.0.0"): storedLocation(tc.loc)}
			rc.Upstream, _ = url.Parse(tc.upstream)
			ctx := withHeldLocations(context.Background())
			holdLocation(ctx, moduleUpstreamPkg, "1.0.0", tc.loc)
			req, err := moduleSourceRequest(ctx, rc, s)
			if !tc.fetched {
				if e, ok := errs.As(err); !ok || e.Code != errs.CodeTerraformModuleSourceRefused {
					t.Errorf("%v, want %s", err, errs.CodeTerraformModuleSourceRefused)
				}
				return
			}
			if err != nil || req.URL.String() != tc.loc {
				t.Fatalf("%v %v, want a request of %s", req, err, tc.loc)
			}
			if a, _ := formats.SourceAccessOf(req.Context()); !a.Cleartext {
				t.Error("the request is not marked as one over HTTP")
			}
			if _, _, clear, err := remoteModuleRoot(ctx, rc, moduleUpstreamPkg, "1.0.0"); err != nil || !clear {
				t.Errorf("the stored archive is marked unencrypted: %v %v, want it marked", clear, err)
			}
		})
	}
}

// TestR_TF_017_EveryParameterOfADownloadGrantIsACredential: the parameters by which Quader knows a download grant in an address are ones the
// stored location leaves out (R-EP-021, Q-TF-108). Microseconds.
func TestR_TF_017_EveryParameterOfADownloadGrantIsACredential(t *testing.T) {
	for _, name := range []string{downloadgrant.ParamExpires, downloadgrant.ParamToken, downloadgrant.ParamSignature} {
		if !iface.DownloadGrantPresent(name+"=x") || !isSecretParam(name) {
			t.Errorf("%s: a grant's %v, a credential %v; want both", name, iface.DownloadGrantPresent(name+"=x"), isSecretParam(name))
		}
	}
}

// TestR_TF_017_ALocationIsAskedForAgainWhereTheAddressOfTheRemoteSays (Q-REPO-206370): the download answer of a location with a credential
// is asked for again below the modules.v1 of a discovery document of the address the repository has; one of another address names none, and
// the answer is the upstream's failure. Microseconds.
func TestR_TF_017_ALocationIsAskedForAgainWhereTheAddressOfTheRemoteSays(t *testing.T) {
	for _, moved := range []bool{false, true} {
		m := moduleUpstream()
		m.Docs[UpstreamDiscoveryPath] = []byte(`{"modules.v1":"/modules/"}`)
		m.Docs[LocationPath(moduleUpstreamPkg, moduleGitHub)] = []byte(`{"location":"https://cdn.example.com/net.tar.gz","credentials":true}`)
		m.Moved = map[string]bool{UpstreamDiscoveryPath: moved}
		m.Exchanges = func(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{"X-Terraform-Get": {"https://u:p@cdn.example.com/net.tar.gz"}}, Body: http.NoBody}, nil
		}
		h := moduleRemoteHost(m, nil)
		rq, err := h.NewRequest(t.Context(), http.MethodGet, "v1/modules/"+moduleUpstreamPkg+"/"+moduleGitHub+"/download", nil)
		if err != nil {
			t.Fatal(err)
		}
		src, err := moduleSourceOf(t.Context(), h, rq, moduleUpstreamPkg, moduleGitHub)
		asked := slices.ContainsFunc(m.Asked(), func(a string) bool { return strings.HasPrefix(a, "exchange ") })
		switch {
		case !moved && (err != nil || !asked || src.Archive != ArchiveTarGz):
			t.Errorf("a document of the repository's address: %+v, %v, asked again %t", src, err, asked)
		case moved && (errs.KindOf(err) != errs.UpstreamFailed || asked):
			t.Errorf("a document of another address: %v, asked again %t; want the upstream's failure and no request", err, asked)
		}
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
		LocationPath(moduleUpstreamPkg, "5.0.0"): []byte(`{"location":"https://cdn.example.com/net.tar.gz","credentials":true}`),
		LocationPath(moduleUpstreamPkg, "6.0.0"): locationDoc("s3::https://s3-eu-west-1.amazonaws.com/modules/net.tar.xz"),
		LocationPath(moduleUpstreamPkg, "7.0.0"): locationDoc("git::ssh://git@git.example.com/acme/net.git?ref=" + commit),
		LocationPath(moduleUpstreamPkg, "8.0.0"): locationDoc("http://cdn.example.com/net.zip"),
	})
	held := withHeldLocations(ctx)
	holdLocation(held, moduleUpstreamPkg, "5.0.0", "https://u:p@cdn.example.com/net.tar.gz")

	pack := "https://git.example.com/acme/net.git/git-upload-pack"
	for _, tc := range []struct {
		path, method, url, body string
		code                    string
		// held is a request whose gate read the location again; access what the request carries for the remote's client
		held   bool
		access formats.SourceAccess
	}{
		{path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip), method: http.MethodGet, url: "https://cdn.example.com/net.zip?token=t"},
		{path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz), code: "not_found"},
		{path: RefsPath(moduleUpstreamPkg, "2.0.0"), method: http.MethodPost, url: pack, body: "command=ls-refs"},
		{path: ArchivePath(moduleUpstreamPkg, "2.0.0", ArchiveTarGz), method: http.MethodPost, url: pack, body: "want " + commit},
		{path: ArchivePath(moduleUpstreamPkg, "3.0.0", ArchiveTarGz), code: "terraform_module_source_refused"},
		{path: ArchivePath(moduleUpstreamPkg, "4.0.0", ArchiveTarGz), code: "upstream_error"},
		// The replica holds no location for it any more: Quader's own refusal, never the upstream's failure (Q-TF-36010).
		{path: ArchivePath(moduleUpstreamPkg, "5.0.0", ArchiveTarGz), code: "server_busy"},
		{
			path: ArchivePath(moduleUpstreamPkg, "5.0.0", ArchiveTarGz), held: true, method: http.MethodGet, url: "https://cdn.example.com/net.tar.gz",
			access: formats.SourceAccess{Basic: url.UserPassword("u", "p")},
		},
		{
			path: ArchivePath(moduleUpstreamPkg, "6.0.0", ArchiveTarGz), method: http.MethodGet, url: "https://modules.s3.eu-west-1.amazonaws.com/net.tar.xz",
			access: formats.SourceAccess{Sign: formats.SignS3, Region: "eu-west-1", Note: packingNote(moduleSource{Packed: packedXz})},
		},
		{path: ArchivePath(moduleUpstreamPkg, "7.0.0", ArchiveTarGz), method: http.MethodPost, url: "ssh://git@git.example.com/acme/net.git", body: "want " + commit},
		{
			path: ArchivePath(moduleUpstreamPkg, "8.0.0", ArchiveZip), method: http.MethodGet, url: "http://cdn.example.com/net.zip",
			access: formats.SourceAccess{Cleartext: true},
		},
	} {
		s, _ := ParsePath(tc.path)
		rctx := ctx
		if tc.held {
			rctx = held
		}
		req, err := moduleSourceRequest(rctx, rc, s)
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
		got, _ := formats.SourceAccessOf(req.Context())
		if got.Cleartext != tc.access.Cleartext || got.Sign != tc.access.Sign || got.Region != tc.access.Region ||
			!strings.HasPrefix(got.Note, tc.access.Note) || got.Basic.String() != tc.access.Basic.String() {
			t.Errorf("%s: carries %+v, want %+v", tc.path, got, tc.access)
		}
	}

	// A mapping without an address drops the one an earlier location gave the path.
	own := func(archive string) []formats.URLMapping {
		return []formats.URLMapping{{Path: formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", archive)}}, {Path: formats.Path{Path: RefsPath(moduleUpstreamPkg, "1.0.0")}}}
	}
	for loc, want := range map[string][]formats.URLMapping{
		moduleRefusedLoc: nil,
		"https://cdn.example.com/net.zip//vpc?token=t":       own(ArchiveZip),
		"https://cdn.example.com/net.zip//vpc":               {{Path: formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip)}, Upstream: "https://cdn.example.com/net.zip"}},
		"s3::https://s3.amazonaws.com/modules/net.zip":       {{Path: formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip)}, Upstream: "https://modules.s3.us-east-1.amazonaws.com/net.zip"}},
		"hg::https://hg.example.com/net?rev=v1":              {{Path: formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz)}, Upstream: "https://hg.example.com/net/archive/v1.tar.gz"}},
		"git::ssh://git@git.example.com/acme/net.git?ref=v1": own(ArchiveTarGz),
		gitLoc: {
			{Path: formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz)}, Upstream: pack},
			{Path: formats.Path{Path: RefsPath(moduleUpstreamPkg, "1.0.0")}, Upstream: pack},
		},
	} {
		p, err := prepareModule(t.Context(), formats.Path{Path: LocationPath(moduleUpstreamPkg, "1.0.0")}, locationDoc(loc))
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
// subdirectory recorded (Q-TF-99). A global header in an archive of the uploads stays refused (R-TF-004), and so does one that holds
// another record than the comment. Microseconds; two archives under 1 KiB.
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
	other := tarGzRaw(
		tar.Header{Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"path": top + "/x.tf"}},
		tar.Header{Name: top + "/main.tf", Typeflag: tar.TypeReg, Mode: 0o664},
	)
	if _, err := (remoteAdapter{}).InspectFill(ctx, fillContext(h), path, formattest.Spool(other)); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("a global header that holds a path: %v, want 502", err)
	}
}
