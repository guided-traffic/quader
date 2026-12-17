package apk

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of the apk format (R-APK-021, api-and-ui.md R-UI-049): what a repository of each class is and why a virtual one over
// a local and a remote is the recommended source, why the key is needed and what apk 2.14 does without it (H-4024), how a rotation reaches
// the hosts (R-APK-012), the credential of each client (Q-APK-6, H-4020), the install, the upload and the answers a host may meet.
func (f *Format) Guide() []formats.GuideSection {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.GuideSection{
		{ID: "apk.local.what", Topic: formats.GuideWhat, Title: "What a local repository is", Classes: local, Markdown: guideText("what-local")},
		{ID: "apk.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Classes: remote, Markdown: guideText("what-remote")},
		{ID: "apk.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Classes: virtual, Markdown: guideText("what-virtual")},
		{ID: "apk.configure", Topic: formats.GuideConfigure, Title: "Trust the key and add the repository", Markdown: guideText("configure")},
		{ID: "apk.remote.keys", Topic: formats.GuideConfigure, Title: "Which key the host trusts", Classes: remote, Markdown: guideText("keys-remote")},
		{ID: "apk.authenticate", Topic: formats.GuideAuthenticate, Title: "Which credential apk sends", Clients: []string{ClientAlpine}, Markdown: guideText("authenticate")},
		{ID: "apk.openwrt.authenticate", Topic: formats.GuideAuthenticate, Title: "Which credential apk sends on OpenWrt", Clients: []string{ClientOpenWrt}, Markdown: guideText("authenticate-openwrt")},
		{ID: "apk.install", Topic: formats.GuideInstall, Title: "Install a package", Markdown: guideText("install")},
		{ID: "apk.publish", Topic: formats.GuidePublish, Title: "Upload a package", Classes: writable, Markdown: guideText("publish")},
		{ID: "apk.maintain", Topic: formats.GuideMaintain, Title: "Delete packages and rotate the key", Classes: local, Markdown: guideText("maintain")},
		{ID: "apk.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
	}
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
