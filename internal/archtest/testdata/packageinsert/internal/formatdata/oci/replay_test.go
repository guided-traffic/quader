package oci

import "example.test/fix/internal/meta/postgres/q"

func fixture(qs *q.Queries) { _, _ = qs.InsertPackage("app") }
