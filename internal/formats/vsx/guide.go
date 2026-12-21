package vsx

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the format (R-VSX-024, api-and-ui.md R-UI-049): what a repository of each class is, where each editor of
// R-VSX-004 takes the gallery from and why VS Code is not offered (R-VSX-005), who may read without a credential (R-VSX-006), installs,
// a publish, an unpublish and a copy (R-VSX-027, R-VSX-029), which a virtual hands to its deploy target (R-VSX-032), and what each answer
// means. The sections branch on the client and the class.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "vsx.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "vsx.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "vsx.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "vsx.configure", Topic: formats.GuideConfigure, Title: "Point the editor at the repository", Markdown: guideText("configure")},
		{ID: "vsx.authenticate", Topic: formats.GuideAuthenticate, Title: "Credentials and the public level", Markdown: guideText("authenticate")},
		{ID: "vsx.install", Topic: formats.GuideInstall, Title: "Install extensions", Markdown: guideText("install")},
		{ID: "vsx.publish", Topic: formats.GuidePublish, Title: "Publish extensions", Classes: writable, Markdown: guideText("publish")},
		{ID: "vsx.maintain", Topic: formats.GuideMaintain, Title: "Delete and restore versions", Classes: writable, Markdown: guideText("maintain")},
		{ID: "vsx.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
