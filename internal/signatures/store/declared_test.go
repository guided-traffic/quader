package store

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// TestR_SIG_018_NoNULInADeclaredTitleOrNote: a title or a note of the Helm values that holds the character U+0000, which a text of the
// database does not take, stops the migration at its field, as the API refuses it (Q-API-640). Microseconds, literals.
func TestR_SIG_018_NoNULInADeclaredTitleOrNote(t *testing.T) {
	material := publicKeyMaterial(t)
	for _, c := range []struct{ name, title, note, want string }{
		{"a title", "Release\x00key", "", "/title"},
		{"a note", "Release key", "kept\x00here", "/note"},
		{"neither", "Release key", "kept here", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := New(Options{}).checkDeclarations([]Declaration{{
				Key: "release-key", Title: c.title, Note: c.note, Kind: anchors.KindPublicKey, Material: material,
			}})
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), `anchor "release-key": `+c.want+" ") || !strings.Contains(err.Error(), "U+0000") {
				t.Fatalf("err = %v, want a refusal at %s that names U+0000", err, c.want)
			}
		})
	}
}
