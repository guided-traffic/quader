package pkgfile

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The sums files of a package (formats/cran.md R-CRAN-004, R-CRAN-027, Q-CRAN-46), as R 4.6.2 writes and checks them:
//
//	SHA256  "<sha256> <size> <path>"  every file of dir(recursive = TRUE) but SHA256, SHA256.sig and MD5 (.installSHA256sums of
//	                                  tools/R/sha256.R); checkSHA256sums fails on a file missing, another size or sum, and a file
//	                                  the list does not name
//	MD5     "<md5> *<path>"           every file of dir(recursive = TRUE) but MD5 (.installMD5sums of tools/R/md5.R); checkMD5sums
//	                                  fails on a file missing or another sum
//
// dir(recursive = TRUE) lists no hidden file and enters no hidden directory, so neither file names one and a hidden file is never
// "not named": the package is read, and says which it holds (Package.Uncovered). R installs a package whose sums fail and only leaves out its message "sums checked"; Quader refuses it as damaged: a
// file whose signed list does not hold is not the file that was signed.

// excluded reports a file SHA256 never names (.hash.excluded.paths).
func excluded(rel string) bool { return rel == sha256File || rel == signatureFile || rel == md5File }

// sumLine is one line of a sums file.
type sumLine struct {
	line int
	path string
	size int64 // -1 in an MD5 line, which names none
	sum  []byte
}

// holdSHA256 holds the SHA256 file to the members.
func (c *collector) holdSHA256(data []byte) error {
	lines, refused := parseSums(data, sha256File, parseSHA256Line)
	if refused != nil {
		refused.Member = c.member(sha256File)
		return refused
	}
	named := make(map[string]bool, len(lines))
	for _, l := range lines {
		if excluded(l.path) {
			return c.sumsError(sha256File, fmt.Sprintf("line %d names %s, which R never sums in SHA256", l.line, l.path))
		}
		if err := c.hold(l, sha256File); err != nil {
			return err
		}
		named[l.path] = true
	}
	var unnamed []string
	for rel := range c.files {
		if !named[rel] && !excluded(rel) && !hidden(rel) {
			unnamed = append(unnamed, rel)
		}
	}
	if len(unnamed) > 0 {
		slices.Sort(unnamed)
		return &Error{Rule: RuleSums, Member: c.member(unnamed[0]), Reason: "the file is not named in SHA256, which names every file of the package"}
	}
	return nil
}

// holdMD5 holds the MD5 file to the members.
func (c *collector) holdMD5(data []byte) error {
	lines, refused := parseSums(data, md5File, parseMD5Line)
	if refused != nil {
		refused.Member = c.member(md5File)
		return refused
	}
	for _, l := range lines {
		if l.path == md5File {
			return c.sumsError(md5File, fmt.Sprintf("line %d names MD5, which R never sums in it", l.line))
		}
		if err := c.hold(l, md5File); err != nil {
			return err
		}
	}
	return nil
}

// hold checks one line against the member it names.
func (c *collector) hold(l sumLine, file string) error {
	m, ok := c.files[l.path]
	if !ok || hidden(l.path) {
		return &Error{Rule: RuleSums, Member: c.member(l.path), Reason: fmt.Sprintf("the file is named in %s but the archive does not hold it", file)}
	}
	if l.size >= 0 && l.size != m.size {
		return &Error{Rule: RuleSums, Member: c.member(l.path), Reason: fmt.Sprintf("the file has %d bytes, and %s says %d", m.size, file, l.size)}
	}
	got := m.md5[:]
	if file == sha256File {
		got = m.sha256[:]
	}
	if !bytes.Equal(got, l.sum) {
		return &Error{Rule: RuleSums, Member: c.member(l.path), Reason: fmt.Sprintf("the file's %s sum is not the one %s names: the package is damaged", file, file)}
	}
	return nil
}

func (c *collector) sumsError(file, reason string) *Error {
	return &Error{Rule: RuleSums, Member: c.member(file), Reason: reason}
}

// parseSums splits a sums file into lines, each ended by "\n" or "\r\n" as R's readLines ends them, the last one also by the file's end,
// and parses each; no path twice, at most one line per member the pass admits, counted before the file is taken apart: 16 MiB of line
// feeds fit an archive of about 170 KB within its ratio (R-ARCH-028). The refusal names no member; the caller does.
func parseSums(data []byte, file string, parse func(string) (sumLine, string)) ([]sumLine, *Error) {
	refused := func(cause error, format string, a ...any) *Error {
		return &Error{Rule: RuleSums, Reason: fmt.Sprintf(format, a...), Err: cause}
	}
	data = bytes.TrimSuffix(data, []byte("\n"))
	if len(data) == 0 {
		return nil, refused(nil, "%s is empty", file)
	}
	var lines []sumLine
	seen := map[string]bool{}
	err := untrusted.WalkText(data, "\n", bounds.members, func(line []byte) error {
		n := len(lines) + 1
		l, why := parse(strings.TrimSuffix(string(line), "\r"))
		if why != "" {
			return refused(nil, "line %d of %s %s", n, file, why)
		}
		if seen[l.path] {
			return refused(nil, "line %d of %s names %s a second time", n, file, cut(l.path))
		}
		seen[l.path] = true
		l.line = n
		lines = append(lines, l)
		return nil
	})
	var e *Error
	switch {
	case err == nil:
		return lines, nil
	case errors.As(err, &e):
		return nil, e
	}
	return nil, refused(err, "%s has more lines than the archive may hold members", file)
}

// parseSHA256Line reads "<64 hex digits> <size> <path>".
func parseSHA256Line(s string) (sumLine, string) {
	sum, rest, ok := strings.Cut(s, " ")
	if !ok || len(sum) != 64 {
		return sumLine{}, "is not \"<sha256> <size> <path>\""
	}
	size, p, ok := strings.Cut(rest, " ")
	if !ok || size == "" || len(size) > 18 || strings.Trim(size, "0123456789") != "" {
		return sumLine{}, "is not \"<sha256> <size> <path>\""
	}
	n, _ := strconv.ParseInt(size, 10, 64)
	return finishLine(sum, p, n)
}

// parseMD5Line reads "<32 hex digits> *<path>" as R writes it, and "<md5>  <path>" and "<md5> |<path>" as checkMD5sums reads them.
func parseMD5Line(s string) (sumLine, string) {
	if len(s) < 34 || s[32] != ' ' || (s[33] != '*' && s[33] != ' ' && s[33] != '|') {
		return sumLine{}, "is not \"<md5> *<path>\""
	}
	return finishLine(s[:32], s[34:], -1)
}

func finishLine(sum, p string, size int64) (sumLine, string) {
	b, err := hex.DecodeString(sum)
	if err != nil {
		return sumLine{}, "holds a sum that is not hexadecimal"
	}
	if p == "" || path.Clean(p) != p || strings.HasPrefix(p, "/") || p == ".." || strings.HasPrefix(p, "../") || strings.ContainsRune(p, '\\') {
		return sumLine{}, "names a path that is not a clean relative path"
	}
	return sumLine{path: p, size: size, sum: b}, ""
}

// hiddenFiles are the files of the archive no sums file names, sorted.
func (c *collector) hiddenFiles() []string {
	var out []string
	for rel := range c.files {
		if hidden(rel) {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out
}

// hidden reports a path dir(recursive = TRUE) does not list: one of its names starts with '.'.
func hidden(rel string) bool {
	for _, name := range strings.Split(rel, "/") {
		if strings.HasPrefix(name, ".") {
			return true
		}
	}
	return false
}
