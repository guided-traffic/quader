package lib

import "testing"

func TestSign(t *testing.T) {
	if Sign(2) != 1 {
		t.Fatal("Sign(2)")
	}
}
