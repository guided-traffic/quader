terraform {
  required_providers {
    quader = {
      # The provider's address in your installation's Terraform repository, and the installation's version.
      source  = "quader.example.com/quader/quader" # example
      version = "0.250.0"                          # example
    }
  }
}

# The token comes from QUADER_TOKEN or TF_TOKEN_quader_example_com, never from the code.
provider "quader" {
  endpoint = "https://quader.example.com" # example; default: QUADER_ENDPOINT
}
