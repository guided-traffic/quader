//go:build integration

package area

import (
	"testing"

	"example.test/pods/lib"
)

func TestArea(t *testing.T) {
	if lib.Sign(-3) != -1 || lib.Tagged(1) != 7 {
		t.Fatal("lib")
	}
}
