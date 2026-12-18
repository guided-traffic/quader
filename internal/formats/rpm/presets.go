package rpm

import (
	"encoding/json"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/rpm/keys"
)

// upstreamPresets are the public trees a remote proposes (R-RPM-018, R-REPO-062, Q-RPM-23), Rocky Linux the default: the top of a
// distribution's tree, whose every release, repository and architecture one remote serves (R-RPM-015), on a host that serves every file
// itself (Q-RPM-22, Q-RPM-62). Each probes the repomd.xml of one root the tree serves today. A distribution that signs its repomd.xml
// brings its release keys as rpm.upstreamKeys (Q-RPM-61, Q-RPM-89, the leaf internal/formats/rpm/keys); openSUSE's tree also SUSE's, whose
// keys sign Leap's packages of SUSE Linux Enterprise and the metadata of Leap 15.6's update root of them (Q-RPM-97). Fedora and EPEL sign
// none (H-4001).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{
			ID: "rocky", DisplayName: "Rocky Linux", URL: "https://dl.rockylinux.org/pub/rocky/", Default: true,
			ProbePath: "10/BaseOS/x86_64/os/repodata/repomd.xml", Settings: keySettings(keys.Rocky()),
		},
		{
			ID: "almalinux", DisplayName: "AlmaLinux", URL: "https://repo.almalinux.org/almalinux/",
			ProbePath: "10/BaseOS/x86_64/os/repodata/repomd.xml", Settings: keySettings(keys.AlmaLinux()),
		},
		{
			ID: "centos-stream", DisplayName: "CentOS Stream", URL: "https://mirror.stream.centos.org/",
			ProbePath: "10-stream/BaseOS/x86_64/os/repodata/repomd.xml", Settings: keySettings(keys.CentOS()),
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
			// download.opensuse.org redirects every file but repomd.xml to a mirror near the asker, a host no preset can name; its content
			// host answers every file itself, the same repomd.xml included (Q-RPM-62).
			ID: "opensuse", DisplayName: "openSUSE", URL: "https://downloadcontentcdn.opensuse.org/",
			ProbePath: "tumbleweed/repo/oss/repodata/repomd.xml", Settings: keySettings(slices.Concat(keys.OpenSUSE(), keys.SUSE())),
		},
	}
}

// keySettings is the rpm member a preset carries: its distribution's keys as rpm.upstreamKeys.
func keySettings(armored []byte) json.RawMessage {
	raw, err := json.Marshal(map[string]string{"upstreamKeys": string(armored)})
	if err != nil {
		panic("rpm: the preset's keys do not marshal: " + err.Error())
	}
	return raw
}
