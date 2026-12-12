package rows

import "time"

// RemoteEntry is a row of helm_remote_entries: one version of a remote's upstream index as its fill read it (R-HELM-013, Q-HELM-13).
type RemoteEntry struct {
	// Name is the chart's name, Version the canonical form (R-HELM-004), Display the version as the entry writes it.
	Name, Version, Display string
	// SHA256 is the entry's `digest`; HasDigest is false for an entry without one (H-3300).
	SHA256    [32]byte
	HasDigest bool
	// Created is the entry's `created`, zero for none.
	Created time.Time
	// Chart is the JSON of the entry's chart fields, Helm's field names, as an upload's Version.Chart.
	Chart []byte
	// Sum is the SHA-256 of what the row holds and of the archive's upstream URL: a fill writes an entry whose sum changed.
	Sum [32]byte
}

// EntryKey names a version of a remote's upstream index: the chart's name and the canonical version.
type EntryKey struct{ Name, Version string }

// Key is the entry's EntryKey.
func (e *RemoteEntry) Key() EntryKey { return EntryKey{Name: e.Name, Version: e.Version} }
