terraform {
  required_version = ">= 1.17.0, < 2.0.0"

  # The path is in your private directory; terraform.sh gives it.
  backend "local" {}

  required_providers {
    hcloud = {
      source  = "hetznercloud/hcloud"
      version = "1.71.0" # with checksums in .terraform.lock.hcl
    }
  }
}

# The token comes from the variable HCLOUD_TOKEN, never from a file here.
provider "hcloud" {}
