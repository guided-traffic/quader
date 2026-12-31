package apkfile

import (
	"io"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// trigger is the script apk runs for the folders of the package's triggers.
const trigger = "trigger"

// scriptNames are the scripts of a package that apk runs as root, in the order a page names them (R-APK-11560). apk keeps and runs no other
// entry of a control member: a file such as .melange.yaml, which a build tool puts there, is none.
var scriptNames = [...]string{"pre-install", "post-install", "pre-upgrade", "post-upgrade", "pre-deinstall", "post-deinstall", trigger}

// ScriptOrder is the first words of the names of a package's scripts, in the order they are shown.
func ScriptOrder() []string { return slices.Clone(scriptNames[:]) }

// ScriptSet are the scripts of one package as its reader meets them, in either generation. The zero value has none and is read.
type ScriptSet struct {
	found  map[string]scripttext.Script
	unread bool
}

// Unread says that what the package holds of its scripts does not fit together: nothing is kept of them, since a part would read as if it
// were all. It refuses no package.
func (s *ScriptSet) Unread() { s.found, s.unread = nil, true }

// Add reads the script name of size bytes, regular when it is a regular file; a name apk does not run is passed over, and one that stands
// twice leaves the scripts unread. The error is that of content.
func (s *ScriptSet) Add(name string, regular bool, size int64, content io.Reader) error {
	i := slices.Index(scriptNames[:], name)
	if s.unread || i < 0 {
		return nil
	}
	name = scriptNames[i] // the string of the caller is a part of its header, which would be kept with it
	if _, twice := s.found[name]; twice {
		s.Unread()
		return nil
	}
	x, err := scripttext.Of(name, regular, size, content)
	if err != nil {
		return err
	}
	if s.found == nil {
		s.found = map[string]scripttext.Script{}
	}
	s.found[name] = x
	return nil
}

// Scripts are the package's scripts in their order, the trigger named with the folders it watches ("trigger -- /usr/share/fonts"); read is
// false for scripts that do not fit together.
func (s *ScriptSet) Scripts(triggers []string) (out []scripttext.Script, read bool) {
	for _, name := range scriptNames {
		x, ok := s.found[name]
		if !ok {
			continue
		}
		if name == trigger && len(triggers) > 0 {
			watched := ""
			for _, folder := range triggers {
				watched = scripttext.Watch(watched, folder, scripttext.MaxName-len(trigger+scripttext.Watches))
			}
			x.Name += scripttext.Watches + watched
		}
		out = append(out, x)
	}
	return out, !s.unread
}
