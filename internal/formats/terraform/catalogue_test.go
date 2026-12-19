package terraform

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// lookupUpstream is a registry whose documents are canned by their stored paths; it counts what it is asked.
type lookupUpstream struct {
	base  string
	docs  map[string]string
	reads int
}

func (u *lookupUpstream) Base() *url.URL            { b, _ := url.Parse(u.base); return b }
func (u *lookupUpstream) Settings() json.RawMessage { return nil }
func (u *lookupUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	u.reads++
	return &discover.Response{Status: 404}, nil
}

func (u *lookupUpstream) Document(_ context.Context, p, _ string) ([]byte, bool, error) {
	u.reads++
	d, ok := u.docs[p]
	return []byte(d), ok, nil
}

func (u *lookupUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// registryDocs are the two version lists of the Terraform Registry the lookups read, a few hundred bytes, and the download answers of a
// module's two versions: one on GitHub, one elsewhere.
func registryDocs() map[string]string {
	return map[string]string{
		MirrorVersionsPath("registry.terraform.io/gitlabhq/gitlab"): `{"versions":[` +
			`{"version":"17.11.0","platforms":[{"os":"linux","arch":"amd64"},{"os":"darwin","arch":"arm64"}]},` +
			`{"version":"18.0.0","platforms":[{"os":"linux","arch":"amd64"}]}]}`,
		VersionsDocumentPath("terraform-aws-modules/vpc/aws"):   `{"modules":[{"versions":[{"version":"5.21.0"},{"version":"6.0.1"}]}]}`,
		LocationPath("terraform-aws-modules/vpc/aws", "6.0.1"):  `{"location":"git::https://github.com/terraform-aws-modules/terraform-aws-vpc?ref=v6.0.1"}`,
		LocationPath("terraform-aws-modules/vpc/aws", "5.21.0"): `{"location":"https://modules.example.com/vpc-5.21.0.zip"}`,
	}
}

// TestR_CUR_029_ATerraformLookupTakesTheNamesTheRegistryShows: a provider as <namespace>/<type> is completed with the upstream's host, its
// origin address is read in any case, and a module is looked up through the module protocol's version list, also with the host in front;
// every answer names the package the remote stores. A name of no shape, and one of another registry's host, answers 422 validation_failed on
// /name without a read of the upstream; a well-formed name the upstream lacks is not found.
func TestR_CUR_029_ATerraformLookupTakesTheNamesTheRegistryShows(t *testing.T) {
	ctx := context.Background()
	u := &lookupUpstream{base: "https://registry.terraform.io/", docs: registryDocs()}
	for name, want := range map[string]struct {
		pkg      string
		versions []string
	}{
		"gitlabhq/gitlab":                                     {"registry.terraform.io/gitlabhq/gitlab", []string{"18.0.0", "17.11.0"}},
		"GitLabHQ/GitLab":                                     {"registry.terraform.io/gitlabhq/gitlab", []string{"18.0.0", "17.11.0"}},
		"Registry.Terraform.IO/gitlabhq/gitlab":               {"registry.terraform.io/gitlabhq/gitlab", []string{"18.0.0", "17.11.0"}},
		" terraform-aws-modules/vpc/aws ":                     {"terraform-aws-modules/vpc/aws", []string{"6.0.1", "5.21.0"}},
		"Terraform-AWS-Modules/VPC/AWS":                       {"terraform-aws-modules/vpc/aws", []string{"6.0.1", "5.21.0"}},
		"registry.terraform.io/terraform-aws-modules/vpc/aws": {"terraform-aws-modules/vpc/aws", []string{"6.0.1", "5.21.0"}},
	} {
		p, err := (remoteAdapter{}).Package(ctx, u, name, discover.VersionsRequest{Limit: 10})
		var got []string
		for _, v := range p.Versions {
			got = append(got, v.Version)
		}
		if err != nil || !p.Found || p.Name != want.pkg || !slices.Equal(got, want.versions) {
			t.Errorf("Package(%q) = %q %v found %v, %v; want %q %v", name, p.Name, got, p.Found, err, want.pkg, want.versions)
		}
	}
	if p, err := (remoteAdapter{}).Package(ctx, u, "hashicorp/absent", discover.VersionsRequest{Limit: 10}); err != nil || p.Found {
		t.Errorf("a provider the registry lacks answers found %v, %v; want not found", p.Found, err)
	}
	for _, name := range []string{"gitlab", "gitlabhq/gitlab/extra/part", "registry.opentofu.org/gitlabhq/gitlab", "gitlabhq/git lab", ""} {
		before := u.reads
		_, err := (remoteAdapter{}).Package(ctx, u, name, discover.VersionsRequest{Limit: 10})
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
			t.Errorf("Package(%q) = %v, want 422 validation_failed on /name", name, err)
		}
		if u.reads != before {
			t.Errorf("Package(%q) read the upstream before it refused the shape", name)
		}
	}
}

// TestR_CUR_029_AModuleVersionIsDownloadedByItsStoredArchive: the probe of a module version is the archive a remote stores of it, of the
// type its source gives: tar.gz for a GitHub source, zip for an HTTPS zip; none where the download answer names a source Quader refuses
// (R-TF-017, Q-TF-100) or the upstream does not list the version.
func TestR_CUR_029_AModuleVersionIsDownloadedByItsStoredArchive(t *testing.T) {
	ctx := context.Background()
	u := &lookupUpstream{base: "https://registry.terraform.io/", docs: registryDocs()}
	for ver, typ := range map[string]string{"6.0.1": ArchiveTarGz, "5.21.0": ArchiveZip} {
		p, ok, err := (remoteAdapter{}).VersionProbe(ctx, u, "terraform-aws-modules/vpc/aws", ver)
		want := []formats.Path{{Path: ArchivePath("terraform-aws-modules/vpc/aws", ver, typ)}}
		if err != nil || !ok || p.Name != "terraform-aws-modules/vpc/aws" || !slices.Equal(p.Files, want) {
			t.Errorf("the probe of %s = %+v %v %v, want the archive %v", ver, p, ok, err, want)
		}
	}
	if _, ok, err := (remoteAdapter{}).VersionProbe(ctx, u, "terraform-aws-modules/vpc/aws", "9.9.9"); ok || err != nil {
		t.Errorf("the probe of 9.9.9 = %v %v, want not there", ok, err)
	}
	u.docs[LocationPath("terraform-aws-modules/vpc/aws", "5.21.0")] = `{"location":"./modules/vpc"}`
	if _, ok, err := (remoteAdapter{}).VersionProbe(ctx, u, "terraform-aws-modules/vpc/aws", "5.21.0"); ok || err != nil {
		t.Errorf("the probe of a refused source = %v %v, want not there", ok, err)
	}
	if p, ok, err := (remoteAdapter{}).VersionProbe(ctx, u, "registry.terraform.io/gitlabhq/gitlab", "17.11.0"); !ok || err != nil || len(p.Files) != 2 {
		t.Errorf("the probe of a provider version = %+v %v %v, want its two zips", p, ok, err)
	}
}

// TestR_CUR_029_EachRegistryNamesTheSearchOfItsSite: the Terraform Registry's two searches take the lookup field's text, OpenTofu's
// search none; a registry without a preset names no site, and every repository names the Terraform guide.
func TestR_CUR_029_EachRegistryNamesTheSearchOfItsSite(t *testing.T) {
	for base, want := range map[string][]discover.SiteSearch{
		"https://registry.terraform.io/": {
			{Kind: discover.SiteProviders, URL: "https://registry.terraform.io/search/providers", Query: "q"},
			{Kind: discover.SiteModules, URL: "https://registry.terraform.io/search/modules", Query: "q"},
		},
		"https://registry.opentofu.org/": {
			{Kind: discover.SiteProviders, URL: "https://search.opentofu.org/providers"},
			{Kind: discover.SiteModules, URL: "https://search.opentofu.org/modules"},
		},
		"https://tf.example.com/": nil,
	} {
		caps, err := (remoteAdapter{}).CatalogueCaps(context.Background(), &lookupUpstream{base: base})
		if err != nil || !slices.Equal(caps.Sites, want) || caps.Guide != discover.NameGuideTerraform {
			t.Errorf("the caps of %s name %+v and the guide %q, %v; want %+v and terraform", base, caps.Sites, caps.Guide, err, want)
		}
	}
}

// TestR_CUR_029_ATerraformLookupReadsTheRegistrysPageAndAConfigurationsSource: the pages of both registries, the source and version of a
// configuration and a provider's type alone, read in the namespace hashicorp as a configuration without a source is, name the package
// the remote stores and the version they pin; an address of another site is the shape error.
func TestR_CUR_029_ATerraformLookupReadsTheRegistrysPageAndAConfigurationsSource(t *testing.T) {
	tf, _ := url.Parse("https://registry.terraform.io/")
	tofu, _ := url.Parse("https://registry.opentofu.org/")
	for _, c := range []struct {
		base              *url.URL
		in, name, version string
	}{
		{tf, "aws", "registry.terraform.io/hashicorp/aws", ""},
		{tofu, "aws", "registry.opentofu.org/hashicorp/aws", ""},
		{tf, "https://registry.terraform.io/providers/hashicorp/aws/latest", "registry.terraform.io/hashicorp/aws", ""},
		{tf, "https://registry.terraform.io/providers/hashicorp/aws/5.80.0/docs", "registry.terraform.io/hashicorp/aws", "5.80.0"},
		{tf, "https://registry.terraform.io/modules/terraform-aws-modules/vpc/aws/latest", "terraform-aws-modules/vpc/aws", ""},
		{tofu, "https://search.opentofu.org/provider/hashicorp/aws/v5.80.0", "registry.opentofu.org/hashicorp/aws", "5.80.0"},
		{tofu, "https://search.opentofu.org/module/terraform-aws-modules/vpc/aws/latest", "terraform-aws-modules/vpc/aws", ""},
		{tf, `source = "hashicorp/aws"`, "registry.terraform.io/hashicorp/aws", ""},
		{tf, "aws = {\n  source  = \"hashicorp/aws\"\n  version = \"5.80.0\"\n}", "registry.terraform.io/hashicorp/aws", "5.80.0"},
		{tf, "aws = {\n  source  = \"hashicorp/aws\"\n  version = \"~> 5.0\"\n}", "registry.terraform.io/hashicorp/aws", ""},
		{tf, `source = "terraform-aws-modules/vpc/aws//modules/vpc-endpoints"`, "terraform-aws-modules/vpc/aws", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(c.base, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%s, %q) = %+v, %v; want %s %q", c.base, c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"https://github.com/hashicorp/terraform-provider-aws", "HashiCorp AWS"} {
		if _, err := (remoteAdapter{}).ReadLookup(tf, in); err == nil {
			t.Errorf("ReadLookup(%q) read a package; want the shape error", in)
		}
	}
}
