package packages

import "example.test/fix/internal/meta/postgres/q"

func Insert(qs *q.Queries, name string) (int64, error) { return qs.InsertPackage(name) }
