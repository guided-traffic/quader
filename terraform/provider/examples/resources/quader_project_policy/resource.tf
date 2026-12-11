# The web team publishes its own scope to the project's local npm repositories; the testers read it.
resource "quader_project_policy" "publish" {
  project      = quader_project.web.key
  name         = "web-publish"
  description  = "The team publishes its scope"
  repositories = ["@any-local:npm"]
  packages     = { include = ["@web/*"] }
  entries = [
    { principal = "group:web", actions = ["write"] },
    { principal = "group:testers", actions = ["read"] },
  ]
}
