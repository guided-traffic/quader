package helm

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The text of a lookup (remote-curation.md R-CUR-029, Q-CUR-286): a chart's name, <repository>/<chart> as helm names a chart of a
// repository it added, the command of helm install, upgrade, template, pull or show, and the chart's page on Artifact Hub.

var _ discover.LookupReader = remoteAdapter{}

// helmValued are the flags of helm's commands that take a value; --version names the version.
func helmValued() []string {
	return []string{
		"-n", "--namespace", "-f", "--values", "--set", "--set-string", "--set-file", "--set-json", "--repo", "--kube-context", "--kubeconfig",
		"-o", "--output", "--timeout", "--username", "--password", "--ca-file", "--cert-file", "--key-file", "--description", "--post-renderer",
		"--post-renderer-args", "-d", "--destination", "--untardir", "--name-template", "--api-versions", "-a", "--kube-version", "--wait-for",
	}
}

// lookupTexts are the commands and the pages a person copies that the lookup reads.
func lookupTexts() discover.Copied {
	return discover.Copied{
		Commands: []discover.Command{
			{Words: "helm install", Valued: helmValued(), VersionFlag: "--version", Last: true},
			{Words: "helm upgrade", Valued: helmValued(), VersionFlag: "--version", Last: true},
			{Words: "helm template", Valued: helmValued(), VersionFlag: "--version", Last: true},
			{Words: "helm pull", Valued: helmValued(), VersionFlag: "--version"},
			{Words: "helm fetch", Valued: helmValued(), VersionFlag: "--version"},
			{Words: "helm show values", Valued: helmValued(), VersionFlag: "--version"},
			{Words: "helm show chart", Valued: helmValued(), VersionFlag: "--version"},
			{Words: "helm show readme", Valued: helmValued(), VersionFlag: "--version"},
			{Words: "helm show all", Valued: helmValued(), VersionFlag: "--version"},
			{Words: "helm inspect values", Valued: helmValued(), VersionFlag: "--version"},
		},
		Pages: []discover.SitePage{
			{Pattern: regexp.MustCompile(`^artifacthub\.io/packages/helm/[^/]+/(?P<name>[^/]+)(?:/(?P<version>[^/]+))?`)},
		},
	}
}

// ReadLookup implements [discover.LookupReader]: the chart a text names, without the name of the repository helm added it as, and the
// version --version names.
func (remoteAdapter) ReadLookup(_ *url.URL, text string) (discover.Typed, error) {
	t := lookupTexts().Read(text)
	name := strings.TrimSpace(t.Name)
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:] // prometheus-community/kube-prometheus-stack, oci://registry/charts/x
	}
	if names.Check(name) != nil {
		return discover.Typed{}, formats.NameShapeError("A Helm lookup takes a chart's name, for example kube-prometheus-stack; " +
			"<repository>/<chart>, helm install, upgrade, pull and show and the chart's page on Artifact Hub are read as the chart they name.")
	}
	return discover.Typed{Name: name, Version: discover.Pinned(t.Version)}, nil
}
