package hex

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the Hex format (R-HEX-022, api-and-ui.md R-UI-049): what a local, a remote and a virtual repository is, the
// plain path once (Mix's hexpm set to the repository with its key and without the OAuth exchange, rebar3's global configuration with
// the key's text), why the token lives in HEX_REPOS_KEY and the lines of a CI job, installs, publishes, retirement and revert, the
// lockfiles' checksums, what the plain path leaves out and why, and what each answer means. Every statement describes Quader as the
// requirements define it.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "hex.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "hex.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "hex.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "hex.configure", Topic: formats.GuideConfigure, Title: "Set the repository as hexpm", Markdown: guideText("configure")},
		{ID: "hex.authenticate", Topic: formats.GuideAuthenticate, Title: "The token in HEX_REPOS_KEY, and in CI", Markdown: guideText("authenticate")},
		{ID: "hex.install", Topic: formats.GuideInstall, Title: "Add dependencies", Markdown: guideText("install")},
		{ID: "hex.publish", Topic: formats.GuidePublish, Title: "Publish packages and documentation", Classes: writable, Markdown: guideText("publish")},
		{ID: "hex.maintain", Topic: formats.GuideMaintain, Title: "Retire and revert releases", Classes: local, Markdown: guideText("maintain")},
		{ID: "hex.lockfiles", Topic: formats.GuideLockfiles, Title: "mix.lock and rebar.lock", Markdown: guideText("lockfiles")},
		{ID: "hex.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
