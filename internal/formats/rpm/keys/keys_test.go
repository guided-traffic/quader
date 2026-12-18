package keys

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

// TestR_RPM_017_TheKeysOfThePresets holds the release keys the RPM presets carry (R-RPM-017, R-RPM-018, Q-RPM-61): each set parses as a
// remote's rpm.upstreamKeys and as strictly as an administrator's keys (no expired, revoked or weak key, no secret material), holds
// exactly the keys whose fingerprints are pinned here, and no key is within 90 days of its expiry, so a release ships a distribution's
// newer key before its remotes stop verifying. The fingerprints are those of rockylinux.org/keys, almalinux.org/security,
// www.centos.org/keys, openSUSE's build key package and SUSE's keys page (docs/developer/rpm.md, The presets' keys). Milliseconds, the
// embedded files only.
func TestR_RPM_017_TheKeysOfThePresets(t *testing.T) {
	const warnBefore = 90 * 24 * time.Hour
	now := time.Now()
	for _, tc := range []struct {
		name    string
		armored []byte
		want    []string
	}{
		{"Rocky Linux", Rocky(), []string{
			"7051C470A929F454CEBE37B715AF5DAC6D745A60", // Rocky Linux 8
			"21CB256AE16FC54C6E652949702D426D350D275D", // Rocky Linux 9
			"FC226859C0860BF0DDB95B085B106C736FEDFC85", // Rocky Linux 10
		}},
		{"AlmaLinux", AlmaLinux(), []string{
			"BC5EDDCADF502C077F1582882AE81E8ACED7258B", // AlmaLinux OS 8 (2023)
			"BF18AC2876178908D6E71267D36CB86CB86B3716", // AlmaLinux OS 9
			"EE6DB7B98F5BF5EDD9DA0DE5DEE5C11CC2A1E572", // AlmaLinux OS 10
		}},
		{"CentOS Stream", CentOS(), []string{
			"99DB70FAE1D7CE227FB6488205B555B38483C65D", // CentOS Official Signing Key
		}},
		{"openSUSE", OpenSUSE(), []string{
			"AD485664E901B867051AB15F35A2F86E29B700A4", // openSUSE Project Signing Key
			"F044C2C507A1262B538AAADD8A49EB0325DB7AE0", // openSUSE:Backports OBS Project (SUSE Linux Enterprise 15)
			"BF3F9A67D3A2FF98A73F5E07488C583D287A0027", // openSUSE Backports for SUSE Linux 16
		}},
		{"SUSE", SUSE(), []string{
			"FEAB502539D846DB2C0961CA70AF9E8139DB7C82", // SuSE Package Signing Key (SUSE Linux Enterprise 12 and 15)
			"7F009157B127B994D5CFBE76F74F09BC3FA1D6CE", // SUSE Package Signing Key (SUSE Linux Enterprise 15 since 2023)
			"1C59D66FCD52563A16933DBCFEC28EAF09D9EA69", // SUSE 16 Package Signing Key
		}},
	} {
		t.Run("R-RPM-017 "+tc.name, func(t *testing.T) {
			certs, err := openpgp.ParseCertificates(tc.armored, now, openpgp.Limits{})
			if err != nil {
				t.Fatalf("the keys do not parse as an administrator's rpm.upstreamKeys: %v", err)
			}
			if stored, err := openpgp.ParseStoredCertificates(tc.armored, openpgp.Limits{}); err != nil || len(stored) != len(certs) {
				t.Fatalf("a remote reads %d keys (%v), want %d", len(stored), err, len(certs))
			}
			var got []string
			for _, c := range certs {
				got = append(got, c.Fingerprint)
				if !c.Expires.IsZero() && c.Expires.Sub(now) < warnBefore {
					t.Errorf("%s (%s) expires on %s, within 90 days: ship the distribution's newer key", c.Fingerprint, c.UserID,
						c.Expires.Format(time.DateOnly))
				}
			}
			slices.Sort(got)
			if want := slices.Sorted(slices.Values(tc.want)); !slices.Equal(got, want) {
				t.Errorf("fingerprints\n got %v\nwant %v", got, want)
			}
		})
	}
}

// TestR_RPM_017_OpenSUSEsKeyVerifiesItsVersion3Signature: the preset opensuse's key verifies the repomd.xml of Leap 15.6 as openSUSE
// serves it, with the version 3 signature openSUSE's signer makes (RSA, SHA-512), through the check a remote runs (R-RPM-017, Q-RPM-89);
// a changed byte does not verify. The verification is judged a day after the signature, so the test does not depend on the date. Unit,
// milliseconds, testdata/leap-15.6-repomd.xml (11,381 bytes) and its .asc (827 bytes) of downloadcontentcdn.opensuse.org, read on
// 2026-12-18.
func TestR_RPM_017_OpenSUSEsKeyVerifiesItsVersion3Signature(t *testing.T) {
	md, err := os.ReadFile(filepath.Join("testdata", "leap-15.6-repomd.xml"))
	if err != nil {
		t.Fatal(err)
	}
	asc, err := os.ReadFile(filepath.Join("testdata", "leap-15.6-repomd.xml.asc"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1718904977, 0).Add(24 * time.Hour) // the signature's creation time, a day later
	certs, err := openpgp.ParseStoredCertificates(OpenSUSE(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if signer, err := openpgp.VerifyDetached(md, asc, certs, now, openpgp.Limits{}); err != nil || signer != "AD485664E901B867051AB15F35A2F86E29B700A4" {
		t.Fatalf("VerifyDetached = %q, %v", signer, err)
	}
	md[len(md)/2] ^= 1
	if _, err := openpgp.VerifyDetached(md, asc, certs, now, openpgp.Limits{}); openpgp.Reason(err) != openpgp.ReasonBadSignature {
		t.Errorf("a changed byte: %v", err)
	}
}
