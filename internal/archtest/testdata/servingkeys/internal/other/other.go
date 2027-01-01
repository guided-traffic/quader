package other

import "example.test/fix/internal/repository"

func etag(r *repository.Repository) int64 { return r.Version }
