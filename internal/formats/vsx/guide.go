package vsx

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the format (R-VSX-024, api-and-ui.md R-UI-049): what a remote repository is, where each editor of R-VSX-004 takes
// the gallery from and why VS Code is not offered (R-VSX-005), who may read without a credential (R-VSX-006), installs, and what each
// answer means. The sections branch on the client; the classes local and virtual add theirs with R-VSX-034.
func (f *Format) Guide() []formats.GuideSection {
	remote := []formats.Class{formats.Remote}
	return []formats.GuideSection{
		{ID: "vsx.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "vsx.configure", Topic: formats.GuideConfigure, Title: "Point the editor at the repository", Markdown: guideText("configure")},
		{ID: "vsx.authenticate", Topic: formats.GuideAuthenticate, Title: "Credentials and the public level", Markdown: guideText("authenticate")},
		{ID: "vsx.install", Topic: formats.GuideInstall, Title: "Install extensions", Markdown: guideText("install")},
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
