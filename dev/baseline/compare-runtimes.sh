#!/usr/bin/env bash
# Run all checks of market-radar in its sandbox image under runc and gVisor, in
# turn, and compare results, time and memory (TASK-12.1). Costs nothing.
# Usage: dev/baseline/compare-runtimes.sh <image> <directory for the results> [rounds]
set -euo pipefail

image=$1 out=$2 rounds=${3:-3}
mkdir -p "$out"
box=tada-compare-$$
trap 'docker rm --force "$box" >/dev/null 2>&1 || true' EXIT
printf 'round\truntime\tstep\tresult\tseconds\n' | tee "$out/steps.tsv"
printf 'round\truntime\tpeak_mb\twithout_cache_mb\tpeak_processes\n' >"$out/memory.tsv"

for ((round = 1; round <= rounds; round++)); do
  for runtime in runc runsc; do
    # The same limits as a run of the agent, see run.go. --init removes ended
    # processes, which a test of market-radar needs.
    docker run --detach --init --name "$box" --runtime "$runtime" --network none --cap-drop ALL \
      --security-opt no-new-privileges --cpus 4 --memory 8g --memory-swap 8g --pids-limit 2048 \
      --entrypoint sleep "$image" infinity >/dev/null
    id=$(docker inspect --format '{{.Id}}' "$box")
    cgroup=/sys/fs/cgroup/system.slice/docker-$id.scope
    # memory.peak counts cached files too, so the rest is sampled as well.
    (
      top=0
      while read -r used < <(awk '$1 == "anon" || $1 == "shmem" { n += $2 } END { print n }' "$cgroup/memory.stat" 2>/dev/null) && [[ -n $used ]]; do
        ((used <= top)) || { top=$used; echo "$top" >"$out/used"; }
        sleep 0.5
      done
    ) &
    step() {
      local name=$1 start result=PASS; shift
      start=$(date +%s%N)
      docker exec "$box" "$@" >"$out/$round-$runtime-$name.log" 2>&1 || result=FAIL
      printf '%s\t%s\t%s\t%s\t%.1f\n' "$round" "$runtime" "$name" "$result" "$((($(date +%s%N) - start) / 1000000))e-3" | tee -a "$out/steps.tsv"
    }
    step git-status git status --short
    step ruff uv run ruff check
    step mypy uv run mypy
    step layers uv run lint-imports
    step pytest uv run pytest -q -rA --tb=short
    step web-tests pnpm -C web test
    step web-build pnpm -C web build
    printf '%s\t%s\t%d\t%d\t%d\n' "$round" "$runtime" "$(($(<"$cgroup/memory.peak") / 1000000))" "$(($(<"$out/used") / 1000000))" "$(<"$cgroup/pids.peak")" >>"$out/memory.tsv"
    docker rm --force "$box" >/dev/null
    wait
    rm "$out/used"
  done
  # Which tests ended differently?
  for runtime in runc runsc; do
    grep -E '^(PASSED|FAILED|ERROR|SKIPPED|XFAIL|XPASS) ' "$out/$round-$runtime-pytest.log" | sort >"$out/$round-$runtime-tests.txt" || true
  done
  diff "$out/$round-runc-tests.txt" "$out/$round-runsc-tests.txt" >"$out/$round-difference.txt" && echo "round $round: $(wc -l <"$out/$round-runc-tests.txt") tests, the same results" || echo "round $round: DIFFERENT, see $out/$round-difference.txt"
done
cat "$out/memory.tsv"
