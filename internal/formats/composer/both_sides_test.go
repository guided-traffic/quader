package composer

import "testing"

// TestR_COMPOSER_005_ADocumentIsNoLargerThanARemoteReads: a local renders no document larger than a remote of another Quader reads. Unit,
// no data.
func TestR_COMPOSER_005_ADocumentIsNoLargerThanARemoteReads(t *testing.T) {
	if maxDocumentBytes > MaxDocumentBytes {
		t.Errorf("a local renders a document of up to %d bytes and a remote reads up to %d", maxDocumentBytes, MaxDocumentBytes)
	}
}
