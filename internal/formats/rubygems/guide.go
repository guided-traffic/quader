package rubygems

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the RubyGems format (R-GEMS-023, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is,
// the Gemfile's source or Bundler's mirror of rubygems.org, where Bundler and gem keep the token and the lines of a CI job, bundle add and
// gem install, gem push with allowed_push_host, yank and delete, Gemfile.lock's checksums, and what each answer means. Every statement
// describes Quader as the requirements define it.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "rubygems.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "rubygems.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "rubygems.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "rubygems.configure", Topic: formats.GuideConfigure, Title: "Point Bundler and gem at the repository", Markdown: guideText("configure")},
		{ID: "rubygems.authenticate", Topic: formats.GuideAuthenticate, Title: "Where Bundler and gem keep the token", Markdown: guideText("authenticate")},
		{ID: "rubygems.install", Topic: formats.GuideInstall, Title: "Install gems", Markdown: guideText("install")},
		{ID: "rubygems.publish", Topic: formats.GuidePublish, Title: "Push a gem", Classes: writable, Markdown: guideText("publish")},
		{ID: "rubygems.maintain", Topic: formats.GuideMaintain, Title: "Yank and delete", Classes: writable, Markdown: guideText("maintain")},
		{ID: "rubygems.lockfiles", Topic: formats.GuideLockfiles, Title: "Gemfile.lock and checksums", Markdown: guideText("lockfiles")},
		{ID: "rubygems.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
