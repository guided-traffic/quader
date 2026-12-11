output "project" {
  description = "The project's key."
  value       = quader_project.this.key
}

output "repositories" {
  description = "Per format: the keys of its repositories (null for a class the format lacks) and address, the client address of the virtual repository, else of the local one, as the screens show it."
  value = {
    for f in local.formats : f => {
      local   = quader_repository.local[f].key
      remote  = contains(local.remotes, f) ? quader_repository.remote[f].key : null
      virtual = contains(local.virtuals, f) ? quader_repository.virtual[f].key : null
      address = format("%s%s",
        data.quader_format.this[f].base_url != null ? data.quader_format.this[f].base_url : "",
        replace(replace(data.quader_format.this[f].protocol_base_path, "{project}", quader_project.this.key), "{key}",
        contains(local.virtuals, f) ? quader_repository.virtual[f].key : quader_repository.local[f].key),
      )
    }
  }
}

output "publisher" {
  description = "The CI mapping of the publisher, <project>/<issuer>/<name>; null without a publisher."
  value       = var.publisher == null ? null : quader_project_ci_mapping.publisher[0].id
}
