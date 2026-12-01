package formattest

// Race is test code of the kit: exempt.
func Race(f func()) { go f() }
