# Apart from infra/, whose failed apply rebuilds the server: a hiccup at
# Cloudflare must never do that. Own state, own job (cloudflare-apply).
terraform {
  required_version = ">= 1.10.0"

  # Same bucket and flags as infra/versions.tf, which explains them.
  backend "s3" {
    bucket = "tools-xdoubleu-com-tfstate"
    key    = "cloudflare/terraform.tfstate"
    region = "auto"

    use_lockfile = true

    skip_credentials_validation = true
    skip_region_validation      = true
    skip_requesting_account_id  = true
    skip_s3_checksum            = true
  }

  required_providers {
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5.30"
    }
  }
}

provider "cloudflare" {
  api_token = var.api_token
}
