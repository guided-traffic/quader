package conan

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the Conan format (R-CONAN-025, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, one
// remote first with ConanCenter disabled, the login at conan's prompt and the lines of a CI job with the two variables conan reads, where
// conan keeps the token (H-4347), installs and uploads, removals, lockfiles, and what each answer means.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "conan.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "conan.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "conan.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "conan.configure", Topic: formats.GuideConfigure, Title: "Add the repository as a Conan remote", Markdown: guideText("configure")},
		{ID: "conan.authenticate", Topic: formats.GuideAuthenticate, Title: "Log in, and where Conan keeps the token", Markdown: guideText("authenticate")},
		{ID: "conan.install", Topic: formats.GuideInstall, Title: "Install recipes and binaries", Markdown: guideText("install")},
		{ID: "conan.publish", Topic: formats.GuidePublish, Title: "Upload recipes and binaries", Classes: writable, Markdown: guideText("publish")},
		{ID: "conan.maintain", Topic: formats.GuideMaintain, Title: "Remove revisions", Classes: writable, Markdown: guideText("maintain")},
		{ID: "conan.lockfiles", Topic: formats.GuideLockfiles, Title: "Lockfiles and revisions", Markdown: guideText("lockfiles")},
		{ID: "conan.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
