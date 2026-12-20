package pub

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the pub format (R-PUB-025, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, the
// default host of PUB_HOSTED_URL and the two forms of hosted:, where the client keeps a token and the lines of a CI job, pub add and pub
// get, publish_to with pub publish, the retraction, the discontinuation and the deletion, pubspec.lock, and what each answer means. The
// commands are the client's, dart or flutter.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "pub.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "pub.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "pub.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "pub.configure", Topic: formats.GuideConfigure, Title: "Point Dart and Flutter at the repository", Markdown: guideText("configure")},
		{ID: "pub.authenticate", Topic: formats.GuideAuthenticate, Title: "Where Dart and Flutter find the token", Markdown: guideText("authenticate")},
		{ID: "pub.install", Topic: formats.GuideInstall, Title: "Add packages", Markdown: guideText("install")},
		{ID: "pub.publish", Topic: formats.GuidePublish, Title: "Publish a package", Classes: writable, Markdown: guideText("publish")},
		{ID: "pub.maintain", Topic: formats.GuideMaintain, Title: "Retract, discontinue and delete", Classes: writable, Markdown: guideText("maintain")},
		{ID: "pub.lockfiles", Topic: formats.GuideLockfiles, Title: "pubspec.lock and checksums", Markdown: guideText("lockfiles")},
		{ID: "pub.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
