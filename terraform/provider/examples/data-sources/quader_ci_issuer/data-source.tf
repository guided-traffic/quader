data "quader_ci_issuer" "gitlab" {
  name = "gitlab-com"
}

# The audience a job's ID token asks for.
output "gitlab_audience" {
  value = data.quader_ci_issuer.gitlab.allowed_audiences[0]
}
