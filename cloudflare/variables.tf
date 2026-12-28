variable "api_token" {
  description = "Cloudflare API token with only the Zero Trust and tunnel permissions; no DNS."
  type        = string
  sensitive   = true
}

variable "account_id" {
  description = "Cloudflare account ID."
  type        = string
  sensitive   = true
}

variable "server_ip" {
  description = "Public IPv4 of the server."
  type        = string
  sensitive   = true
}

variable "pocket_id_client_secret" {
  description = "What Cloudflare signs in to Pocket ID with; pocket-id/ sets the same one there."
  type        = string
  sensitive   = true

  validation {
    condition     = can(regex("^[A-Za-z0-9]{32,}$", var.pocket_id_client_secret))
    error_message = "The GitHub secret CLOUDFLARE_ONE_CLIENT_SECRET is missing or not 32+ letters and digits."
  }
}
