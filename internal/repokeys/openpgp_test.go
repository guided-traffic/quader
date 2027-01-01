package repokeys

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_DEB_018_ThePublicBlockHoldsARepositorysOwnKeyOfAnySize: the bound of 8192 bits is that of a key an administrator enters to verify
// something, not of the key a repository signs with, which its clients fetch here. Unit, one certificate of 6 KB, about 0.2 s.
func TestR_DEB_018_ThePublicBlockHoldsARepositorysOwnKeyOfAnySize(t *testing.T) {
	own, _ := openpgptest.LongRSA(t, time.Now().Add(-time.Hour))
	if block, err := (openPGP{}).PublicBlock([]string{own}); err != nil || !strings.Contains(string(block), "BEGIN PGP PUBLIC KEY BLOCK") {
		t.Errorf("%q, %v", block, err)
	}
}
