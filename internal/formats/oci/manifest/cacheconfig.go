package manifest

import (
	"io"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxCacheConfigBytes bounds the config of a build cache that is read (formats/oci.md R-OCI-053, Q-OCI-5740). It grows with the build, by
// 374 bytes a step in a recorded cache of 100 steps, so 4 MiB hold about 11,000 steps.
const MaxCacheConfigBytes = 4 << 20

// CacheConfigCost is what the read of a cache config of the size allocates, for the memory guard (architecture.md Q-ARCH-1080): 17 times the
// blob, nothing for one above the bound, which is not opened. Measured once (Go 1.27.5, 2026-12-25) at 4 MiB: 420,000 members of ten bytes
// allocate 64 MiB, a recorded cache's shape 21 MiB.
func CacheConfigCost(size int64) int64 {
	if size > MaxCacheConfigBytes {
		return 0
	}
	return 17 * size
}

// CacheConfig is what is known of the blob a manifest names as BuildKit's cache config. The manifest's word alone, the config's media type,
// takes nothing out of the image scanning (Q-OCI-5740).
type CacheConfig int

const (
	// CacheConfigUnread is a config nobody read yet: a remote's manifest is stored before it.
	CacheConfigUnread CacheConfig = iota
	// CacheConfigCache is a build cache's config: a JSON object that names no root filesystem.
	CacheConfigCache
	// CacheConfigOther is any other blob.
	CacheConfigOther
)

// ReadCacheConfig reads the blob a manifest names as BuildKit's cache config. It is a cache's when it is one JSON object in UTF-8 of at most
// MaxCacheConfigBytes that names each of its members once and none of them rootfs, in whatever letter case and whatever its value. Nothing
// below the members is read.
func ReadCacheConfig(data []byte) CacheConfig {
	if len(data) > MaxCacheConfigBytes || !utf8.Valid(data) {
		return CacheConfigOther
	}
	members, err := untrusted.JSONObject(data, untrusted.DefaultLimits())
	if err != nil {
		return CacheConfigOther
	}
	for name := range members {
		if strings.EqualFold(name, "rootfs") {
			return CacheConfigOther
		}
	}
	return CacheConfigCache
}

// ReadStoredCacheConfig is ReadCacheConfig of a stored blob of the size: one above the bound is no cache's without a byte of it opened. The
// error is that of open or of the read, which leaves the config unread, so that a later read tries again.
func ReadStoredCacheConfig(size int64, open func() (io.ReadCloser, error)) (CacheConfig, error) {
	if size > MaxCacheConfigBytes {
		return CacheConfigOther, nil
	}
	r, err := open()
	if err != nil {
		return CacheConfigUnread, err
	}
	defer func() { _ = r.Close() }()
	data, err := untrusted.ReadAll(r, MaxCacheConfigBytes)
	switch {
	case untrusted.IsTooLarge(err):
		return CacheConfigOther, nil
	case err != nil:
		return CacheConfigUnread, err
	}
	return ReadCacheConfig(data), nil
}
