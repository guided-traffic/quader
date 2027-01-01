package gomod

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_GO_012_TheSettingHoldsAPostQuantumKeyWithItsAddress: go.checksumDatabase takes a database named by its ML-DSA-44 key with an
// address of several hundred characters, and refuses a value of more than 2,600 characters (Q-GO-36600). A name of letters of more than
// one byte each that makes the key longer than 2,600 bytes names no database. Milliseconds, 5 KB.
func TestR_GO_012_TheSettingHoldsAPostQuantumKeyWithItsAddress(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(formats.CatalogEntry(&Format{}))
	entry, _ := reg.Lookup("go")
	refused := func(value string) []catalog.SettingViolation {
		raw, err := json.Marshal(map[string]any{"checksumDatabase": value, "privatePaths": ""})
		if err != nil {
			t.Fatal(err)
		}
		return entry.ValidateSettings(catalog.Remote, raw)
	}
	const name = "sum.example.com"
	_, _, key := mldsaKey(t, name)
	address := " https://sum.example.com/" + strings.Repeat("p", 400) + "/"
	if v := refused(key + address); len(v) != 0 {
		t.Errorf("a key of %d characters with an address is refused: %v", len(key), v)
	}
	if db, ok, err := databaseOf(settings{Database: key + address}); err != nil || !ok || db.ID != key || db.Key != key || db.Name != name {
		t.Errorf("the key with its address names %+v %v %v", db, ok, err)
	}
	longest := key + " https://sum.example.com/"
	longest += strings.Repeat("p", 2600-len(longest))
	if v := refused(longest); len(v) != 0 {
		t.Errorf("a value of 2,600 characters is refused: %v", v)
	}
	if v := refused(longest + "p"); len(v) != 1 || v[0].Pointer != "/checksumDatabase" {
		t.Errorf("a value of 2,601 characters: %v, want one violation of the setting", v)
	}
	_, _, wide := mldsaKey(t, strings.Repeat("ü", 500))
	if _, ok, err := databaseOf(settings{Database: wide}); ok || err == nil || !strings.Contains(err.Error(), "longer than 2600 bytes") {
		t.Errorf("a key of %d bytes: %v %v, want no database", len(wide), ok, err)
	}
}
