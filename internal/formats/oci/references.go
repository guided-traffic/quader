package oci

import (
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// How a container client reads an image reference (formats/oci.md R-OCI-060, ADR-938): a Helm chart names its images by them.

var _ formats.ReferenceReader = (*Format)(nil)

// dockerHubName is the host a client's short names stand for; index.docker.io and registry-1.docker.io are the same registry.
const dockerHubName = "docker.io"

// maxReferenceBytes bounds a reference that is read: a host, a name of 255 bytes, a tag and a digest fit.
const maxReferenceBytes = 1024

// ReadReference implements [formats.ReferenceReader] as Docker, containerd and Podman read `[host[:port]/]name[:tag][@digest]`: the first
// component is a host when it holds a dot or a colon or is localhost, an image without one is Docker Hub's, whose names of one component
// stand below library/, and a reference with neither a tag nor a digest is the tag latest. An image's name is lower case: any other is
// refused, as the clients refuse it.
func (*Format) ReadReference(text string) (formats.Reference, bool) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxReferenceBytes {
		return formats.Reference{}, false
	}
	rest, digest, pinned := strings.Cut(text, "@")
	if pinned && !ValidDigest(digest) {
		return formats.Reference{}, false
	}
	r := formats.Reference{Host: dockerHubName, Digest: digest}
	if first, below, ok := strings.Cut(rest, "/"); ok && (strings.ContainsAny(first, ".:") || strings.EqualFold(first, "localhost")) {
		r.Host, rest = registryHost(first), below
	}
	name, tag, tagged := strings.Cut(rest, ":")
	if tagged && !ValidTag(tag) {
		return formats.Reference{}, false
	}
	if !tagged && !pinned {
		tag = "latest"
	}
	if r.Host == dockerHubName && !strings.Contains(name, "/") {
		name = "library/" + name
	}
	if !validName(name) {
		return formats.Reference{}, false
	}
	r.Name, r.Version = name, tag
	return r, true
}

// ReferencedAt implements [formats.ReferenceReader]: the upstream is the reference's registry when their hosts are the same, Docker
// Hub's three hosts being one, and below a namespace prefix of the URL (R-OCI-021) the remote's names are the registry's without it.
func (*Format) ReferencedAt(upstreamURL string, r formats.Reference) (string, bool) {
	u, err := url.Parse(upstreamURL)
	if err != nil || u.Host == "" || registryHost(u.Host) != r.Host {
		return "", false
	}
	prefix := namePrefix(u)
	if prefix == "" {
		return r.Name, true
	}
	name, ok := strings.CutPrefix(r.Name, prefix+"/")
	return name, ok && validName(name)
}

// registryHost is a registry's host as references are compared: lower case, without the port of HTTPS, and one name for Docker Hub.
func registryHost(host string) string {
	host = strings.TrimSuffix(strings.ToLower(host), ":443")
	switch host {
	case "index.docker.io", DockerHubHost:
		return dockerHubName
	}
	return host
}
