package proxy

const below = `SELECT id FROM principal WHERE name LIKE $1 || '/%'`

const escaped = `SELECT id || '' FROM principal WHERE name LIKE $1 AND kind = $2`
