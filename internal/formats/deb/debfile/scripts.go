package debfile

import (
	"archive/tar"
	"bufio"
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The maintainer scripts of a package file (R-DEB-3980): the members of the control archive that run as root on the machine that installs
// the package. The reader of the data archive reads them in the same pass over the stored file, under the bounds of the control archive.
// Which text is kept of one, and how, is internal/formats/scripttext's, one set of rules for every format.

// ScriptNames are the members of a control archive that are run, in the order a page names them: debconf's config before the installation,
// then dpkg's four in the order of a package's life.
var ScriptNames = [...]string{"config", "preinst", "postinst", "prerm", "postrm"}

// readScripts reads the scripts of the control archive in member, in the order of ScriptNames. An archive that is not walked to its end
// (a bound, damage, a compression Quader does not read) is an error, and nothing is kept of it.
func readScripts(ctx context.Context, member io.Reader, size int64, ext string) ([]scripttext.Script, error) {
	if !knownCompression(ext) || size > MaxControlArchiveBytes {
		return nil, errors.New("the control archive is not read")
	}
	in := bufio.NewReaderSize(untrusted.WithContext(ctx, member), int(min(size, readBuffer)))
	found := map[string]scripttext.Script{}
	err := walkControl(ctx, in, ext, controlLimits(), func(h *tar.Header, content io.Reader) error {
		// The name below the archive's root, however the entry spells it.
		name := strings.TrimPrefix(path.Clean("/"+h.Name), "/")
		if !slices.Contains(ScriptNames[:], name) {
			return nil
		}
		s, err := scripttext.Of(name, h.Typeflag == tar.TypeReg, h.Size, content)
		found[name] = s
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []scripttext.Script
	for _, name := range ScriptNames {
		if s, ok := found[name]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// controlLimits are the bounds of the control archive's walk, tightened from the defaults as Read's are.
func controlLimits() untrusted.Limits { return untrusted.DefaultLimits().Tighten(bounds.control) }
