package oci

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

const referenceDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestR_OCI_060_AReferenceIsReadAsAClientReadsIt(t *testing.T) {
	for text, want := range map[string]formats.Reference{
		"nginx":                                 {Host: "docker.io", Name: "library/nginx", Version: "latest"},
		"nginx:1.27":                            {Host: "docker.io", Name: "library/nginx", Version: "1.27"},
		"bitnami/redis:7.4":                     {Host: "docker.io", Name: "bitnami/redis", Version: "7.4"},
		"index.docker.io/library/redis:7.4":     {Host: "docker.io", Name: "library/redis", Version: "7.4"},
		"registry-1.docker.io/redis":            {Host: "docker.io", Name: "library/redis", Version: "latest"},
		"GHCR.io/acme/web:V1":                   {Host: "ghcr.io", Name: "acme/web", Version: "V1"},
		"quay.io/acme/web@" + referenceDigest:   {Host: "quay.io", Name: "acme/web", Digest: referenceDigest},
		"quay.io/acme/web:1@" + referenceDigest: {Host: "quay.io", Name: "acme/web", Version: "1", Digest: referenceDigest},
		"localhost/acme/web:1":                  {Host: "localhost", Name: "acme/web", Version: "1"},
		"registry.example.com:5000/web:1":       {Host: "registry.example.com:5000", Name: "web", Version: "1"},
		"registry.example.com:443/web:1":        {Host: "registry.example.com", Name: "web", Version: "1"},
		" quader.example.com/p/r/web:1 ":        {Host: "quader.example.com", Name: "p/r/web", Version: "1"},
	} {
		if got, ok := (&Format{}).ReadReference(text); !ok || got != want {
			t.Errorf("ReadReference(%q) = %+v, %v; want %+v", text, got, ok, want)
		}
	}
	for _, text := range []string{
		"", "Acme/Web:1", "acme/web:", "acme/web:a b", "acme/web@sha256:12", "acme/web@", "https://ghcr.io/acme/web:1", "ghcr.io/", "/web",
		"{{ .Values.image }}", "ghcr.io/acme/web:1:2", strings.Repeat("a", maxReferenceBytes+1),
	} {
		if got, ok := (&Format{}).ReadReference(text); ok {
			t.Errorf("ReadReference(%q) = %+v, want it refused", text, got)
		}
	}
}

func TestR_OCI_060_AReferenceIsFoundInARemoteOfItsRegistryAlone(t *testing.T) {
	for _, c := range []struct{ upstream, text, want string }{
		{"https://registry-1.docker.io", "nginx:1.27", "library/nginx"},
		{"https://registry-1.docker.io/", "docker.io/bitnami/redis:7", "bitnami/redis"},
		{"https://registry-1.docker.io/library", "nginx", "nginx"},
		{"https://registry-1.docker.io/bitnami", "bitnami/redis", "redis"},
		{"https://registry-1.docker.io/bitnami", "nginx", ""},
		{"https://registry-1.docker.io/bitnami", "bitnamicharts/redis", ""},
		{"https://ghcr.io", "ghcr.io/acme/web:1", "acme/web"},
		{"https://GHCR.io:443", "ghcr.io/acme/web:1", "acme/web"},
		{"https://ghcr.io", "quay.io/acme/web:1", ""},
		{"https://ghcr.io", "acme/web:1", ""},
		{"https://registry.example.com:5000", "registry.example.com/web", ""},
		{"", "nginx", ""},
	} {
		r, ok := (&Format{}).ReadReference(c.text)
		if !ok {
			t.Fatalf("ReadReference(%q) refused", c.text)
		}
		if got, ok := (&Format{}).ReferencedAt(c.upstream, r); ok != (c.want != "") || (ok && got != c.want) {
			t.Errorf("ReferencedAt(%q, %q) = %q, %v; want %q", c.upstream, c.text, got, ok, c.want)
		}
	}
}
