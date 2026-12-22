package formats

import "context"

// NamedFile is a file of a repository with its SHA-256 in hex, as the revocation journal names it.
type NamedFile struct {
	Path   string
	SHA256 string
}

// PointedFile is the file a pointer points at ([ItemLinker.PointsAt]).
type PointedFile struct {
	NamedFile
	// Twin is another path the format may hold the same bytes at, "" for none: a model of an Ollama list is a blob of the name and becomes a
	// manifest too when a tag names it. Where the repository holds nothing at Path, the replay stores the twin's bytes there, with the media
	// type MediaType, and what they name comes back with it.
	Twin, MediaType string
}

// ItemLinker is the optional hook of a format with [Descriptor.StoredJournal] whose files name each other by digest (OCI: a tag its
// manifest, a manifest its layers and children; architecture.md Q-ARCH-1533). The journal then names what a write was about and not every file
// it stored, and a backup's replay asks the format for the rest. [CapabilitiesOf] finds it.
type ItemLinker interface {
	// JournalsStored reports whether the journal names the file stored at path; lead is false for the companion of a commit. A file left
	// out must be named, directly or through another, by one that is in, or be worth nothing without it.
	JournalsStored(path string, lead bool) bool
	// PointsAt is the file a pointer points at: a path that is written again with another file's bytes (an OCI tag). False for any
	// other path. The replay links a pointer to its target; it does not look for its bytes in the trash.
	PointsAt(f NamedFile) (PointedFile, bool)
	// NamedBy lists the files that files name, directly or through one another, from the rows the trash keeps: without one of them
	// the format serves files broken. The replay brings them back together or not at all. [WalkNamed] walks them.
	NamedBy(ctx context.Context, tx Tx, data any, repo RepoRef, files []NamedFile) ([]NamedFile, error)
}

// WalkNamed lists the files that files name, directly or through one another, each once and none of files. named answers what the files of
// one step name directly, so that a format reads the rows of a whole step at once.
func WalkNamed(files []NamedFile, named func([]NamedFile) ([]NamedFile, error)) ([]NamedFile, error) {
	seen := make(map[string]bool, len(files))
	for _, x := range files {
		seen[x.Path] = true
	}
	var out []NamedFile
	for step := files; len(step) > 0; {
		next, err := named(step)
		if err != nil {
			return nil, err
		}
		step = nil
		for _, x := range next {
			if !seen[x.Path] {
				seen[x.Path] = true
				step = append(step, x)
			}
		}
		out = append(out, step...)
	}
	return out, nil
}
