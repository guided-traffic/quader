package third

import r "example.test/fix/internal/repository"

// An alias of the package and a value of the function are uses too.
var open = r.OpenSecret

func column() string { return r.RepositorySecrets + open("x") }

// A function of the same name elsewhere is none.
func OpenSecret() {}

func own() { OpenSecret() }
