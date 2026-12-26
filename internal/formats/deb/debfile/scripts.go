package debfile

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The maintainer scripts of a package file (R-DEB-3980): the members of the control archive that run as root on the machine that installs
// the package. The reader of the data archive reads them in the same pass over the stored file, under the bounds of the control archive.
// The text is untrusted: it is kept to be shown as text and never run.

// MaxScript is the longest script whose text is kept. In a sample of 59 packages of a public mirror, those most likely to carry long
// scripts, counted on 2026-12-26, the longest of 241 scripts has 53,743 bytes. A script above the bound is named with its size and never
// cut: one cut in the middle reads as if it ended there.
const MaxScript = 128 << 10

// ScriptNames are the members of a control archive that are run, in the order a page names them: debconf's config before the installation,
// then dpkg's four in the order of a package's life.
var ScriptNames = [...]string{"config", "preinst", "postinst", "prerm", "postrm"}

// The kinds of a script (the column deb_scripts.kind).
const (
	// ScriptText is a regular file of at most MaxScript bytes without a NUL byte: its text is kept.
	ScriptText = "text"
	// ScriptTooLarge is a regular file of more than MaxScript bytes, ScriptBinary one with a NUL byte, ScriptNotFile an entry that is no
	// regular file: each is named and has no text.
	ScriptTooLarge = "too_large"
	ScriptBinary   = "binary"
	ScriptNotFile  = "not_file"
)

// Script is one maintainer script of a package file.
type Script struct {
	// Name is one of ScriptNames, Kind one of the kinds above and Size the size the archive declares.
	Name, Kind string
	Size       int64
	// Text is the script of the kind ScriptText as a screen shows it, with Lines lines; Bidi and Controls count the bidirectional
	// controls and the other control characters that were left out of it.
	Text                  string
	Lines, Bidi, Controls int
}

// readScripts reads the scripts of the control archive in member, in the order of ScriptNames. An archive that is not walked to its end
// (a bound, damage, a compression Quader does not read) is an error, and nothing is kept of it.
func readScripts(ctx context.Context, member io.Reader, size int64, ext string) ([]Script, error) {
	if !knownCompression(ext) || size > MaxControlArchiveBytes {
		return nil, errors.New("the control archive is not read")
	}
	in := bufio.NewReaderSize(untrusted.WithContext(ctx, member), int(min(size, readBuffer)))
	found := map[string]Script{}
	err := walkControl(in, ext, controlLimits(), func(h *tar.Header, content io.Reader) error {
		// The name below the archive's root, however the entry spells it.
		name := strings.TrimPrefix(path.Clean("/"+h.Name), "/")
		if !slices.Contains(ScriptNames[:], name) {
			return nil
		}
		s, err := scriptOf(name, h, content)
		found[name] = s
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []Script
	for _, name := range ScriptNames {
		if s, ok := found[name]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// controlLimits are the bounds of the control archive's walk, tightened from the defaults as Read's are.
func controlLimits() untrusted.Limits { return untrusted.DefaultLimits().Tighten(bounds.control) }

func scriptOf(name string, h *tar.Header, content io.Reader) (Script, error) {
	s := Script{Name: name, Size: max(h.Size, 0)}
	if h.Typeflag != tar.TypeReg {
		s.Kind = ScriptNotFile
		return s, nil
	}
	if h.Size > int64(bounds.script) {
		s.Kind = ScriptTooLarge
		return s, nil
	}
	b, err := io.ReadAll(io.LimitReader(content, int64(bounds.script)))
	if err != nil {
		return s, err
	}
	if bytes.IndexByte(b, 0) >= 0 {
		s.Kind = ScriptBinary
		return s, nil
	}
	s.Kind = ScriptText
	s.Text, s.Bidi, s.Controls = scriptText(b)
	s.Lines = strings.Count(s.Text, "\n")
	if s.Text != "" && !strings.HasSuffix(s.Text, "\n") {
		s.Lines++
	}
	return s, nil
}

// scriptText is a script as a screen shows it, in the order of its bytes: a line that is not UTF-8 is read as ISO-8859-1, CR LF is a line
// feed, and the bidirectional controls and the other control characters but the tab and the line feed are left out and counted.
func scriptText(b []byte) (out string, bidirectional, controls int) {
	out = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return r
		case bidi.IsControl(r):
			bidirectional++
			return -1
		case isControl(r):
			controls++
			return -1
		}
		return r
	}, strings.ReplaceAll(decodeLines(b), "\r\n", "\n"))
	return out, bidirectional, controls
}
