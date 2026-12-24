package condapkg

// SetInfoEntries lowers the bound of a walk's entries, so that a test crosses it with a few; restore puts it back.
func SetInfoEntries(n int) (restore func()) {
	old := infoEntries
	infoEntries = n
	return func() { infoEntries = old }
}
