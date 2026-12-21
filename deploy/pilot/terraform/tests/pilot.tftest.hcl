# Run by `make pilot-test`, without credentials: the provider is a stand-in.
mock_provider "hcloud" {}

variables {
  admin_ssh_keys = { test = "ssh-ed25519 AAAAexample test" }
}

run "normal_operation" {
  command = plan

  assert {
    condition     = [for r in hcloud_firewall.platform.rule : "${r.protocol}/${r.port}" if r.direction == "in"] == ["udp/51820"]
    error_message = "Only the VPN may be reachable from the internet."
  }
  assert {
    condition     = length([for r in hcloud_firewall.sandbox.rule : r if r.direction == "in"]) == 0
    error_message = "Nothing may reach the sandbox server from the internet."
  }
  # An empty list would allow everything.
  assert {
    condition     = [for r in hcloud_firewall.sandbox.rule : one(r.destination_ips) if r.direction == "out"] == ["10.77.0.2/32"]
    error_message = "The sandbox server must have no way out."
  }
  assert {
    condition     = alltrue([for s in [hcloud_server.platform, hcloud_server.sandbox] : s.delete_protection && s.rebuild_protection && one(s.public_net).ipv6_enabled == false])
    error_message = "Both servers are protected, and without IPv6, for which there are no rules."
  }
  # Any line that is added here must be looked at: the metadata address serves it.
  assert {
    condition     = alltrue([for s in [hcloud_server.platform, hcloud_server.sandbox] : sha256(s.user_data) == sha256("#cloud-config\nssh_pwauth: false\ndisable_root: false\n")])
    error_message = "User data changed. It must never have a secret."
  }
}

run "maintenance" {
  command = plan
  variables {
    sandbox_maintenance = true
  }
  assert {
    condition     = length([for r in hcloud_firewall.sandbox.rule : r if r.direction == "out"]) == 4 && length([for r in hcloud_firewall.sandbox.rule : r if r.direction == "in"]) == 0
    error_message = "Maintenance opens the way out, and nothing else."
  }
}

run "bootstrap_is_for_one_address" {
  command = plan
  variables {
    bootstrap_ssh_from = ["0.0.0.0/0"]
  }
  expect_failures = [var.bootstrap_ssh_from]
}
