package untrusted

// TargetBytes lowers the bound of the link targets of an archive, so that a test crosses it with two links.
func TargetBytes(n int64) TarOption { return func(t *TarReader) { t.targetMax = n } }

// NameBytes lowers the bound of the names an archive's reader keeps, so that a test crosses it with two entries.
func NameBytes(n int64) TarOption { return func(t *TarReader) { t.nameMax = n } }

// LinkStepBytes is what a step on the way to a link counts beyond its name.
const LinkStepBytes = linkStepBytes

// LinkBytes is what a link keeps beyond the steps on the way to it, for a target in the one reading it has: steps are the steps of the
// target.
func LinkBytes(target string, steps int) int64 {
	return linkStepBytes + 2*int64(len(target)) + linkTargetStepBytes*int64(steps)
}

// LinkWork lowers the bound of the work the links of an archive take to follow, so that a test crosses it with three links.
func LinkWork(n int64) TarOption { return func(t *TarReader) { t.linked.work = n } }

// ExtrasPastTheBound is the refusal of a directory whose extra fields and comments are together a byte past their bound, which no small
// archive reaches.
func ExtrasPastTheBound() error { return (&nameBudget{extras: maxExtraTotal}).addExtras(1) }
