package good

import "example.test/fix/internal/repository"

func key(r *repository.Repository, m repository.Member) int64 { return r.Serving + m.Version }
