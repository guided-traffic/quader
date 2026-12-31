package q

// RubyGemsListedSQL is the statement of RubyGemsListed for a caller that reads its rows as they arrive, in one transaction, instead of
// all of them at once (internal/formatdata/rubygems Listed, formats/rubygems.md Q-GEMS-38490). Its one parameter is the repository's id.
// This file is written by hand: sqlc generates the statement and the method, not this name.
const RubyGemsListedSQL = rubyGemsListed
