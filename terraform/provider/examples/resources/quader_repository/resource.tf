# A local repository the team publishes to, a remote of the public registry and a virtual repository over both.
resource "quader_repository" "npm_local" {
  project = quader_project.web.key
  key     = "npm-local"
  format  = "npm"
  class   = "local"
}

resource "quader_repository" "npm_remote" {
  project = quader_project.web.key
  key     = "npm-remote"
  format  = "npm"
  class   = "remote"
  remote = {
    url = "https://registry.npmjs.org/"
  }
}

resource "quader_repository" "npm" {
  project = quader_project.web.key
  key     = "npm"
  format  = "npm"
  class   = "virtual"
  virtual = {
    members       = [quader_repository.npm_local.key, quader_repository.npm_remote.key]
    deploy_target = quader_repository.npm_local.key
  }
}

# A remote that signs in upstream: the password is write-only and stays out of the plan and the state.
variable "partner_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "quader_repository" "npm_partner" {
  project                    = quader_project.web.key
  key                        = "npm-partner"
  format                     = "npm"
  class                      = "remote"
  remote_password_wo         = var.partner_password
  remote_password_wo_version = 1 # raise it to send a new password
  remote = {
    url       = "https://npm.partner.example.com/" # example
    auth_mode = "basic"
    username  = "quader"
  }
}

# A remote that sends custom headers: the plain ones in the block, the sensitive values write-only by name.
variable "partner_header_secrets" {
  type      = map(string)
  sensitive = true
  ephemeral = true
}

resource "quader_repository" "npm_partner_headers" {
  project                   = quader_project.web.key
  key                       = "npm-partner-headers"
  format                    = "npm"
  class                     = "remote"
  remote_headers_wo         = var.partner_header_secrets # for example { "X-Api-Key" = "..." }
  remote_headers_wo_version = 1                          # raise it to send new values
  remote = {
    url     = "https://npm.partner.example.com/" # example
    headers = [{ name = "X-Tenant", value = "web" }]
  }
}
