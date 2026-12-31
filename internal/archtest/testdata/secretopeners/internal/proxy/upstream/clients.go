package upstream

import "example.test/fix/internal/repository"

func build() string { return repository.OpenSecret("x") }
