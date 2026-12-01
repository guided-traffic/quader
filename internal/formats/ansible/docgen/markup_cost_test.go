package docgen

import (
	"strings"
	"testing"
	"time"
)

// TestR_ANS_039_ProseOfTheLargestSizeConvertsInLinearTime: a prose string is converted at every read of a documentation entry and at every
// build of a version's search text (PlainText). Macros that never close made the converter scan to the end once per macro, about 1 s for
// 64 KiB on one core; a linear converter takes about a millisecond for any of these shapes, and the bound leaves a factor of a hundred for a
// slow machine. The shapes are the emphasis macros (parentheses counted), the code macros (first parenthesis), the link macros, and a
// nesting that closes only at the end.
func TestR_ANS_039_ProseOfTheLargestSizeConvertsInLinearTime(t *testing.T) {
	const bound = 100 * time.Millisecond
	shapes := map[string]string{
		"emphasis": strings.Repeat("I(", MaxMarkupInput/2),
		"code":     strings.Repeat("C(", MaxMarkupInput/2),
		"link":     strings.Repeat("U(", MaxMarkupInput/2),
		"nested":   strings.Repeat("B(", MaxMarkupInput/4) + strings.Repeat(")", MaxMarkupInput/4),
	}
	for shape, src := range shapes {
		for name, convert := range map[string]func(string) string{
			"RenderMarkup": func(s string) string { return RenderMarkup(s, nil) },
			"PlainText":    PlainText,
		} {
			start := time.Now()
			convert(src)
			if took := time.Since(start); took > bound {
				t.Errorf("%s of %d bytes of %s macros took %v, more than %v", name, len(src), shape, took, bound)
			}
		}
	}
}
