package oci

import (
	"net/url"
	"regexp"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): an image's name, the reference a pull command names, the pull command
// itself as the registry's page offers it, or the address of the image's page on the preset's site. Docker Hub's official images are
// read under library/ (Q-CUR-277); the tag a reference names is the version the lookup shows first (Q-CUR-288).

var _ discover.LookupReader = remoteAdapter{}

// runValued are the flags of docker run and podman run that take a value: the image is the first word after them.
func runValued() []string {
	return []string{
		"-p", "--publish", "-v", "--volume", "-e", "--env", "--env-file", "--name", "--network", "--net", "--entrypoint", "-w", "--workdir",
		"-u", "--user", "--platform", "--mount", "-l", "--label", "--restart", "-m", "--memory", "--cpus", "-h", "--hostname", "--add-host",
		"--device", "--log-driver", "--log-opt", "--pull", "--dns", "--ulimit", "--cap-add", "--cap-drop", "--security-opt", "--tmpfs",
		"--shm-size", "--gpus", "--runtime", "--pid", "--ipc", "--uts", "--cgroupns", "--stop-signal", "--health-cmd", "--label-file",
	}
}

// pullCommands are the commands whose first argument is an image.
func pullCommands() []discover.Command {
	var out []discover.Command
	for _, tool := range []string{"docker", "podman", "nerdctl"} {
		out = append(out,
			discover.Command{Words: tool + " pull", Valued: []string{"--platform", "-a", "--arch", "--os", "--authfile", "--creds"}},
			discover.Command{Words: tool + " image pull", Valued: []string{"--platform"}},
			discover.Command{Words: tool + " run", Valued: runValued()},
			discover.Command{Words: tool + " container run", Valued: runValued()},
		)
	}
	return out
}

// hubPages are Docker Hub's pages whose address names an image.
func hubPages() []discover.SitePage {
	return []discover.SitePage{
		// https://hub.docker.com/_/nginx, an official image; /layers/library/nginx/1.27/… names a tag.
		{Pattern: regexp.MustCompile(`^hub\.docker\.com/_/(?P<name>[^/]+)`)},
		{Pattern: regexp.MustCompile(`^hub\.docker\.com/r/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/tags)?/?$`)},
		{Pattern: regexp.MustCompile(`^hub\.docker\.com/layers/(?P<name>[^/]+)/(?P<name>[^/]+)/(?P<version>[^/]+)`)},
	}
}

// quayPages are Quay's pages whose address names an image.
func quayPages() []discover.SitePage {
	return []discover.SitePage{
		{Pattern: regexp.MustCompile(`^quay\.io/repository/(?P<name>[^/]+)/(?P<name>[^/]+)`)},
	}
}

// ghcrPages are GitHub's pages of a package: GitHub names one by its owner and the image's name, under a repository, a user or an
// organisation.
func ghcrPages() []discover.SitePage {
	return []discover.SitePage{
		{Pattern: regexp.MustCompile(`^github\.com/(?P<name>[^/]+)/[^/]+/pkgs/container/(?P<name>[^/]+)`)},
		{Pattern: regexp.MustCompile(`^github\.com/(?:users|orgs)/(?P<name>[^/]+)/packages/container/(?:package/)?(?P<name>[^/]+)`)},
	}
}

// gitlabPages are a GitLab project's container registry: its first image is named after the project.
func gitlabPages() []discover.SitePage {
	return []discover.SitePage{
		{Pattern: regexp.MustCompile(`^gitlab\.com/(?P<name>[^-][^/]*(?:/[^-][^/]*)*?)(?:/-)?/container_registry(?:/|$)`)},
	}
}

// copiedOf is what the lookup reads of a copied command or page at the upstream base.
func copiedOf(base *url.URL) discover.Copied {
	c := discover.Copied{Commands: pullCommands()}
	switch presetOf(base) {
	case presetDockerHub:
		c.Pages = hubPages()
	case presetQuay:
		c.Pages = quayPages()
	case presetGHCR:
		c.Pages = ghcrPages()
	case presetGitLab:
		c.Pages = gitlabPages()
	}
	return c
}

// ReadLookup implements [discover.LookupReader]: the image a name, a reference, a pull command or the image's page names, under library/
// on Docker Hub; the reference's tag is the version.
func (remoteAdapter) ReadLookup(base *url.URL, text string) (discover.Typed, error) {
	t := copiedOf(base).Read(text)
	image, tag, err := lookupReference(base, t.Name)
	if err != nil {
		return discover.Typed{}, err
	}
	if presetOf(base) == presetDockerHub {
		image = hubName(image)
	}
	if tag == "" {
		tag = t.Version
	}
	return discover.Typed{Name: image, Version: tag}, nil
}
