data "quader_repository" "npm" {
  project = "web"
  key     = "npm"
}

output "npm_members" {
  value = data.quader_repository.npm.virtual.members
}
