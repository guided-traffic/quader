package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

func wasmFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../testdata/wasm/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_OCI_054_ReadsAWasmConfig: the reader of the CNCF layout's config reads what wkg v0.16.3 wrote in the recording of R-OCI-054
// (`testdata/wasm`, a component of one export and one import, and a core module, a few hundred bytes each): a component's interfaces,
// its platform and time; a core module, for which wkg writes an empty component and os wasip2 too, is no component (Q-OCI-327). A string
// above 1 KiB is cut and marked, a list above 256 items cut and counted, a value of a type wkg would not write makes the config
// unreadable, and a config above the bound is not read. Unit, milliseconds.
func TestR_OCI_054_ReadsAWasmConfig(t *testing.T) {
	c := ReadConfig(MediaTypeWasmConfig, wasmFixture(t, "wkg-component.config.json"))
	w := c.Wasm
	if c.Kind != rows.ConfigWasm || c.Unreadable != "" || w == nil {
		t.Fatalf("the component's config: %+v", c)
	}
	if !w.Component || w.Architecture != "wasm" || w.OS != "wasip2" || w.Created != "2026-12-12T22:19:55.883287Z" || w.Author != "" || w.Target != "" ||
		!slices.Equal(w.Exports, []string{"example:greeter/greet@0.1.0"}) || !slices.Equal(w.Imports, []string{"example:greeter/logging@0.1.0"}) || w.Omitted != nil {
		t.Errorf("the component: %+v", w)
	}
	module := ReadConfig(MediaTypeWasmConfig, wasmFixture(t, "wkg-module.config.json")).Wasm
	if module == nil || module.Component || module.OS != "wasip2" || len(module.Exports)+len(module.Imports) != 0 {
		t.Errorf("the core module: %+v", module)
	}
	// A target alone makes a component.
	if w := ReadConfig(MediaTypeWasmConfig, []byte(`{"component":{"target":"wasi:http/proxy@0.2.0"}}`)).Wasm; w == nil || !w.Component {
		t.Errorf("a component of a target: %+v", w)
	}

	exports := make([]string, MaxWasmList+4)
	for i := range exports {
		exports[i] = fmt.Sprintf("example:big/iface-%03d@1.0.0", i)
	}
	doc, err := json.Marshal(map[string]any{
		"author":    strings.Repeat("a", MaxWasmString+10),
		"component": map[string]any{"exports": exports, "imports": []string{}, "target": "example:big/world@1.0.0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	big := ReadConfig(MediaTypeWasmConfig, doc).Wasm
	if big == nil || len(big.Author) != MaxWasmString || len(big.Exports) != MaxWasmList || big.Omitted == nil || !big.Omitted.Cut || big.Omitted.Other != 4 {
		t.Errorf("a config above the bounds: %+v", big)
	}

	for name, bad := range map[string]string{
		"a component that is no object": `{"component":["x"]}`,
		"an export that is no string":   `{"component":{"exports":[1]}}`,
		"an os that is no string":       `{"os":2}`,
	} {
		if got := ReadConfig(MediaTypeWasmConfig, []byte(bad)); got.Unreadable != rows.UnreadableInvalid {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := ReadConfig(MediaTypeWasmConfig, []byte(`{"author":"`+strings.Repeat("a", MaxConfigBytes)+`"}`)); got.Unreadable != rows.UnreadableTooLarge {
		t.Errorf("a config above the bound: %+v", got)
	}
	// wasm-to-oci's config is the empty document: its kind is known by the type, nothing is read of it.
	if !IsWasm(MediaTypeWasmToOCIConfig) || !IsWasm(MediaTypeWasmConfig+"; charset=utf-8") || IsWasm(MediaTypeImageConfig) {
		t.Error("IsWasm")
	}
}
