# Development setup

TASK-1.14 completes this document with a first run and troubleshooting.

## Check the machine

```bash
make doctor
```

It checks Docker, the Kubernetes tools, memory, CPUs, disk space and the ports the stack uses.

- **FAIL** means the core profile cannot run. The command exits with an error.
- **WARN** means core can run but something else is affected, usually the `obs` or `kind` profile. The message names the profile.

| | Core profile | With obs or kind |
| --- | --- | --- |
| Memory for Docker | 8 GB | 12 GB |
| CPUs | 2, better 4 | 4 |
| Free disk | 20 GB | 50 GB |
| Tools | Docker, Compose v2 | also kubectl 1.30, kind 0.24, helm 3.14 |

The memory limits come from plan v3. The CPU, disk and tool version limits are estimates, to be revised when the stack has been measured.

The ports are listed in [dev/doctor/ports.go](../dev/doctor/ports.go). Ports held by tada's own containers do not count as conflicts. In WSL2, a port used by a Windows program may not be detected.

## WSL2 settings

WSL2 gives Linux half of the Windows machine's memory by default. If `make doctor` reports too little memory or CPU, put this in `%UserProfile%\.wslconfig` on Windows:

```ini
[wsl2]
memory=16GB
processors=8
```

Use at least `12GB` for obs or kind, leave Windows at least 4 GB, and do not set more processors than the machine has. Then run `wsl --shutdown` in PowerShell and start WSL again.

Free disk space inside WSL2 is only an upper limit, because the Linux disk is a file that grows on the Windows drive. `make doctor` therefore checks `C:` as well. If WSL is installed on another drive, check that one by hand.

## Reference machine

Output on the development machine (WSL2, Docker Engine inside Debian 13, no `.wslconfig` found) on 2026-12-18:

```text
Environment: WSL2

ok    Docker daemon         29.9.2
ok    Docker Compose        5.6
WARN  kubectl               not available: kubectl is not installed
      -> needed for the kind profile, core works without it; install 1.30 or newer: https://kubernetes.io/docs/tasks/tools/
WARN  kind                  not available: kind is not installed
      -> needed for the kind profile, core works without it; install 0.24 or newer: https://kind.sigs.k8s.io/docs/user/quick-start/#installation
WARN  helm                  not available: helm is not installed
      -> needed for the kind profile, core works without it; install 3.14 or newer: https://helm.sh/docs/intro/install/
ok    memory for Docker     16.7 GB
ok    CPUs for Docker       16
ok    free disk             860 GB (/var/lib/docker)
ok    free disk on Windows  239 GB (C:)
ok    ports                 all 23 available

0 failed, 3 warnings. The core profile can run.
```

### Memory budget

Plan v3 section 19 asks: is 8 GB (core) / 12 GB (with obs and kind) available to Docker under WSL2?

**Yes.** Docker can use 16.7 GB on this machine without any `.wslconfig` change. That memory is shared with everything else running in WSL, such as editors and Go builds, so about 4.7 GB is left for those when the stack uses the full 12 GB. Whether the stack stays within 8 and 12 GB is not known yet; TASK-1.7 and TASK-1.9 measure it.
