package cran

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the CRAN format (R-CRAN-023, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, the
// plain path once (one repository named CRAN over the virtual repository, CRAN and Bioconductor as its members, the organization's
// packages uploaded by CI, renv for reproducible installs), why the token lives in ~/.netrc and the lines of a CI job, renv's download
// method, installs, uploads of source and binary packages, removals, renv's lockfile, what the plain path leaves out and why, and what
// each answer means. Every statement describes Quader as the requirements define it.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "cran.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "cran.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "cran.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "cran.configure", Topic: formats.GuideConfigure, Title: "Name the repository CRAN", Markdown: guideText("configure")},
		{ID: "cran.authenticate", Topic: formats.GuideAuthenticate, Title: "The token in ~/.netrc, and in CI", Markdown: guideText("authenticate")},
		{ID: "cran.install", Topic: formats.GuideInstall, Title: "Install packages", Markdown: guideText("install")},
		{ID: "cran.publish", Topic: formats.GuidePublish, Title: "Upload source and binary packages", Classes: writable, Markdown: guideText("publish")},
		{ID: "cran.maintain", Topic: formats.GuideMaintain, Title: "Delete and restore versions", Classes: local, Markdown: guideText("maintain")},
		{ID: "cran.lockfiles", Topic: formats.GuideLockfiles, Title: "renv's lockfile", Markdown: guideText("lockfiles")},
		{ID: "cran.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
