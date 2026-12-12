//go:build integration

package other

import (
	"testing"

	"example.test/pods/lib"
)

func TestOther(t *testing.T) {
	if lib.Sign(0) != 0 {
		t.Fatal("lib")
	}
}
