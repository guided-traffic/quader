package pypi

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the PyPI format (R-PYPI-020, R-PYPI-022, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository
// is, the two addresses (the repository URL to publish, simple/ below it to install), how pip, uv and Poetry read the index and where each
// keeps the token, how Twine, uv and Poetry publish, the yank and the delete, the hashes of lock files, and what each answer means. Every
// statement describes Quader as the requirements define it.
//
// The sections of a class appear with the class: a section written for a class the format does not register is left out, because the
// kit refuses it (check 8).
func (f *Format) Guide() []formats.GuideSection {
	return supportedOnly(f.Descriptor(), guideSections())
}

// guideSections are all the sections, written for every class the format will have.
func guideSections() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "pypi.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "pypi.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "pypi.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "pypi.configure", Topic: formats.GuideConfigure, Title: "Point the client at the index", Markdown: guideText("configure")},
		{ID: "pypi.authenticate", Topic: formats.GuideAuthenticate, Title: "Where the client keeps the token", Markdown: guideText("authenticate")},
		{ID: "pypi.install", Topic: formats.GuideInstall, Title: "Install packages", Markdown: guideText("install")},
		{ID: "pypi.publish", Topic: formats.GuidePublish, Title: "Publish a package", Classes: writable, Markdown: guideText("publish")},
		{ID: "pypi.maintain", Topic: formats.GuideMaintain, Title: "Yank and delete", Classes: local, Markdown: guideText("maintain")},
		{ID: "pypi.lockfiles", Topic: formats.GuideLockfiles, Title: "Lock files and hashes", Markdown: guideText("lockfiles")},
		{ID: "pypi.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
	}
}

// supportedOnly keeps, of each section, the classes the format registers: the kit refuses a section written for a class the descriptor
// does not list (check 8), and the remote and the virtual class join the descriptor with their adapters.
func supportedOnly(d formats.Descriptor, secs []formats.GuideSection) []formats.GuideSection {
	var out []formats.GuideSection
	for _, s := range secs {
		if len(s.Classes) > 0 {
			var kept []formats.Class
			for _, c := range s.Classes {
				if d.Supports(c) {
					kept = append(kept, c)
				}
			}
			if len(kept) == 0 {
				continue
			}
			s.Classes = kept
		}
		out = append(out, s)
	}
	return out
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
