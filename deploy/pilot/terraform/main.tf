# The two servers of the pilot (ADR-0005), their private network and the Cloud
# Firewalls. How the servers are set up is in ../platform and ../sandbox.
#
# The Cloud Firewall does not filter the private network, the metadata address
# or Hetzner's DNS. The firewalls on the servers do.

locals {
  # Keep equal to ../common/addresses.env.
  platform_ip = "10.77.0.2"
  sandbox_ip  = "10.77.0.3"
  everywhere  = ["0.0.0.0/0", "::/0"]

  # Every process on the server can read this, and on the sandbox server so can
  # whoever escapes. So it has no secret, and nothing that is worth reading.
  user_data = <<-EOT
    #cloud-config
    ssh_pwauth: false
    disable_root: false
  EOT
}

resource "hcloud_ssh_key" "admin" {
  for_each   = var.admin_ssh_keys
  name       = "tada-${each.key}"
  public_key = each.value
}

resource "hcloud_network" "pilot" {
  name     = "tada-pilot"
  ip_range = "10.77.0.0/16"
}

resource "hcloud_network_subnet" "pilot" {
  network_id   = hcloud_network.pilot.id
  type         = "cloud"
  network_zone = "eu-central"
  ip_range     = "10.77.0.0/24"
}

resource "hcloud_firewall" "platform" {
  name = "tada-platform"

  # WireGuard does not answer a packet without a known key.
  rule {
    description = "VPN"
    direction   = "in"
    protocol    = "udp"
    port        = "51820"
    source_ips  = local.everywhere
  }

  dynamic "rule" {
    for_each = length(var.bootstrap_ssh_from) > 0 ? [1] : []
    content {
      description = "SSH until the VPN works"
      direction   = "in"
      protocol    = "tcp"
      port        = "22"
      source_ips  = var.bootstrap_ssh_from
    }
  }

  dynamic "rule" {
    for_each = {
      "HTTPS"             = ["tcp", "443"]
      "Debian's packages" = ["tcp", "80"]
      "Mail with alerts"  = ["tcp", "587"]
      "DNS"               = ["udp", "53"]
      "DNS over TCP"      = ["tcp", "53"]
      "Time"              = ["udp", "123"]
    }
    content {
      description     = rule.key
      direction       = "out"
      protocol        = rule.value[0]
      port            = rule.value[1]
      destination_ips = local.everywhere
    }
  }
}

resource "hcloud_firewall" "sandbox" {
  name = "tada-sandbox"

  # No rule for "in": nothing gets in from the internet, ever.

  # A list without an entry for "out" would allow everything. This one allows
  # nothing new, because the private network is not filtered anyway.
  rule {
    description     = "Nothing but the private network"
    direction       = "out"
    protocol        = "icmp"
    destination_ips = ["${local.platform_ip}/32"]
  }

  dynamic "rule" {
    for_each = var.sandbox_maintenance ? {
      "Maintenance: HTTPS"             = ["tcp", "443"]
      "Maintenance: Debian's packages" = ["tcp", "80"]
      "Maintenance: time"              = ["udp", "123"]
    } : {}
    content {
      description     = rule.key
      direction       = "out"
      protocol        = rule.value[0]
      port            = rule.value[1]
      destination_ips = local.everywhere
    }
  }
}

resource "hcloud_server" "platform" {
  name               = "tada-platform"
  server_type        = var.platform_server_type
  image              = "debian-13"
  location           = var.location
  ssh_keys           = [for key in hcloud_ssh_key.admin : key.id]
  user_data          = local.user_data
  firewall_ids       = [hcloud_firewall.platform.id] # before the first start
  delete_protection  = var.protect
  rebuild_protection = var.protect

  public_net {
    ipv4_enabled = true
    ipv6_enabled = false
  }

  network {
    subnet_id = hcloud_network_subnet.pilot.id
    ip        = local.platform_ip
    alias_ips = []
  }

  # A changed key or a newer image must not replace a server. Keys of running
  # servers are in ~/.ssh/authorized_keys.
  lifecycle {
    ignore_changes = [ssh_keys, user_data, image]
  }
}

resource "hcloud_server" "sandbox" {
  name               = "tada-sandbox"
  server_type        = var.sandbox_server_type
  image              = "debian-13"
  location           = var.location
  ssh_keys           = [for key in hcloud_ssh_key.admin : key.id]
  user_data          = local.user_data
  firewall_ids       = [hcloud_firewall.sandbox.id]
  delete_protection  = var.protect
  rebuild_protection = var.protect

  # Only for updates; the firewall closes it otherwise.
  public_net {
    ipv4_enabled = true
    ipv6_enabled = false
  }

  network {
    subnet_id = hcloud_network_subnet.pilot.id
    ip        = local.sandbox_ip
    alias_ips = []
  }

  lifecycle {
    ignore_changes = [ssh_keys, user_data, image]
  }
}
