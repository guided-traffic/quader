package deb

import (
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

// TestR_REPO_062_TheArchiveKeys holds the archive keys the Debian and Ubuntu presets ship (R-REPO-062, Q-REPO-379): each keyring parses
// as deb.upstreamKeys parses a remote's keys, holds exactly the keys whose fingerprints are pinned here, and no key is within 90 days
// of its expiry, so a release ships a keyring package's newer keys before an archive stops verifying. The fingerprints are those of
// ftp-master.debian.org/keys.html and of keyserver.ubuntu.com (docs/developer/deb.md, The archive keys of the presets).
func TestR_REPO_062_TheArchiveKeys(t *testing.T) {
	const warnBefore = 90 * 24 * time.Hour
	now := time.Now()
	for _, tc := range []struct {
		name    string
		armored string
		want    []string
	}{
		{"debian-archive-keyring 2025.1", debianArchiveKeyring, []string{
			"1F89983E0081FDE018F3CC9673A4F27B8DD47936", // Debian Archive Automatic Signing Key (11/bullseye)
			"AC530D520F2F3269F5E98313A48449044AAD5C5D", // Debian Security Archive Automatic Signing Key (11/bullseye)
			"A4285295FC7B1A81600062A9605C66F00D6C9793", // Debian Stable Release Key (11/bullseye)
			"4D64FEC119C2029067D6E791F8D2585B8783D481", // Debian Stable Release Key (12/bookworm)
			"B8B80B5B623EAB6AD8775C45B7C5D7D6350947F8", // Debian Archive Automatic Signing Key (12/bookworm)
			"05AB90340C0C5E797F44A8C8254CF3B5AEC0A8F0", // Debian Security Archive Automatic Signing Key (12/bookworm)
			"04B54C3CDCA79751B16BC6B5225629DF75B188BD", // Debian Archive Automatic Signing Key (13/trixie)
			"5E04A1E3223A19A20706E20F9904613D4CCE68C6", // Debian Security Archive Automatic Signing Key (13/trixie)
			"41587F7DB8C774BCCF131416762F67A0B2C39DE4", // Debian Stable Release Key (13/trixie)
		}},
		{"ubuntu-keyring 2023.11.28.1", ubuntuArchiveKeyring, []string{
			"790BC7277767219C42C86F933B4FE6ACC0B21F32", // Ubuntu Archive Automatic Signing Key (2012)
			"843938DF228D22F7B3742BC0D94AA3F0EFE21092", // Ubuntu CD Image Automatic Signing Key (2012)
			"F6ECB3762474EDA9D21B7022871920D1991BC93C", // Ubuntu Archive Automatic Signing Key (2018)
		}},
	} {
		t.Run("R-REPO-062 "+tc.name, func(t *testing.T) {
			certs, err := openpgp.ParseCertificates([]byte(tc.armored), now, openpgp.Limits{})
			if err != nil {
				t.Fatalf("the keys do not parse as deb.upstreamKeys: %v", err)
			}
			var got []string
			for _, c := range certs {
				got = append(got, c.Fingerprint)
				if !c.Expires.IsZero() && c.Expires.Sub(now) < warnBefore {
					t.Errorf("%s (%s) expires on %s, within 90 days: ship the keyring package's newer keys", c.Fingerprint, c.UserID,
						c.Expires.Format(time.DateOnly))
				}
			}
			slices.Sort(got)
			want := slices.Sorted(slices.Values(tc.want))
			if !slices.Equal(got, want) {
				t.Errorf("fingerprints\n got %v\nwant %v", got, want)
			}
		})
	}
}

// TestR_REPO_062_TheKeysOfDebiansOldReleases holds the ring of the preset of Debian's archive (Q-DEB-105280), whose keys have ended or end
// unreplaced, so the 90 days of TestR_REPO_062_TheArchiveKeys are not theirs: exactly the keys of 6.0/squeeze to 10/buster pinned here, each
// of 4,096 bits and one that verifies for a remote that accepts expired keys, whatever the day. None is in the ring of a live archive,
// which the connection test offers and the signatures ship as an anchor. Unit, milliseconds, the rings.
func TestR_REPO_062_TheKeysOfDebiansOldReleases(t *testing.T) {
	want := []string{
		"0E4EDE2C7F3E1FC0D033800E64481591B98321F9", // Squeeze Stable Release Key
		"9FED2BCBDCD29CDF762678CBAED4B06F473041FA", // Debian Archive Automatic Signing Key (6.0/squeeze)
		"A1BD8E9D78F7FE5C3E65D8AF8B48AD6246925553", // Debian Archive Automatic Signing Key (7.0/wheezy)
		"ED6D65271AACF0FF15D123036FB2A1C265FFB764", // Wheezy Stable Release Key
		"75DDC3C4A499F1A18CB5F3C8CBF8D6FD518E17E1", // Jessie Stable Release Key
		"126C0D24BD8A2942CC7DF8AC7638D0442B90D010", // Debian Archive Automatic Signing Key (8/jessie)
		"D21169141CECD440F2EB8DDA9D6D8F6BC857C906", // Debian Security Archive Automatic Signing Key (8/jessie)
		"067E3C456BAE240ACEE88F6FEF0F382A1A7B6500", // Debian Stable Release Key (9/stretch)
		"E1CF20DDFFE4B89E802658F1E0B11894F66AEC98", // Debian Archive Automatic Signing Key (9/stretch)
		"6ED6F5CB5FA6FB2F460AE88EEDA0D2388AE22BA9", // Debian Security Archive Automatic Signing Key (9/stretch)
		"6D33866EDD8FFA41C0143AEDDCC9EFBF77E11517", // Debian Stable Release Key (10/buster)
		"80D15823B7FD1561F9F7BCDDDC30D7C23CBBABEE", // Debian Archive Automatic Signing Key (10/buster)
		"5E61B217265DA9807A23C5FF4DFAB270CAA96DFA", // Debian Security Archive Automatic Signing Key (10/buster)
	}
	// A day after the last of them has ended.
	now := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	certs, err := openpgp.ParseArchiveKeys([]byte(debianRemovedKeyring), now, openpgp.Limits{}, openpgp.KeyPolicy{AcceptExpired: true})
	if err != nil {
		t.Fatalf("the keys do not parse as deb.upstreamKeys with deb.acceptExpiredKeys: %v", err)
	}
	if openpgp.ExpiredKeys([]byte(debianRemovedKeyring), now) == nil {
		t.Error("a key of the ring has not ended")
	}
	live := map[string]bool{}
	rings := shippedKeys()
	for _, r := range rings {
		for _, c := range r.certs {
			live[c.Fingerprint] = true
		}
	}
	if len(rings) != 2 || len(live) != 12 {
		t.Fatalf("%d live rings of %d keys", len(rings), len(live))
	}
	var got []string
	for _, c := range certs {
		got = append(got, c.Fingerprint)
		if _, signs := c.Ends(now); !signs || c.Bits != 4096 {
			t.Errorf("%s (%s) has %d bits, verifies %v", c.Fingerprint, c.UserID, c.Bits, signs)
		}
		if live[c.Fingerprint] {
			t.Errorf("%s is in a live archive's ring", c.Fingerprint)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("fingerprints\n got %v\nwant %v", got, want)
	}
}
