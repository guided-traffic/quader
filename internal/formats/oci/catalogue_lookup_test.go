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

// TestR_CUR_029_AnImageLookupReadsAPullCommandAndTheImagesPage: a pull or run command as the registry's page offers it and the address of
// the image's page on the preset's site read as the image they name, under library/ on Docker Hub, the tag as the version asked; a page of
// another site is no name.
func TestR_CUR_029_AnImageLookupReadsAPullCommandAndTheImagesPage(t *testing.T) {
	base := func(s string) *url.URL { u, _ := url.Parse(s); return u }
	for _, c := range []struct{ base, in, name, version string }{
		{"https://registry-1.docker.io/", "nginx", "library/nginx", ""},
		{"https://registry-1.docker.io/", "Nginx:1.27-Alpine", "library/nginx", "1.27-Alpine"},
		{"https://registry-1.docker.io/", "docker pull nginx", "library/nginx", ""},
		{"https://registry-1.docker.io/", "$ sudo docker run -d -p 8080:80 --name web nginx:1.27-alpine", "library/nginx", "1.27-alpine"},
		{"https://registry-1.docker.io/", "https://hub.docker.com/_/nginx", "library/nginx", ""},
		{"https://registry-1.docker.io/", "https://hub.docker.com/r/bitnami/redis", "bitnami/redis", ""},
		{"https://registry-1.docker.io/", "https://hub.docker.com/layers/library/nginx/1.27/images/sha256-0a1b", "library/nginx", "1.27"},
		{"https://quay.io/", "podman pull quay.io/podman/stable", "podman/stable", ""},
		{"https://quay.io/", "https://quay.io/repository/coreos/etcd?tab=tags", "coreos/etcd", ""},
		{"https://ghcr.io/", "docker pull ghcr.io/home-assistant/home-assistant:stable", "home-assistant/home-assistant", "stable"},
		{"https://ghcr.io/", "https://github.com/stefanprodan/podinfo/pkgs/container/podinfo", "stefanprodan/podinfo", ""},
		{"https://ghcr.io/", "https://github.com/orgs/home-assistant/packages/container/package/home-assistant", "home-assistant/home-assistant", ""},
		{"https://registry.gitlab.com/", "https://gitlab.com/gitlab-org/gitlab-runner/container_registry", "gitlab-org/gitlab-runner", ""},
		{"https://registry.gitlab.com/", "https://gitlab.com/gitlab-org/gitlab-runner/-/container_registry/29383", "gitlab-org/gitlab-runner", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(base(c.base), c.in)
		if err != nil || got.Name != c.name || got.Version != c.version {
			t.Errorf("ReadLookup(%s, %q) = %+v, %v; want %s %q", c.base, c.in, got, err, c.name, c.version)
		}
		if again, err := (remoteAdapter{}).ReadLookup(base(c.base), got.Name); err != nil || again.Name != got.Name {
			t.Errorf("ReadLookup(%s, %q) = %+v, %v; want the name it answered", c.base, got.Name, again, err)
		}
	}
	for _, in := range []string{"https://hub.docker.com/_/nginx", "https://example.com/r/a/b"} {
		if _, err := (remoteAdapter{}).ReadLookup(base("https://quay.io/"), in); err == nil {
			t.Errorf("ReadLookup(quay, %q) read a name; want the shape error", in)
		}
	}
}
