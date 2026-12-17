package cargo

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the Cargo format (R-CARGO-022, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, the
// plain path once (one registry over the virtual repository, crates-io replaced by it, the organization's crates with `registry =`,
// `cargo publish --registry`), where Cargo keeps the token and the providers that keep it better, the lines of a CI job, yank and
// delete, Cargo.lock, and what each answer means. Every statement describes Quader as the requirements define it.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "cargo.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "cargo.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "cargo.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "cargo.configure", Topic: formats.GuideConfigure, Title: "Point Cargo at the repository", Markdown: guideText("configure")},
		{ID: "cargo.authenticate", Topic: formats.GuideAuthenticate, Title: "Where Cargo keeps the token", Markdown: guideText("authenticate")},
		{ID: "cargo.install", Topic: formats.GuideInstall, Title: "Add crates", Markdown: guideText("install")},
		{ID: "cargo.publish", Topic: formats.GuidePublish, Title: "Publish a crate", Classes: writable, Markdown: guideText("publish")},
		{ID: "cargo.maintain", Topic: formats.GuideMaintain, Title: "Yank and delete", Classes: writable, Markdown: guideText("maintain")},
		{ID: "cargo.lockfiles", Topic: formats.GuideLockfiles, Title: "Cargo.lock and checksums", Markdown: guideText("lockfiles")},
		{ID: "cargo.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
