package config

import "time"

// Cache sizes the in-process caches (R-ARCH-018).
type Cache struct {
	RenditionBytes    ByteSize      `yaml:"rendition_bytes" default:"256MiB" validate:"min=0" doc:"Per replica: rendered package documents, of all formats and repositories together; the least recently used goes first. One document may take an eighth of it. A larger one is served and not kept: it is made again when a client downloads it again."`
	ReadingBytes      ByteSize      `yaml:"reading_bytes" default:"128MiB" validate:"min=0" doc:"Per replica: what the formats keep parsed of stored documents."`
	SnapshotSafetyTTL time.Duration `yaml:"snapshot_safety_ttl" default:"5m" validate:"min=10s" doc:"Full reload of the repository snapshot."`
	UnknownRepoKeys   int           `yaml:"unknown_repo_keys" default:"10000" validate:"min=0" doc:"Per replica: negative cache of unknown repository keys."`
}
