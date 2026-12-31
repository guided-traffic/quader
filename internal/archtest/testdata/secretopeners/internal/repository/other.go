package repository

// The package itself opens a value in its store alone.
func other() string { return OpenSecret("x") }
