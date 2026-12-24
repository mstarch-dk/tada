variable "location" {
  description = "Location of both servers. They must be in one network zone."
  type        = string
  default     = "hel1"
}

variable "platform_server_type" {
  description = "4 vCPU and 8 GB: all services of tada, without sandboxes."
  type        = string
  default     = "cpx32"
}

variable "sandbox_server_type" {
  description = "8 vCPU and 16 GB: two agents on market-radar may use 14 GB, because their files are in memory."
  type        = string
  default     = "cpx42"
}

variable "admin_ssh_keys" {
  description = "Public SSH keys of the people who operate the servers, by name."
  type        = map(string)

  validation {
    condition     = length(var.admin_ssh_keys) > 0 && alltrue([for key in values(var.admin_ssh_keys) : startswith(key, "ssh-ed25519 ") || startswith(key, "sk-ssh-ed25519")])
    error_message = "Give at least one public key, of type ed25519."
  }
}

variable "bootstrap_ssh_from" {
  description = "Addresses that may use SSH on the platform server before the VPN works. Empty it afterwards."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for source in var.bootstrap_ssh_from : can(regex("/32$", source))])
    error_message = "Only single IPv4 addresses, such as 203.0.113.7/32."
  }
}

variable "sandbox_maintenance" {
  description = "Opens the way out of the sandbox server, for updates. Only while no sandbox runs."
  type        = bool
  default     = false
}

variable "protect" {
  description = "Hetzner refuses to delete or rebuild the servers."
  type        = bool
  default     = true
}
