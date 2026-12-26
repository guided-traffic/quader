package bastionmain

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/secrets"
)

// TestR_BAS_019_ABastionReadsTheFormOfEveryGrantTheMainInstallationMints holds the Bastion's reading of a download grant
// (iface.DownloadGrantPresent and iface.DownloadGrantExpiry, Q-BAS-563) equal to the main installation's (endpoints.md R-EP-021):
// a minted grant has the form and its expiry, and every query the main installation refuses for its form the Bastion refuses too, so
// the Bastion forwards no grant the main installation would refuse unread and refuses none it would read.
func TestR_BAS_019_ABastionReadsTheFormOfEveryGrantTheMainInstallationMints(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	file := filepath.Join(t.TempDir(), "2026-10.key")
	if err := os.WriteFile(file, []byte(base64.StdEncoding.EncodeToString(raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{file}, ActiveKeyID: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	s, err := downloadgrant.NewSigner(ring, 300*time.Second, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	const host, path, tokenID = "models.example.com", "/v2/team/llama/blobs/sha256:00", "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20"
	q := s.Mint(host, path, tokenID, [32]byte{1}, time.Hour, nil)
	if exp, ok := iface.DownloadGrantExpiry(q); !iface.DownloadGrantPresent(q) || !ok || !exp.Equal(now.Add(time.Hour)) {
		t.Fatalf("the Bastion reads the minted grant %q as %v %v", q, exp, ok)
	}
	exp, _, _ := strings.Cut(q, "&")
	for name, query := range map[string]string{
		"no signature":           exp + "&qdr_tid=" + tokenID,
		"no expiry":              strings.TrimPrefix(q, exp+"&"),
		"no token":               strings.Replace(q, "qdr_tid="+tokenID+"&", "", 1),
		"a parameter twice":      q + "&" + exp,
		"an expiry with a sign":  strings.Replace(q, "qdr_exp=", "qdr_exp=+", 1),
		"an expiry too long":     strings.Replace(q, "qdr_exp=", "qdr_exp=9999999999", 1),
		"a token ID with a dot":  strings.Replace(q, tokenID, "a.b", 1),
		"another version":        strings.Replace(q, "qdr_sig=v1.", "qdr_sig=v2.", 1),
		"a signature without ID": strings.Replace(q, "v1.2026-10.", "v1.", 1),
		"a short MAC":            q[:len(q)-4],
		"an escaped value":       strings.Replace(q, "v1.2026-10.", "v1%2E2026-10.", 1),
	} {
		_, verr := s.Verify(host, path, query)
		if !errors.Is(verr, downloadgrant.ErrMalformed) {
			t.Fatalf("%s: the main installation answers %v, want a refusal of the form", name, verr)
		}
		if _, ok := iface.DownloadGrantExpiry(query); ok {
			t.Errorf("%s: the Bastion reads %q as a grant", name, query)
		}
	}
	for query, want := range map[string]bool{"a=1&qdr_exp=1": true, "qdr_tid": true, "page=2": false, "qdr%5Fsig=x": false, "qdr_sigx=1": false} {
		if iface.DownloadGrantPresent(query) != want || downloadgrant.Present(query) != want {
			t.Errorf("Present(%q): the Bastion %v, the main installation %v, want %v", query, iface.DownloadGrantPresent(query), downloadgrant.Present(query), want)
		}
	}
}
