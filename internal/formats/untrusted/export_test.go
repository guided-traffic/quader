package untrusted

// TargetBytes lowers the bound of the link targets of an archive, so that a test crosses it with two links.
func TargetBytes(n int64) TarOption { return func(t *TarReader) { t.targetMax = n } }
