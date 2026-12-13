package oci

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_AnImageLookupTakesTheReferenceAPullCommandNames: an image's name, and a reference with the preset's or the upstream's
// registry host in front and a tag or a digest behind, read as the name; anything else answers 400 validation_failed on /name. ghcr.io and
// GitLab name their sites' searches and guides.
func TestR_CUR_029_AnImageLookupTakesTheReferenceAPullCommandNames(t *testing.T) {
	base := func(s string) *url.URL { u, _ := url.Parse(s); return u }
	digest := "sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, c := range []struct{ base, in, want string }{
		{"https://ghcr.io/", "stefanprodan/podinfo", "stefanprodan/podinfo"},
		{"https://ghcr.io/", "ghcr.io/stefanprodan/podinfo:6.7.1", "stefanprodan/podinfo"},
		{"https://ghcr.io/", "GHCR.io/StefanProdan/Podinfo@" + digest, "stefanprodan/podinfo"},
		{"https://registry.gitlab.com/", "registry.gitlab.com/gitlab-org/gitlab-runner/gitlab-runner-helper:x86_64-latest", "gitlab-org/gitlab-runner/gitlab-runner-helper"},
		{"https://registry-1.docker.io/", "docker.io/library/nginx:1.27", "library/nginx"},
		{"https://registry.example.com:5000/", "registry.example.com:5000/team/app:1.0", "team/app"},
	} {
		if got, err := lookupImage(base(c.base), c.in); err != nil || got != c.want {
			t.Errorf("lookupImage(%s, %q) = %q, %v; want %q", c.base, c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"Gitlab Runner", "ghcr.io/", "a//b", ":latest"} {
		_, err := lookupImage(base("https://ghcr.io/"), in)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
			t.Errorf("lookupImage(%q) = %v, want 400 validation_failed on /name", in, err)
		}
	}
	for b, want := range map[string]struct {
		guide discover.NameGuide
		sites []discover.SiteSearch
	}{
		"https://ghcr.io/":              {discover.NameGuideGHCR, []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://github.com/search?type=registrypackages", Query: "q"}}},
		"https://registry.gitlab.com/":  {discover.NameGuideGitLab, []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://gitlab.com/explore/projects", Query: "name"}}},
		"https://registry-1.docker.io/": {discover.NameGuideDockerHub, nil},
		"https://quay.io/":              {discover.NameGuideOCIImage, nil},
	} {
		caps, err := (remoteAdapter{}).CatalogueCaps(context.Background(), &canned{base: b})
		if err != nil || caps.Guide != want.guide || !slices.Equal(caps.Sites, want.sites) {
			t.Errorf("the caps of %s = %q %+v, %v; want %q %+v", b, caps.Guide, caps.Sites, err, want.guide, want.sites)
		}
	}
}
