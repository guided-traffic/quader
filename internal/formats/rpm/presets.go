package rpm

import "github.com/guided-traffic/quader/internal/formats/catalog"

// upstreamPresets are the public trees a remote proposes (R-RPM-018, R-REPO-062, Q-RPM-23), Rocky Linux the default: the top of a
// distribution's tree, whose every release, repository and architecture one remote serves (R-RPM-015). Each probes the repomd.xml of
// one root the tree serves today. The descriptor states them once the class remote is registered (package RPM-6); the distributions'
// keys as rpm.upstreamKeys, openSUSE's content host and the hint come with package RPM-7.
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{
			ID: "rocky", DisplayName: "Rocky Linux", URL: "https://dl.rockylinux.org/pub/rocky/", Default: true,
			ProbePath: "10/BaseOS/x86_64/os/repodata/repomd.xml",
		},
		{
			ID: "almalinux", DisplayName: "AlmaLinux", URL: "https://repo.almalinux.org/almalinux/",
			ProbePath: "10/BaseOS/x86_64/os/repodata/repomd.xml",
		},
		{
			ID: "centos-stream", DisplayName: "CentOS Stream", URL: "https://mirror.stream.centos.org/",
			ProbePath: "10-stream/BaseOS/x86_64/os/repodata/repomd.xml",
		},
		{
			ID: "fedora", DisplayName: "Fedora", URL: "https://dl.fedoraproject.org/pub/fedora/linux/",
			ProbePath: "development/rawhide/Everything/x86_64/os/repodata/repomd.xml",
		},
		{
			ID: "epel", DisplayName: "EPEL", URL: "https://dl.fedoraproject.org/pub/epel/",
			ProbePath: "10/Everything/x86_64/repodata/repomd.xml",
		},
		{
			ID: "opensuse", DisplayName: "openSUSE", URL: "https://download.opensuse.org/",
			ProbePath: "tumbleweed/repo/oss/repodata/repomd.xml",
		},
	}
}
