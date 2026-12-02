package bidi

import "testing"

func TestR_ARCH_005_TheBidirectionalControls(t *testing.T) {
	controls := []rune{0x061C, 0x200E, 0x200F, 0x202A, 0x202B, 0x202C, 0x202D, 0x202E, 0x2066, 0x2067, 0x2068, 0x2069}
	for _, r := range controls {
		if !IsControl(r) || !Contains("a"+string(r)+"b") {
			t.Errorf("U+%04X is a bidirectional control", r)
		}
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
