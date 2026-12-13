package gomod

import (
	"embed"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the Go format (R-GO-018, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, the one
// GOPROXY and GONOSUMDB with what the plain path leaves out and why, the token in ~/.netrc and in CI, `go get`, the publish by `git
// archive` and curl, Go's own retractions and deprecations and the delete, and what each answer means. Every statement describes Quader as
// the requirements define it. A section stands for the classes the format registers: the virtual's joins with the class (GO-8).
func (f *Format) Guide() []formats.GuideSection {
	supported := f.Descriptor().Classes
	var out []formats.GuideSection
	for _, s := range guideSections() {
		if len(s.Classes) > 0 {
			s.Classes = slices.DeleteFunc(slices.Clone(s.Classes), func(c formats.Class) bool { return !slices.Contains(supported, c) })
			if len(s.Classes) == 0 {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// guideSections are all the sections.
func guideSections() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "go.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "go.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "go.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "go.configure", Topic: formats.GuideConfigure, Title: "Point the go command at the repository", Markdown: guideText("configure")},
		{ID: "go.authenticate", Topic: formats.GuideAuthenticate, Title: "Where the go command reads the token", Markdown: guideText("authenticate")},
		{ID: "go.install", Topic: formats.GuideInstall, Title: "Add modules", Markdown: guideText("install")},
		{ID: "go.publish", Topic: formats.GuidePublish, Title: "Publish a module version", Classes: writable, Markdown: guideText("publish")},
		{ID: "go.maintain", Topic: formats.GuideMaintain, Title: "Retract, deprecate and delete", Classes: local, Markdown: guideText("maintain")},
		{ID: "go.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
