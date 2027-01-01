package repository

// Repository has the two counters.
type Repository struct {
	Version int64
	Serving int64
}

// Member is another type with a Version.
type Member struct{ Version int64 }
