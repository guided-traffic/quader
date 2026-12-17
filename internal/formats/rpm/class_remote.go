package rpm

import "github.com/guided-traffic/quader/internal/formats"

// The remote class (R-RPM-015 to R-RPM-018): a pull-through cache of a distribution's tree, every release, repository and architecture
// of it below one URL. The class brings the remote adapter (remote.go, remote_catalogue.go), the snapshot of a root's
// signed repomd.xml (remote_snapshot.go), the handlers of the routes it serves (remote_handlers.go) and the record of a cached package
// (remote_fill.go).
func init() { registerClass(formats.Remote, func(f *Format) { f.remote = newRemoteAdapter(f) }) }
