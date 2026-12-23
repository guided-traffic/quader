package proxy

const days = `SELECT (r.config -> 'oci' ->> 'literal')::int FROM repositories r`

// Not SQL.
const text = `a sentence that names (r.config -> 'oci' ->> 'sentence')::int`
