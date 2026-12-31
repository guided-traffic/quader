package bidi

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"unicode/utf8"
)

// The controls are those of controls.json, no more and no fewer: the web draws a mark for each of them
// (web/src/app/shared/direction-marks.ts), and its spec holds its list to the same file.
func TestR_ARCH_005_TheBidirectionalControls(t *testing.T) {
	raw, err := os.ReadFile("controls.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Code string }
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	listed := map[rune]bool{}
	for _, c := range rows {
		n, err := strconv.ParseInt(c.Code, 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		listed[rune(n)] = true
		if !Contains("a" + string(rune(n)) + "b") {
			t.Errorf("U+%04X is a bidirectional control", n)
		}
	}
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if IsControl(r) != listed[r] {
			t.Errorf("U+%04X: IsControl is %v, controls.json says %v", r, IsControl(r), listed[r])
		}
	}
	if n := utf8.RuneCountInString(Controls); n != len(listed) || Strip(Controls) != "" {
		t.Errorf("Controls %q has %d characters, controls.json %d", Controls, n, len(listed))
	}
	// The joiners, the zero-width space, the byte order mark and ordinary right-to-left letters move nothing by themselves.
	for _, r := range []rune{0x200B, 0x200C, 0x200D, 0x2029, 0x2065, 0x206A, 0x202F, 0xFEFF, 0x05D0, 0x0627, 'a'} {
		if IsControl(r) {
			t.Errorf("U+%04X is no bidirectional control", r)
		}
	}
	if got := Strip("invoice\u202efdp.exe"); got != "invoicefdp.exe" {
		t.Errorf("Strip = %q", got)
	}
	if got := Strip("שלום 👩\u200d💻"); got != "שלום 👩\u200d💻" {
		t.Errorf("Strip changed a text without controls: %q", got)
	}
}
