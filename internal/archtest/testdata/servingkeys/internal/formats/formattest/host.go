package formattest

import "example.test/fix/internal/repository"

func next(r *repository.Repository) int64 { return r.Version + 1 }
