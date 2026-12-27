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
