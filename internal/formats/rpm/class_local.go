package rpm

import "github.com/guided-traffic/quader/internal/formats"

// The local class (R-RPM-001, R-RPM-009 to R-RPM-013): a repository that takes uploads of .rpm files, keeps a row of each for the
// metadata of its root and serves the keys that sign them. It needs no adapter; its operations are the handlers of its routes
// (handlers.go, upload.go) and the storage hooks (hooks.go, view.go).
func init() { registerClass(formats.Local, nil) }
