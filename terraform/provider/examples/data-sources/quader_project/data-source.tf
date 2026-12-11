data "quader_project" "platform" {
  key = "platform"
}

output "platform_owners" {
  value = data.quader_project.platform.owners
}
