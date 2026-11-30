package formathost

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// undeliveredFile is the refusal of the request's repository's delivery rules for a file of it (remote-curation.md R-CUR-003 points 1
// and 2), decided by the version servefacts.FileVersion reads: the one the path classifies as, or for a file whose facts' kind carries
// the version the rules compare (a Debian pool file, whose name has no epoch, R-DEB-036) the one the facts read for the file name. While
// they name none the file is decided by its package alone, and refused with rules.VersionUnknown when the package's decision depends on
// the version and the facts are all the caller will read (final). key is the facts key of the file's path.
func undeliveredFile(rq *formats.Request, key servefacts.Key, info formats.PathInfo, facts formats.ServeFacts, final bool, kind rules.RefusalKind) error {
	set := formats.Delivery(rq)
	if set == nil || info.Package == "" {
		return nil
	}
	version, known, read := servefacts.FileVersion(key, info.Version, facts)
	version, d, unknown := set.DecideFile(info.Package, version, known, final && read)
	switch {
	case unknown:
		return rules.VersionUnknown(rq.Repo.Name, info.Package)
	case d.Delivered:
		return nil
	}
	return formats.RefusalOf(rq, set, info.Package, version, d.Reason, kind)
}
