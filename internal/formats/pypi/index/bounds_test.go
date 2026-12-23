package index

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// pagesOf are the two forms of a project page that lists n times the same file.
func pagesOf(n int) map[string]string {
	return map[string]string{
		"JSON": `{"files":[` + strings.TrimSuffix(strings.Repeat(`{"filename":"a-1.0.tar.gz","url":"a-1.0.tar.gz"},`, n), ",") + `],"meta":{"api-version":"1.1"}}`,
		"HTML": `<html><body>` + strings.Repeat(`<a href="a-1.0.tar.gz">a</a>`, n) + `</body></html>`,
	}
}

// TestR_PYPI_013_APageIsCountedWhileItIsRead: a project page of either form with one file more than the bound is refused by the count,
// with the mark of Quader's bound a failed download names (remote-curation.md R-CUR-034); at the bound it is read. The bound is lowered
// to 10. Unit, about 1 KB, under a millisecond.
func TestR_PYPI_013_APageIsCountedWhileItIsRead(t *testing.T) {
	defer func(n int) { maxFiles = n }(maxFiles)
	maxFiles = 10
	for form, body := range pagesOf(10) {
		if p, _, err := Parse([]byte(body)); err != nil || len(p.Files) != 10 {
			t.Errorf("%s at the bound: %d files, %v", form, len(p.Files), err)
		}
	}
	for form, body := range pagesOf(11) {
		_, _, err := Parse([]byte(body))
		if b, ok := errs.BoundOf(err); !ok || b != (errs.Bound{Key: errs.BoundUpstreamListEntries, Limit: 10, Value: 11}) || errors.Is(err, ErrNotAPage) {
			t.Errorf("%s past the bound: %v, the bound %+v (%t)", form, err, b, ok)
		}
	}
	for name, body := range map[string]string{
		"files null":            `{"meta":{},"files":null}`,
		"files no list":         `{"meta":{},"files":{}}`,
		"a file without a name": `{"meta":{},"files":[{"url":"a"}]}`,
		"data after the page":   `{"meta":{},"files":[]} {}`,
		"a page cut short":      `{"meta":{},"files":[{"filename":"a","url":"b"}`,
		"a file of no object":   `{"meta":{},"files":[1]}`,
	} {
		if _, _, err := Parse([]byte(body)); !errors.Is(err, ErrNotAPage) {
			t.Errorf("%s: %v, want ErrNotAPage", name, err)
		}
	}
}

// TestR_PYPI_012_AnUpstreamsYankReasonIsCleanText: a yank reason of an upstream page is read as at most 512 characters of valid UTF-8
// without control characters, a line break as a space, in both forms: what the yank's column takes. Unit, under 2 KB, under a millisecond.
func TestR_PYPI_012_AnUpstreamsYankReasonIsCleanText(t *testing.T) {
	long := strings.Repeat("ü", 600)
	for _, c := range []struct{ name, js, html, want string }{
		{"a long reason", long, long, long[:512*len("ü")]},
		{"control characters", `bad\u0000 on\r\n3.13\u001b[31m\u0085`, "bad\x01 on\r\n3.13\x1b[31m\u0085", "bad on 3.13[31m"},
		{"bytes that are no UTF-8", "bad\xff", "bad\xff", "bad�"},
		{"nothing but control characters", `\u0000\n`, "\x01\n", ""},
	} {
		for form, body := range map[string]string{
			"JSON": `{"meta":{},"files":[{"filename":"a-1.0.tar.gz","url":"a","yanked":"` + c.js + `"}]}`,
			"HTML": `<html><a href="a-1.0.tar.gz" data-yanked="` + c.html + `">a</a></html>`,
		} {
			p, _, err := Parse([]byte(body))
			if err != nil || len(p.Files) != 1 {
				t.Fatalf("%s, %s: %+v %v", c.name, form, p, err)
			}
			if f := p.Files[0]; !f.Yanked || f.YankReason != c.want || !utf8.ValidString(f.YankReason) {
				t.Errorf("%s, %s: yanked %t, %q, want %q", c.name, form, f.Yanked, f.YankReason, c.want)
			}
		}
	}
}
