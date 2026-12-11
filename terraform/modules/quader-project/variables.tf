# The plain path needs key, the members and formats (terraform-provider.md R-TFP-011); every other input has a default.

variable "key" {
  type        = string
  description = "The project's key: lower-case letters and digits, words joined by -, 2 to 32 characters. A change creates a new project."
}

variable "display_name" {
  type        = string
  default     = null
  description = "The name the screens show. Unset: the key."
}

variable "description" {
  type        = string
  default     = null
  description = "What the project is for. Unset keeps the server's value."
}

variable "visibility" {
  type        = string
  default     = null
  description = "Who sees the project besides its members: private, internal or public. Unset: the installation's default level."

  validation {
    condition     = var.visibility == null || contains(["private", "internal", "public"], coalesce(var.visibility, "private"))
    error_message = "The visibility is private, internal or public."
  }
}

variable "owners" {
  type        = list(string)
  default     = []
  description = "The project's owners: user:<name> or group:<name>."
}

variable "maintainers" {
  type        = list(string)
  default     = []
  description = "The project's maintainers: user:<name> or group:<name>."
}

variable "developers" {
  type        = list(string)
  default     = []
  description = "The project's developers, who publish: user:<name> or group:<name>."
}

variable "readers" {
  type        = list(string)
  default     = []
  description = "The project's readers: user:<name> or group:<name>. A principal named in two lists gets the higher role."
}

variable "formats" {
  type        = list(string)
  default     = []
  description = "The formats of the project (npm, nuget, oci, …): per format a local repository <format>-local, a remote <format>-remote from the format's preset and a virtual <format> over both, each where the format has the class."

  validation {
    condition     = length(var.formats) == length(distinct(var.formats))
    error_message = "Each format is named once."
  }
}

variable "upstreams" {
  type = map(object({
    preset           = optional(string)
    url              = optional(string)
    username         = optional(string)
    password_version = optional(number)
  }))
  default     = {}
  description = <<-EOT
    Per format, where its remote fetches from. Unset: the format's default preset. preset names one of the installation's registry
    presets by its display name (OCI: Docker Hub, Quay, GitHub, GitLab), url any other upstream; username signs in with the password
    of upstream_passwords, which is sent when password_version is set and again whenever it is raised.
  EOT
}

variable "upstream_passwords" {
  type        = map(string)
  default     = {}
  sensitive   = true
  ephemeral   = true
  description = "Per format, the password or token of its remote's upstream. Ephemeral: it reaches neither the plan nor the state, only the write-only argument."
}

variable "publisher" {
  type = object({
    issuer          = string
    repository_id   = string
    repository_path = optional(string)
    branch          = optional(string, "main")
    environment     = optional(string)
    priority        = optional(number, 100)
  })
  default     = null
  description = <<-EOT
    The pipeline that publishes to the local repositories: a CI mapping of the project whose condition is the server's pick of the
    issuer's repository (its immutable ID, as the job's ID token carries it), the branch, its protection and the environment where
    given, and whose grant is deploy on the local repositories. repository_path is the label the screens show; unset, the ID.
  EOT
}
