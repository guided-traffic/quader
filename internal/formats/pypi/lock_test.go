package pypi

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_PYPI_001_ARemovalTakesNoPackageRowBeforeItsItems holds Q-PYPI-60: PyPI implements no RemovalLocker. A remote's fill and a copy
// take an existing item row before the package row, as a removal does; a LockRemoval that took the package row first would make each of
// them wait in a circle with a removal. No I/O.
func TestR_PYPI_001_ARemovalTakesNoPackageRowBeforeItsItems(t *testing.T) {
	if formats.CapabilitiesOf(New()).RemovalLocker != nil {
		t.Fatal("PyPI implements RemovalLocker: its writers take item rows before the package row (Q-PYPI-60); revisit the decision first")
	}
}
