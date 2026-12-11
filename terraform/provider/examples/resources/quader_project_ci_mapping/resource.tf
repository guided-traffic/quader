data "quader_ci_issuer" "gitlab" {
  name = "gitlab-com"
}

# The protected main branch of one GitLab project publishes the team's scope.
resource "quader_project_ci_mapping" "publish" {
  project  = quader_project.web.key
  issuer   = data.quader_ci_issuer.gitlab.name
  name     = "publish"
  priority = 10
  match = jsonencode({
    all = [
      { claim = "project_id", equals = "4711" },
      { claim = "ref", equals = "main" },
      { claim = "ref_protected", equals = true },
    ]
  })
  labels = { "4711" = "acme/web" }
  grants = {
    inline = [{
      repositories = ["npm-local"]
      packages     = { include = ["@web/*"] }
      actions      = ["read", "deploy"]
    }]
  }
}
