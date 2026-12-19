#!/usr/bin/env bash
# Show what an agent in an OpenHands container does or did. Only reads.
# Made for the runs of dev/baseline (TASK-6); remove it when tada shows its runs itself.
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: dev/inspect-agent.sh [-w] [-n count] <command> [run]

  ls              running runs and the latest saved ones (default)
  status [run]    state, limits, cost, the agent's task list, changed files
  events [run]    timeline of what the agent did, with results
  show [run] <#>  one event in full, by its number in the timeline
  diff [run]      the change so far
  calls [run]     the model calls

  -w        refresh every 5 seconds
  -n count  number of lines for ls, events and calls (default 20, 0 for all)

run is a part of the name, such as 12 or calendar-ics, or the full name of any
container with an OpenHands agent server. Default: the newest run, running ones first.
Saved runs are read from ~/tada-baseline/runs, or from $BASELINE_RUNS.
USAGE
}
die() { echo "inspect-agent: $*" >&2; exit 1; }

runs=${BASELINE_RUNS:-$HOME/tada-baseline/runs}
label=tada-baseline.run
watching='' count='' args=()
while (($#)); do
  case $1 in
    -w) watching=1 ;;
    -n) count=${2:-}; [[ $count =~ ^[0-9]+$ ]] || die '-n needs a number'; shift ;;
    -h | --help) usage; exit ;;
    -*) die "unknown option $1; see --help" ;;
    *) args+=("$1") ;;
  esac
  shift
done
set -- "${args[@]}"
command=${1:-ls}
(( $# )) && shift
case $command in ls | status | events | show | diff | calls) ;; *) die "unknown command $command; see --help" ;; esac

if [[ $watching ]]; then
  # watch shows the top of the output, so the newest lines must fit.
  lines=$(tput lines 2>/dev/null || echo 24)
  [[ $count ]] || count=$((lines > 24 ? 20 : lines - 4))
  ((count > 0)) || count=0
  exec watch -t -x -n 5 "$0" -n "$count" "$command" "$@"
fi
count=${count:-20}
# Lines are cut at the width of the terminal, and not when the output is piped.
width=0
if [[ -t 1 ]]; then width=$(tput cols 2>/dev/null || echo 160); elif [[ ${COLUMNS:-} ]]; then width=$COLUMNS; fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# clean removes escape sequences and control characters: what the agent wrote
# must not control the terminal. In a diff a carriage return stays visible.
clean() {
  CR=${1:-} perl -CSD -pe 'no warnings; s/\r/$ENV{CR}/g; s/\e\[[0-?]*[ -\/]*[@-~]//g; s/\e\][^\a\e]*(\a|\e\\)?//g; s/(?![\t\n])[\p{Cc}\p{Cf}]//g'
}
cut_lines() {
  if ((width)); then WIDTH=$width perl -CSD -pe 'no warnings; chomp; $_ = substr($_, 0, $ENV{WIDTH}) . "\n"'; else cat; fi
}
last() { if ((count)); then tail -n "$count"; else cat; fi }

# live: "<run> <container>" for every running agent of the baseline, newest first
live() {
  docker ps --filter "label=$label" --format "{{.Label \"$label\"}} {{.Names}}" 2>/dev/null | grep -- '-agent$' || true
}
# saved: the names of the saved runs, newest first. The name ends with the start time.
saved() {
  [[ -d $runs ]] || return 0
  find "$runs" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' |
    sed -E 's/^(.*-([0-9]{4}-[0-9]{6}))$/\2 \1/; t; s/^/0 /' | sort -r | cut -d' ' -f2-
}

# find_run sets run, container (empty for a saved run) and dir (may not exist).
find_run() {
  local want=${1:-} all name
  all=$({ live | cut -d' ' -f1; saved; } | awk '!seen[$0]++')
  run=''
  if [[ -z $want ]]; then
    run=$(head -n 1 <<<"$all")
    [[ $run ]] || die "no runs, neither running nor in $runs"
  else
    want=${want#tada-baseline-} want=${want%-agent}
    while read -r name; do [[ $name == "$want" ]] && { run=$name; break; }; done <<<"$all"
    [[ $run ]] || while read -r name; do [[ $name == "$want"* ]] && { run=$name; break; }; done <<<"$all"
    # Without the start time, or "17" would find a run that started at 17:00.
    [[ $run ]] || while read -r name; do
      [[ $(sed -E 's/-[0-9]{4}-[0-9]{6}$//' <<<"$name") == *"$want"* ]] && { run=$name; break; }
    done <<<"$all"
  fi
  if [[ -z $run ]]; then
    [[ $(docker inspect --type container --format '{{.State.Running}}' "$1" 2>/dev/null) == true ]] ||
      die "no run or running container matches \"$1\"; see: $0 ls"
    run=$1 container=$1 dir=/nonexistent
    return
  fi
  container=$(live | awk -v run="$run" '$1 == run {print $2; exit}')
  dir=$runs/$run
  if [[ $container ]]; then
    # The proxy writes to the directory of the run, also with another -out.
    local mount
    mount=$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/run-data"}}{{.Source}}{{end}}{{end}}' "${container%-agent}-proxy" 2>/dev/null || true)
    dir=${mount:-$dir}
  fi
}

# The newest conversation in the container; the path is relative to the directory of the server.
in_conversation() {
  docker exec "$container" sh -c 'cd "$(ls -td "${OH_CONVERSATIONS_PATH:-workspace/conversations}"/*/ 2>/dev/null | head -n 1)" 2>/dev/null && '"$1" 2>/dev/null || true
}

# Every event on a line, also when the last one is only half written.
load_events() {
  if [[ $container ]]; then
    in_conversation "find events -name 'event-*.json' | sort | xargs -r grep -h ''" | jq -cR 'fromjson? // empty'
  elif [[ -s $dir/events.json ]]; then
    jq -c '.[]' "$dir/events.json"
  fi >"$tmp/events"
}
load_calls() {
  if [[ -r $dir/calls.jsonl ]]; then jq -cR 'fromjson? // empty' "$dir/calls.jsonl"; fi >"$tmp/calls"
}

# load_info writes one object for running and saved runs. A limit that is not known is null.
load_info() {
  if [[ -z $container && -s $dir/result.json ]]; then
    jq '{status: .agent_status, stopped_by, error, patch_refused, model, effort, currency, seconds, files,
         max_cost: .limit_cost, max_minutes: .limit_minutes, max_steps: .limit_steps}' "$dir/result.json" >"$tmp/info"
    return
  fi
  if [[ -z $container ]]; then
    local state=interrupted
    # The directory exists before the images are built.
    [[ -e $dir/calls.jsonl || -z $(find "$dir" -maxdepth 0 -mmin -15) ]] || state='starting, or interrupted'
    jq -n --arg state "$state" '{status: $state}' >"$tmp/info"
    return
  fi
  local started proxy
  started=$(docker inspect --format '{{.State.StartedAt}}' "$container")
  # Only the arguments: the environment has the token of the run.
  proxy=$(docker inspect --format '{{json .Args}}' "${container%-agent}-proxy" 2>/dev/null) || proxy='[]'
  in_conversation 'cat base_state.json' >"$tmp/state"
  jq -e . "$tmp/state" >/dev/null 2>&1 || echo '{}' >"$tmp/state"
  jq --arg started "$started" --argjson proxy "$proxy" '
    def arg($name): ($proxy | index($name)) as $i | if $i then $proxy[$i + 1] else null end;
    def minutes: capture("^((?<h>[0-9]+)h)?((?<m>[0-9]+)m)?") | (.h // "0" | tonumber) * 60 + (.m // "0" | tonumber);
    {status: (.execution_status // "starting"), model: (arg("-model") // .agent.llm.model), effort: arg("-effort"),
     seconds: (now - ($started[0:19] + "Z" | fromdate)), max_steps: .max_iterations, workdir: .workspace.working_dir,
     max_cost: (arg("-limit") | if . then tonumber else null end),
     # The proxy lives ten minutes longer than the run may.
     max_minutes: (arg("-lifetime") | if . then minutes - 10 else null end)}' "$tmp/state" >"$tmp/info"
}

in_repo() {
  docker exec --workdir "$workdir" "$container" "$@" 2>/dev/null || true
}
load_workdir() {
  workdir=$(jq -r '.workdir // empty' "$tmp/info")
  [[ $workdir ]] || workdir=/workspace/repo
}

# shellcheck disable=SC2016
defs='
  def text: if type == "array" then map(.text // "[\(.type)]") | join("\n") elif type == "string" then . else "" end;
  def line: gsub("\\s+"; " ") | sub("^ "; "");
  def epoch: .timestamp[0:19] + "Z" | fromdate;
  def clock: strflocaltime("%H:%M:%S");
  def pad($n): tostring | if length < $n then . + " " * ($n - length) else . end;
  def left($n): tostring | if length < $n then " " * ($n - length) + . else . end;
  def duration: floor | if . >= 3600 then "\(. / 3600 | floor) h \(. % 3600 / 60 | floor) min" elif . >= 60 then "\(. / 60 | floor) min \(. % 60) s" else "\(.) s" end;
  def money: . * 10000 | round / 10000;
  def what: .summary // (.action | .command // .message // .kind // "") | line;
  # results: the answer to each action. A rejected call has no action_id.
  def results: reduce (.[] | select(.action_id or (.kind == "AgentErrorEvent" and .tool_call_id))) as $e ({}; .[$e.action_id // $e.tool_call_id] = $e);
  def outcome: if . == null then "..."
    elif .kind == "AgentErrorEvent" then "error"
    elif .observation.timeout then "timeout"
    elif (.observation.exit_code // 0) == -1 then "running"
    elif (.observation.exit_code // 0) != 0 then "exit \(.observation.exit_code)"
    elif .observation.is_error then "error"
    elif .observation then "ok" else .kind end;
'

show_ls() {
  local name
  printf '%-58s %-26s %6s %9s %8s\n' RUN STATE CALLS COST TIME
  {
    live | cut -d' ' -f1
    saved | last_first
  } | awk '!seen[$0]++' | while read -r name; do
    find_run "$name"
    load_info
    load_calls
    jq -rs --arg run "$run" --slurpfile info "$tmp/info" "$defs"'
      $info[0] as $i | map(select(.refused | not))
      | (if $i.stopped_by == "agent" or ($i.stopped_by | not) then $i.status else "\($i.status), \($i.stopped_by)" end) as $state
      | "\($run | pad(58)) \($state | pad(26)) \(length | left(6)) \(map(.cost) | add // 0 | . * 1000 | round / 1000 | left(9)) \(if $i.seconds then $i.seconds / 60 | round | "\(.) min" else "" end | left(8))"' "$tmp/calls"
  done
}
last_first() { if ((count)); then head -n "$count"; else cat; fi }

show_status() {
  load_info; load_events; load_calls; load_workdir
  jq -rn --arg run "$run" --slurpfile info "$tmp/info" --slurpfile events "$tmp/events" --slurpfile calls "$tmp/calls" "$defs"'
    def of($max): if $max then " of \($max)" else "" end;
    $info[0] as $i | ($calls | map(select(.refused | not))) as $c | ($events | results) as $r
    | ($events | map(select(.kind == "ActionEvent"))) as $a
    | "run       \($run)",
      "state     \($i.status)\(if $i.stopped_by then ", stopped by: \($i.stopped_by)" else "" end)",
      ($i.error // empty | "error     \(line)"),
      ($i.patch_refused // empty | "REFUSED   do not use the patch: \(line)"),
      "model     \($i.model // "unknown")\(if ($i.effort // "") != "" then ", thinking \($i.effort)" else "" end)",
      "time      \(if $i.seconds then $i.seconds | duration else "unknown" end)\(if $i.max_minutes then " of \($i.max_minutes) min" else "" end)",
      # Several actions can come from one answer of the model, which is one step.
      "steps     \($a | map(.llm_response_id // .id) | unique | length)\(of($i.max_steps)), with \($a | length) actions",
      (if ($calls | length) == 0 then "cost      unknown, no calls recorded" else
        "cost      \($c | map(.cost) | add // 0 | money)\(of($i.max_cost))\(if $i.currency then " \($i.currency)" else "" end) in \($c | length) calls",
        "tokens    \($c | map(.usage.input_tokens) | add // 0) in, \($c | map(.usage.cache_read_input_tokens) | add // 0) from cache, \($c | map(.usage.output_tokens) | add // 0) out",
        "problems  \($c | map(select(.status != 200)) | length) failed calls, \($c | map(select(.stop_reason == "max_tokens")) | length) cut off, \($calls | map(select(.refused)) | length) refused" end),
      ($events | last // empty | "last      \(epoch | clock)\(if $i.workdir then ", \(now - epoch | duration) ago" else "" end)"),
      ($a | last // empty | "action    \(.tool_name) [\($r[.id] // $r[.tool_call_id // ""] | outcome)]: \(what)"),
      ($a | map(select(.tool_name == "task_tracker" and (.action.task_list | length) > 0)) | last // empty
        | "", "Task list", (.action.task_list[] | "  [\({done: "x", in_progress: ">"}[.status] // " ")] \(.title | line)")),
      "", "Changed files"'
  if [[ $container ]]; then
    in_repo git --no-optional-locks status --short | sed 's/^/  /'
  else
    jq -r '.files[]? | "  " + .' "$tmp/info"
  fi
}

show_events() {
  load_events
  echo "$run"
  [[ -s $tmp/events ]] || { echo 'no events (yet)'; return; }
  jq -rs "$defs"'
    results as $r | to_entries[] | (.key + 1 | left(4)) as $n | .value
    | "\($n)  \(epoch | clock)  " as $start
    | if .kind == "ActionEvent" then ($r[.id] // $r[.tool_call_id // ""]) as $o
        | "\($start)\(.tool_name | pad(12)) \($o | outcome | pad(8)) \(if $o then ($o | epoch) - epoch | "\(.) s" else "" end | left(5))  \(what)"
      elif .kind == "MessageEvent" then "\($start)\("message" | pad(12)) \(.source | pad(8))        \(.llm_message.content | text | line)"
      elif .kind == "ConversationStateUpdateEvent" then
        if .key == "execution_status" then "\($start)\("state" | pad(12)) \(.value)" else empty end
      elif .kind == "ObservationEvent" or .kind == "SystemPromptEvent" then empty
      else "\($start)\(.kind) \(.detail // .error // .summary // "" | tostring | line)" end' "$tmp/events" | last
}

show_event() {
  load_events
  jq -rs --argjson n "$1" "$defs"'
    def section($title): if (. // "") == "" then empty else "", "--- \($title)", . end;
    if $n < 1 or $n > length then "there is no event \($n); the last one is \(length)" else
      results as $r | .[$n - 1] | ($r[.id] // $r[.tool_call_id // ""]) as $o
      | "\($n)  \(epoch | clock)  \(.kind) \(.tool_name // .source // "")  \(.summary // "")",
        if .kind == "ActionEvent" then
          (.reasoning_content | section("thinking")),
          (.thought | text | section("text")),
          (.action as $act
            | if $act.kind == "TerminalAction" then $act.command | section("command")
              elif $act.kind == "FinishAction" then $act.message | section("final message")
              else $act // {} | to_entries[] | select(.key != "kind" and .value != null)
                | .key as $k | .value | (if type == "string" then . else tojson end) | section($k) end),
          "", "--- result: \($o | outcome)",
          (if $o then $o.error // ($o.observation.content | text) else empty end)
        elif .kind == "MessageEvent" then "", (.llm_message.content | text)
        elif .kind == "SystemPromptEvent" then "", (.system_prompt | if type == "object" then .text else . end)
        else "", (if .observation then .observation.content | text else tojson end) end
    end' "$tmp/events"
}

show_diff() {
  load_info; load_workdir
  if [[ $container ]]; then
    local commits
    commits=$(in_repo git log --oneline --since="$(docker inspect --format '{{.State.StartedAt}}' "$container")")
    [[ -z $commits ]] || printf 'NOTE: the agent made commits, which are not in this diff:\n%s\n\n' "$commits"
    in_repo git --no-optional-locks diff --no-ext-diff --no-textconv --no-color HEAD
    # New files. git add would show them too, but changes the index of the agent.
    in_repo sh -c 'git ls-files --others --exclude-standard -z | xargs -0 -r -n 1 git --no-optional-locks diff --no-ext-diff --no-textconv --no-color --no-index -- /dev/null'
  elif [[ -s $dir/patch.refused ]]; then
    echo "REFUSED, do not use this patch: $(jq -r '.patch_refused // ""' "$tmp/info")"
    echo
    cat "$dir/patch.refused"
  elif [[ -s $dir/patch.diff ]]; then
    cat "$dir/patch.diff"
  else
    echo 'no patch'
  fi
}

show_calls() {
  load_calls
  echo "$run"
  [[ -s $tmp/calls ]] || { echo 'no calls recorded; only the proxy of the baseline records them'; return; }
  echo 'TIME      SECONDS  STATUS  INPUT   CACHED  OUTPUT    COST  STOPPED BY'
  jq -r "$defs"'
    (.time[0:19] + "Z" | fromdate | clock) as $t
    | if .refused then "\($t)  REFUSED: \(.refused | line)" else
        "\($t)  \(.seconds | . * 10 | round / 10 | left(7))  \(.status | left(6))  \(.usage.input_tokens | left(5))  \(.usage.cache_read_input_tokens | left(7))  \(.usage.output_tokens | left(6))  \(.cost | money | left(6))  \(.stop_reason // "")\(if .error then "  \(.error | line)" else "" end)" end' "$tmp/calls" | last
}

command -v jq >/dev/null || die 'jq is not installed'
case $command in
  ls) show_ls | clean | cut_lines ;;
  show)
    (($#)) && [[ ${*: -1} =~ ^[0-9]+$ ]] || die 'show needs the number of an event'
    number=$((10#${*: -1}))
    if (($# > 1)); then find_run "$1"; else find_run; fi
    show_event "$number" | clean
    ;;
  *)
    find_run "${1:-}"
    case $command in
      status) show_status | clean | cut_lines ;;
      events) show_events | clean | cut_lines ;;
      calls) show_calls | clean | cut_lines ;;
      diff) show_diff | clean '^M' ;;
    esac
    ;;
esac
