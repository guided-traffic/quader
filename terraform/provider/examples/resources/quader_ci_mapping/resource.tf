# Every protected pipeline of one GitLab group reads the installation's shared repositories through a policy.
resource "quader_ci_mapping" "read_shared" {
  issuer   = "gitlab-com"
  name     = "acme-read-shared"
  priority = 100
  match = jsonencode({
    all = [
      { claim = "namespace_id", equals = "1234" },
      { claim = "ref_protected", equals = true },
    ]
  })
  labels          = { "1234" = "acme" }
  max_ttl_seconds = 3600
  grants = {
    policies = ["ci-read"]
  }
}
