package repository

// RepositorySecrets is the sealed column.
var RepositorySecrets = "repository_secrets"

// OpenSecret opens a sealed value.
func OpenSecret(sealed string) string { return RepositorySecrets + sealed }

func keeps(sealed string) bool { return OpenSecret(sealed) != "" }
