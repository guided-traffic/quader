package npm

import "example.test/fix/internal/meta/postgres/q"

// A statement of another name and a comment that names InsertPackage are fine.
func store(qs *q.Queries) { _, _ = qs.NPMInsertPackage("left-pad") }
