package untrusted

// TargetBytes lowers the bound of the link targets of an archive, so that a test crosses it with two links.
func TargetBytes(n int64) TarOption { return func(t *TarReader) { t.targetMax = n } }

// NameBytes lowers the bound of the names an archive's reader keeps, so that a test crosses it with two entries.
func NameBytes(n int64) TarOption { return func(t *TarReader) { t.nameMax = n } }

// LinkStepBytes is what a step on the way to a link counts beyond its name.
const LinkStepBytes = linkStepBytes
