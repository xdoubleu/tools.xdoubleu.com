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

variable "identity_provider_id" {
  description = "ID of Pocket ID as identity provider. Made by hand, so its client secret stays out of the state."
  type        = string
}

variable "enrollment_app_id" {
  description = "ID of the device enrollment application Cloudflare made with the organization; only used to import it."
  type        = string
}
