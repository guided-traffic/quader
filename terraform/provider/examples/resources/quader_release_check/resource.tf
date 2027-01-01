# An installation without a way to the internet: Quader does not look for a newer version of itself.
resource "quader_release_check" "this" {
  enabled = false
}
