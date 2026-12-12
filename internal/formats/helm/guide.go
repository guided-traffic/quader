package helm

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the Helm format (R-HELM-020, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, the one
// URL `helm repo add` takes, where Helm keeps the token, how a chart is installed, how `helm package` and an upload by the push plugin or
// curl publish it (and that `helm push` is an OCI repository's), the deprecation and the delete, and what each answer means. Every
// statement describes Quader as the requirements define it. The format registers all three classes, so every section stands.
func (f *Format) Guide() []formats.GuideSection { return guideSections() }

// guideSections are all the sections.
func guideSections() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "helm.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "helm.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "helm.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "helm.configure", Topic: formats.GuideConfigure, Title: "Add the repository", Markdown: guideText("configure")},
		{ID: "helm.authenticate", Topic: formats.GuideAuthenticate, Title: "Where the client keeps the token", Markdown: guideText("authenticate")},
		{ID: "helm.install", Topic: formats.GuideInstall, Title: "Install charts", Markdown: guideText("install")},
		{ID: "helm.publish", Topic: formats.GuidePublish, Title: "Publish a chart", Classes: writable, Markdown: guideText("publish")},
		{ID: "helm.maintain", Topic: formats.GuideMaintain, Title: "Deprecate and delete", Classes: local, Markdown: guideText("maintain")},
		{ID: "helm.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
	}
}

// guideText is the template of one section; a missing file is a defect of the build, which the kit reports as a required topic that
// says nothing.
func guideText(name string) string {
	b, err := guideFiles.ReadFile("guide/" + name + ".md")
	if err != nil {
		return ""
	}
	return string(b)
}
