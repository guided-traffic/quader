package repository

import (
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_ARCH_005_APathRefusesTheCharactersThatReorderItsDisplay: a bidirectional control changes the order in which a name is
// displayed, so "invoice<U+202E>fdp.exe" would list as "invoiceexe.pdf" while a client downloads a name that ends in ".exe". CleanPath
// refuses every one of them with invalid_path; the joiners that emoji and several scripts need pass.
func TestR_ARCH_005_APathRefusesTheCharactersThatReorderItsDisplay(t *testing.T) {
	for name, in := range map[string]string{
		"right-to-left override":   "invoice%E2%80%AEfdp.exe",
		"left-to-right override":   "a%E2%80%ADb.txt",
		"right-to-left embedding":  "a%E2%80%ABb.txt",
		"left-to-right embedding":  "a%E2%80%AAb.txt",
		"pop directional format":   "a%E2%80%ACb.txt",
		"right-to-left isolate":    "a%E2%81%A7b.txt",
		"left-to-right isolate":    "a%E2%81%A6b.txt",
		"first strong isolate":     "dir/a%E2%81%A8b.txt",
		"pop directional isolate":  "a%E2%81%A9b.txt",
		"arabic letter mark":       "a%D8%9Cb.txt",
		"right-to-left mark":       "a%E2%80%8Fb.txt",
		"left-to-right mark":       "%E2%80%8E/b.txt",
		"literal, not escaped too": "invoice\u202efdp.exe",
	} {
		_, err := CleanPath(in)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != errs.CodeInvalidPath {
			t.Errorf("%s: CleanPath(%q) = %v, want invalid_path", name, in, err)
		}
	}
	for name, in := range map[string]string{
		"zero width joiner":     "a%E2%80%8Db.txt",
		"zero width non-joiner": "a%E2%80%8Cb.txt",
		"hebrew letters":        "%D7%A9%D7%9C%D7%95%D7%9D.txt",
	} {
		if _, err := CleanPath(in); err != nil {
			t.Errorf("%s: CleanPath(%q) refused it: %v", name, in, err)
		}
	}
}
