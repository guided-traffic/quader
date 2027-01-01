package config

import "time"

// Audit configures audit recording (R-OPS-015, R-OPS-017). RetentionDays 0 keeps
// every partition; `quader migrate` writes it into audit_policy on every run.
type Audit struct {
	RetentionDays             int           `yaml:"retention_days" default:"365" validate:"min=0"`
	AsyncBuffer               int           `yaml:"async_buffer" default:"10000" validate:"min=1"`
	LogLineMaxBytes           ByteSize      `yaml:"log_line_max_bytes" default:"64KiB" validate:"min=32KiB" doc:"Longest line the log copy of an audit event is written in. The details of a longer event go out in several lines with the same id, each with details_part and details_parts; set it below what your log pipeline takes in one line (R-OPS-015)."`
	DenialDedupWindow         time.Duration `yaml:"denial_dedup_window" default:"1m" validate:"min=0s"`
	TokenRejectionDedupWindow time.Duration `yaml:"token_rejection_dedup_window" default:"5m" validate:"min=0s"`
	RecordAnonymousDenials    bool          `yaml:"record_anonymous_denials" default:"false"`
	RecordDownloads           bool          `yaml:"record_downloads" default:"false"`
}
