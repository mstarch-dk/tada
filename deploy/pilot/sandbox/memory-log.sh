#!/usr/bin/env bash
# Record for each container that ran out of memory whether it reached its own
# limit (`own <id>`) or the server had none left (`server <id>`). The kernel
# says it in a line like this, with global_oom in place of oom_memcg if it was
# the server:
#   oom-kill:constraint=CONSTRAINT_MEMCG,...,oom_memcg=/system.slice/docker-<id>.scope,task_memcg=/system.slice/docker-<id>.scope,task=...
# docker-proxy reads the file. It begins again with each start of the server.
set -euo pipefail
file=${1:-/etc/tada/memory-log}
: >"$file"
chmod 644 "$file"
journalctl --dmesg --follow --lines=all --output=cat | while IFS= read -r line; do
  [[ $line =~ oom-kill:.*,task_memcg=[^,]*docker-([0-9a-f]{64})\.scope ]] || continue
  id=${BASH_REMATCH[1]}
  whose=server
  if [[ $line =~ ,oom_memcg=[^,]*docker-$id\.scope ]]; then whose=own; fi
  echo "$whose $id" >>"$file"
done
