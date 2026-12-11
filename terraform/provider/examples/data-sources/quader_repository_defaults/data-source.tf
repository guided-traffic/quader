# The upstream a new remote npm repository of the project would take: the format's default.
data "quader_repository_defaults" "npm_remote" {
  project = "web"
  format  = "npm"
  class   = "remote"
}

output "npm_upstream" {
  value = data.quader_repository_defaults.npm_remote.repository.remote.url
}
