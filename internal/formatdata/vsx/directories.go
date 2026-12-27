package vsx

import (
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// CacheDirectories is the registered name of the replica's cache of the zip directories of stored .vsix files (Q-VSX-16920).
const CacheDirectories = "vsx_zip_directories"

// The bound of the directories' cache and its safety period (R-ARCH-018). A stored .vsix never changes, so the period only bounds how long
// a directory nobody reads stays in memory. An entry of an archive costs about 80 bytes and its name, so 16 MiB keep the directories of some
// hundred extensions of a thousand files each; one not kept is read again from the object store.
const (
	directoriesBytes = 16 << 20
	directoriesTTL   = time.Hour
)

func newDirectories(caches *cache.Registry) *cache.Cache[string, *untrusted.ZipDirectory] {
	if caches == nil {
		return nil
	}
	return cache.Register(caches, CacheDirectories, cache.Options[string, *untrusted.ZipDirectory]{
		MaxBytes: directoriesBytes, SafetyTTL: directoriesTTL,
		Weigh: func(k string, d *untrusted.ZipDirectory) int64 { return int64(len(k)) + d.Bytes() },
	})
}

// Directory implements the port.
func (s *Store) Directory(sha256 []byte) (*untrusted.ZipDirectory, bool) {
	if s.directories == nil || len(sha256) != 32 {
		return nil, false
	}
	return s.directories.Get(string(sha256))
}

// KeepDirectory implements the port.
func (s *Store) KeepDirectory(sha256 []byte, d *untrusted.ZipDirectory) {
	if s.directories != nil && len(sha256) == 32 {
		s.directories.Set(string(sha256), d)
	}
}
