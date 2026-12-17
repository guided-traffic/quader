package conda

import (
	"embed"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the conda format (R-CONDA-021, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is and
// what a channel and its subdirs are, the configuration of each client with what the plain path leaves out and why, the token in
// ~/.netrc and in CI, the install and the check of the setup (`conda config --show-sources`, `conda search -c`), the publish by curl,
// the delete, and what each answer means; the reason a project keyed "t" cannot serve conda (H-4040). Every statement describes Quader
// as the requirements define it.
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
		{ID: "conda.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "conda.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "conda.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "conda.configure", Topic: formats.GuideConfigure, Title: "Point the client at the channel", Markdown: guideText("configure")},
		{ID: "conda.authenticate", Topic: formats.GuideAuthenticate, Title: "Where the client reads the token", Markdown: guideText("authenticate")},
		{ID: "conda.install", Topic: formats.GuideInstall, Title: "Install packages", Markdown: guideText("install")},
		{ID: "conda.publish", Topic: formats.GuidePublish, Title: "Publish a package file", Classes: writable, Markdown: guideText("publish")},
		{ID: "conda.maintain", Topic: formats.GuideMaintain, Title: "Delete and replace", Classes: local, Markdown: guideText("maintain")},
		{ID: "conda.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
