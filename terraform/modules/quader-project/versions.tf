# The provider's source address is the development address of cmd/terraform-provider-quader. The archive of a release
# (hack/release/terraform-module.sh) writes the address under which that release's provider is published instead
# (terraform-provider.md Q-TFP-40); a module and its provider are released together, with the same version.
terraform {
  required_version = ">= 1.11"

  required_providers {
    quader = {
      source = "terraform.local/quader/quader"
    }
  }
}
