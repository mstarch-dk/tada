output "platform_address" {
  description = "For the VPN, and for SSH until it works"
  value       = hcloud_server.platform.ipv4_address
}
