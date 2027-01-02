package rows

import "time"

// TagReplaced is the record of a tag that stopped naming a manifest (formats/oci.md R-OCI-058): a push moved it or a removal took it.
type TagReplaced struct {
	RepoID    int64
	Name, Tag string
	// Digest is the manifest the tag named until now.
	Digest [32]byte
	// Actor is the principal id of the push or the removal, "" for none.
	Actor string
}

// EarlierImages are the manifests a tag named before, newest first, at most as many as asked for; Total counts them all.
type EarlierImages struct {
	Images []EarlierImage
	Total  int
}

// EarlierImage is a manifest a tag named before and the repository still holds (R-OCI-058).
type EarlierImage struct {
	Digest     [32]byte
	ReplacedAt time.Time
	// ReplacedBy is the name of the principal who moved or removed the tag, "" for none.
	ReplacedBy string
	// Size is what the image's size is made of, counted as TagSize counts a tag's.
	Size TagSize
	// Platforms are the platforms of an index's children (no attestation entry), or an image's own; empty when none is known. An index of more
	// platforms than asked for names the first, and MorePlatforms counts the others.
	Platforms     []string
	MorePlatforms int
	// KeptUntil is when the untagged retention (R-OCI-018) removes the image at the earliest; nil while a tag names it, directly or
	// through an index.
	KeptUntil *time.Time
}
