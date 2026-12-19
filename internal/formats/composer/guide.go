package composer

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the Composer format (R-COMPOSER-024, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is,
// the plain path once (one repository over the virtual repository, Packagist disabled, the organization's packages uploaded by CI from
// their tags), where Composer keeps the token and why the setup leaves the other ways out, the lines of a CI job, abandoning and deleting,
// the advisories, composer.lock, and what each answer means. Every statement describes Quader as the requirements define it.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "composer.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "composer.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "composer.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "composer.configure", Topic: formats.GuideConfigure, Title: "Add the repository to composer.json", Markdown: guideText("configure")},
		{ID: "composer.authenticate", Topic: formats.GuideAuthenticate, Title: "Where Composer keeps the token", Markdown: guideText("authenticate")},
		{ID: "composer.install", Topic: formats.GuideInstall, Title: "Require packages", Markdown: guideText("install")},
		{ID: "composer.publish", Topic: formats.GuidePublish, Title: "Upload a version", Classes: writable, Markdown: guideText("publish")},
		{ID: "composer.maintain", Topic: formats.GuideMaintain, Title: "Abandon and delete", Classes: writable, Markdown: guideText("maintain")},
		{ID: "composer.audit", Topic: formats.GuideAudit, Title: "Security advisories", Markdown: guideText("audit")},
		{ID: "composer.lockfiles", Topic: formats.GuideLockfiles, Title: "composer.lock", Markdown: guideText("lockfiles")},
		{ID: "composer.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
