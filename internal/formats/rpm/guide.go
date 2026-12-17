package rpm

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the RPM format (R-RPM-025, api-and-ui.md R-UI-049): what a repository of each class is, how dnf and zypper add
// it with its folder and its key, which credential they send, how they install, how a package is uploaded and removed, how the key is
// rotated, and what each answer and each message of the clients means.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	stored := []formats.Class{formats.Local, formats.Virtual}
	secs := []formats.GuideSection{
		{ID: "rpm.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "rpm.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "rpm.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "rpm.configure", Topic: formats.GuideConfigure, Title: "Add the repository with its folder and key", Markdown: guideText("configure")},
		{ID: "rpm.remote.keys", Topic: formats.GuideConfigure, Title: "Which key the client trusts", Classes: remote, Markdown: guideText("keys-remote")},
		{ID: "rpm.authenticate", Topic: formats.GuideAuthenticate, Title: "Which credential dnf and zypper send", Markdown: guideText("authenticate")},
		{ID: "rpm.install", Topic: formats.GuideInstall, Title: "Install a package", Markdown: guideText("install")},
		{ID: "rpm.publish", Topic: formats.GuidePublish, Title: "Upload a package", Classes: stored, Markdown: guideText("publish")},
		{ID: "rpm.maintain", Topic: formats.GuideMaintain, Title: "Delete, attach metadata and rotate the key", Classes: local, Markdown: guideText("maintain")},
		{ID: "rpm.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
	}
	var out []formats.GuideSection
	for _, s := range secs {
		if len(s.Classes) > 0 {
			var kept []formats.Class
			for _, c := range s.Classes {
				if f.Descriptor().Supports(c) {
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

// guideText is the template of one section; a missing file is a defect of the build, which the conformance kit reports as a required
// topic that says nothing.
func guideText(name string) string {
	b, err := guideFiles.ReadFile("guide/" + name + ".md")
	if err != nil {
		return ""
	}
	return string(b)
}
