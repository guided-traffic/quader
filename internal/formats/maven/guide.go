package maven

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the Maven format (R-MVN-020, R-MVN-030, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository
// is, settings.xml, Gradle's repository block and sbt's files, where each client reads the token, a dependency, a deploy with `mvn
// deploy`, `gradle publish` and `sbt publish`, releases and snapshots in one repository, the delete and the bound of earlier snapshot
// builds, and what each answer means.
// Every statement describes Quader as the requirements define it. The format registers all three classes, so every section stands.
func (f *Format) Guide() []formats.GuideSection { return guideSections() }

// guideSections are all the sections.
func guideSections() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "maven.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "maven.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "maven.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "maven.configure", Topic: formats.GuideConfigure, Title: "Point the build at the repository", Markdown: guideText("configure")},
		{ID: "maven.authenticate", Topic: formats.GuideAuthenticate, Title: "Where the build reads the token", Markdown: guideText("authenticate")},
		{ID: "maven.install", Topic: formats.GuideInstall, Title: "Add dependencies", Markdown: guideText("install")},
		{ID: "maven.publish", Topic: formats.GuidePublish, Title: "Deploy releases and snapshots", Classes: writable, Markdown: guideText("publish")},
		{ID: "maven.maintain", Topic: formats.GuideMaintain, Title: "Delete versions and bound earlier builds", Classes: local, Markdown: guideText("maintain")},
		{ID: "maven.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
