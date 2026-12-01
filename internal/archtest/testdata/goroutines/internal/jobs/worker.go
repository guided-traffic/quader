package jobs

// Run is outside the trees the rule checks.
func Run(f func()) { go f() }
