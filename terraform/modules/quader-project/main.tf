# The module quader-project (terraform-provider.md R-TFP-011): a project, its members and, per format, a local repository, a remote
# from the format's preset and a virtual over both, and, where a publisher is named, a CI mapping of the project whose condition is the
# server's pick of that pipeline and whose grant is deploy on the local repositories. Names are names (Q-TFP-42); a mapping's enabled is
# the server's (Q-TFP-43).

locals {
  formats = toset(var.formats)

  # The members by principal. Merged from the lowest role to the highest, so a principal named in two lists keeps the higher role.
  members = merge(
    { for p in var.readers : p => "reader" },
    { for p in var.developers : p => "developer" },
    { for p in var.maintainers : p => "maintainer" },
    { for p in var.owners : p => "owner" },
  )
}

resource "quader_project" "this" {
  key          = var.key
  display_name = coalesce(var.display_name, var.key)
  description  = var.description
  visibility   = var.visibility
}

resource "quader_project_member" "this" {
  for_each = local.members

  project   = quader_project.this.key
  principal = each.key
  role      = each.value
}

# The format's classes, its client address and what a grant's patterns match, from the installation's catalog.
data "quader_format" "this" {
  for_each = local.formats

  name = each.key
}

locals {
  classes  = { for f in local.formats : f => data.quader_format.this[f].classes }
  remotes  = toset([for f in local.formats : f if contains(local.classes[f], "remote")])
  virtuals = toset([for f in local.remotes : f if contains(local.classes[f], "virtual")])
}

resource "quader_repository" "local" {
  for_each = local.formats

  project = quader_project.this.key
  key     = "${each.key}-local"
  format  = each.key
  class   = "local"
}

# What a remote of the format would store in the project, and the installation's registry presets. It names the project's id,
# which is known once the project exists, so a first run reads it at apply.
data "quader_repository_defaults" "remote" {
  for_each = local.remotes

  project = quader_project.this.id
  format  = each.key
  class   = "remote"
}

locals {
  # Per format, the upstream: the url the code gives, else the preset it names, else the format's default preset.
  upstream = {
    for f in local.remotes : f => (
      try(var.upstreams[f].url, null) != null ? { url = var.upstreams[f].url, extra_hosts = [] } :
      try(var.upstreams[f].preset, null) != null ? one([
        for p in data.quader_repository_defaults.remote[f].registry_presets : { url = p.url, extra_hosts = p.extra_hosts }
        if p.display_name == var.upstreams[f].preset
      ]) :
      {
        url         = data.quader_repository_defaults.remote[f].repository.remote.url
        extra_hosts = data.quader_repository_defaults.remote[f].repository.remote.extra_hosts
      }
    )
  }
}

resource "quader_repository" "remote" {
  for_each = local.remotes

  project = quader_project.this.key
  key     = "${each.key}-remote"
  format  = each.key
  class   = "remote"

  # The password only through the ephemeral variable, into the write-only argument: in no plan and no state (R-TFP-008).
  remote_password_wo         = lookup(var.upstream_passwords, each.key, null)
  remote_password_wo_version = try(var.upstreams[each.key].password_version, null)

  remote = {
    url         = local.upstream[each.key].url
    extra_hosts = local.upstream[each.key].extra_hosts
    username    = try(var.upstreams[each.key].username, null)
    auth_mode = (
      try(var.upstreams[each.key].username, null) != null ? "basic" :
      try(var.upstreams[each.key].password_version, null) != null ? "bearer" : null
    )
  }

  lifecycle {
    precondition {
      condition     = local.upstream[each.key] != null
      error_message = "The installation has no ${each.key} registry preset named ${try(var.upstreams[each.key].preset, "")}."
    }
  }
}

resource "quader_repository" "virtual" {
  for_each = local.virtuals

  project = quader_project.this.key
  key     = each.key
  format  = each.key
  class   = "virtual"

  virtual = {
    members       = [quader_repository.local[each.key].key, quader_repository.remote[each.key].key]
    deploy_target = quader_repository.local[each.key].key
  }
}

# The publisher's condition, by the server's rule of a pick (R-CI-038): no copy of a CI system's claims lives here (Q-TFP-41).
data "quader_ci_pick" "publisher" {
  count = var.publisher == null ? 0 : 1

  project         = quader_project.this.id
  issuer          = var.publisher.issuer
  repository_id   = var.publisher.repository_id
  repository_path = coalesce(var.publisher.repository_path, var.publisher.repository_id)
  branch          = var.publisher.branch
  environment     = var.publisher.environment
  write           = true
}

resource "quader_project_ci_mapping" "publisher" {
  count = var.publisher == null ? 0 : 1

  project  = quader_project.this.key
  issuer   = var.publisher.issuer
  name     = "publish"
  priority = var.publisher.priority
  match    = data.quader_ci_pick.publisher[0].match
  labels   = data.quader_ci_pick.publisher[0].labels

  grants = {
    inline = [
      for f in sort(tolist(local.formats)) : {
        repositories = [quader_repository.local[f].key]
        packages     = data.quader_format.this[f].pattern_subject == "path" ? null : { include = ["**"] }
        paths        = data.quader_format.this[f].pattern_subject == "path" ? { include = ["**"] } : null
        actions      = ["read", "deploy"]
      }
    ]
  }

  lifecycle {
    precondition {
      condition     = length(local.formats) > 0
      error_message = "A publisher publishes to the local repositories: name at least one format."
    }
  }
}
