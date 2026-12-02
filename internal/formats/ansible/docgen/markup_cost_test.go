package docgen

import (
	"strings"
	"testing"
)

// TestR_ANS_039_ProseOfTheLargestSizeConvertsInLinearTime: a prose string is converted at every read of a documentation entry and at every
// build of a version's search text (PlainText). Macros that never close made the converter scan to the end once per macro, about 1 s for
// 64 KiB on one core, sixteen times as long for four times the input. The test compares an eighth of the largest input with the largest
// (growth). The shapes are the emphasis macros (parentheses counted), the code macros (first parenthesis), the link macros, and a nesting
// that closes only at the end.
func TestR_ANS_039_ProseOfTheLargestSizeConvertsInLinearTime(t *testing.T) {
	shapes := map[string]func(n int) string{
		"emphasis": func(n int) string { return strings.Repeat("I(", n/2) },
		"code":     func(n int) string { return strings.Repeat("C(", n/2) },
		"link":     func(n int) string { return strings.Repeat("U(", n/2) },
		"nested":   func(n int) string { return strings.Repeat("B(", n/4) + strings.Repeat(")", n/4) },
	}
	for shape, build := range shapes {
		small, big := build(MaxMarkupInput/growthFactor), build(MaxMarkupInput)
		for name, convert := range map[string]func(string) string{
			"RenderMarkup": func(s string) string { return RenderMarkup(s, nil) },
			"PlainText":    PlainText,
		} {
			growth(t, name+" of "+shape+" macros", func() { convert(small) }, func() { convert(big) })
		}
	}
}
