# Apart from infra/, whose failed apply rebuilds the server. Own state, own job
# (pocket-id-apply).
terraform {
  required_version = ">= 1.11.0" # lifecycle's destroy = false

  # Same bucket and flags as infra/versions.tf, which explains them.
  backend "s3" {
    bucket = "tools-xdoubleu-com-tfstate"
    key    = "pocket-id/terraform.tfstate"
    region = "auto"

    use_lockfile = true

    skip_credentials_validation = true
    skip_region_validation      = true
    skip_requesting_account_id  = true
    skip_s3_checksum            = true
  }

  required_providers {
    pocketid = {
      source  = "pocket-id/pocketid"
      version = "~> 3.2"
    }
  }
}

# Signs in as the client `opentofu` with the job's own GitHub token: no key.
provider "pocketid" {
  base_url = "https://id.xdoubleu.com"
}
