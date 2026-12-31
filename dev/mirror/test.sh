#!/usr/bin/env bash
# Test the package mirror (ADR-0021) with throwaway containers: the mirror as
# compose defines it, and plain containers without internet as sandboxes. It
# does not touch the local stack. Needs Docker, jq and the internet.
# SANDBOX_RUNTIME=runsc runs the sandboxes under gVisor.
# Usage: dev/mirror/test.sh   (normally run as: make mirror-test)
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

project=tada-mirror-test-$$
work=$(mktemp -d)
compose() {
  docker compose --project-name "$project" --project-directory ../compose \
    --file ../compose/compose.yaml --file "$work/compose.yaml" --profile core "$@"
}
cleanup() {
  compose down --volumes >/dev/null 2>&1 || echo "could not remove the containers of $project" >&2
  rm -rf "$work"
}
trap cleanup EXIT
# Paths in a second compose file count from the first one.
sed "s|\./Corefile|$PWD/Corefile|" compose.yaml >"$work/compose.yaml"

go_image=golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa
node_image=node:22-trixie-slim@sha256:45721e27b64d8e502e2f73c1662ecc4ec1e21da6c750402cbff7b508b4e42298
curl_image=curlimages/curl:8.24.0@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c
dotnet_image=mcr.microsoft.com/dotnet/sdk:10.0.405-alpine3.24@sha256:044eb0d119adb0b9f8a2a9ad039742d61aa70ff17a8e9d67648464250da0193e
uv_image=ghcr.io/astral-sh/uv:0.14.0-python3.14-trixie-slim@sha256:e77ac878fd4efce2e1def4c187ce5c96b81ad57ef7a744adb29e668650479e02

failures=0
pass() { printf '  ok    %s\n' "$1"; }
fail() {
  printf '  FAIL  %s\n' "$1"
  if (($# > 1)); then printf '        %s\n' "${2//$'\n'/$'\n        '}"; fi
  failures=$((failures + 1))
}
# check <description> <command...> : the command must succeed
check() {
  local description=$1 output
  shift
  if output=$("$@" 2>&1); then pass "$description"; else fail "$description" "$output"; fi
}
not() { ! "$@"; }

# sandbox <image> <script> : run a script in a new sandbox, with /fixtures to copy from
sandbox() {
  docker run --rm --runtime "${SANDBOX_RUNTIME:-runc}" --network "${project}_sandbox" --add-host "package-mirror:$mirror_ip" \
    --user 1000:1000 --cap-drop ALL --security-opt no-new-privileges \
    --env HOME=/tmp --env-file ../../deploy/package-mirror/client.env \
    --volume "$work/fixtures:/fixtures:ro" --volume "$PWD/../../deploy/package-mirror/nuget.config:/nuget.config:ro" --workdir /tmp --entrypoint sh "$1" -euc "$2"
}
# dotnet <script> : sandbox with the settings of NuGet, in a new project that has no packages
dotnet() {
  # As the provider of .NET sets it (internal/language/dotnet). HOME is another one, as for an agent.
  sandbox "$dotnet_image" "export DOTNET_CLI_HOME=/tmp/home RestoreConfigFile=/tmp/home/.nuget/NuGet/NuGet.Config NUGET_CERT_REVOCATION_MODE=offline
    export TADA_NUGET_SOURCE=http://package-mirror:8080/nuget/v3/index.json MSBuildWarningsAsErrors=\"NU1601;NU1603\" DOTNET_NOLOGO=1 DOTNET_CLI_TELEMETRY_OPTOUT=1
    mkdir -p /tmp/home/.nuget/NuGet /tmp/agent && cp /nuget.config /tmp/home/.nuget/NuGet/NuGet.Config && export HOME=/tmp/agent
    dotnet new classlib -o w --no-restore >/dev/null && cd w
    $1"
}
# in_background <name> <script> : dotnet; after "wait", result_of <name> shows it
in_background() { (dotnet "$2" >"$work/$1.out" 2>&1 && touch "$work/$1.passed") & }
result_of() { cat "$work/$1.out"; test -e "$work/$1.passed"; }
# request <path> [curl options] : the status that a sandbox gets
request() {
  sandbox "$curl_image" "curl -s --path-as-is --max-time 60 -o /dev/null -w '%{http_code}' ${*:2} 'http://package-mirror:8080$1'"
}
# refused <status> <path> [curl options]
refused() {
  local status
  status=$(request "${@:2}")
  if [[ $status != "$1" ]]; then echo "got status $status"; return 1; fi
}
mirror_log() { compose logs --no-log-prefix --no-color package-mirror; }
dns_log() { compose logs --no-log-prefix --no-color dns; }
# last <path> <field> : a field of the latest line in the mirror's log for a path
last() { mirror_log | grep '^{' | jq -rs --arg path "$1" --arg field "$2" 'map(select(.path == $path)) | last | .[$field]'; }

echo 'Starting the mirror'
compose up --quiet-pull --detach dns >/dev/null 2>&1
TEST_DNS=$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(compose ps -q dns)")
export TEST_DNS
compose up --quiet-pull --detach --wait package-mirror >/dev/null 2>&1
mirror=$(compose ps -q package-mirror)
mirror_ip=$(docker inspect --format "{{(index .NetworkSettings.Networks \"${project}_sandbox\").IPAddress}}" "$mirror")
../fixtures/build.sh "$work/fixtures" >/dev/null
chmod -R a+rX "$work/fixtures"

echo 'An unknown Go host is not contacted'
secret=secret$RANDOM$RANDOM
host=$secret.attacker.example
# Without these two, an empty log would prove nothing.
docker exec "$mirror" nslookup "control-$secret.attacker.example" >/dev/null 2>&1 || true
check 'control: a lookup by the mirror appears in the DNS log' grep -q "control-$secret" <(dns_log)
check 'control: a module on a known host is served' refused 200 /go/github.com/google/uuid/@v/v1.6.0.mod
check 'control: the log shows which upstream was asked' test -n "$(last /go/github.com/google/uuid/@v/v1.6.0.mod upstream)"
output=$(sandbox "$go_image" "go mod init x && go mod download $host/data@v1.0.0" 2>&1) && fail 'go cannot download it' "$output"
check 'go says that the host is not allowed' grep -q 'Go modules on this host are not allowed' <<<"$output"
for path in "$host/data/@v/list" "$host/data/@latest" "$host/data/@v/v1.0.0.zip" "$host/data/@v/main.info" \
  "sumdb/sum.golang.org/lookup/$host/data@v1.0.0" "github.com.$host/data/@v/list" \
  "github.com/../$host/data/@v/list" "github.com/%2e%2e%2f$host/data/@v/list" "GitHub.com@$host/data/@v/list"; do
  check "refused: /go/${path//$secret/…}" refused 403 "/go/$path"
done
check 'refused: the host as the address of the request' refused 403 "/x" "--request-target http://$host/data"
request /go/github.com/google/uuid/@latest "-H 'Host: $host'" >/dev/null
check 'nothing was sent on' test -z "$(mirror_log | grep '^{' | jq -r --arg host "$host" 'select(.path | contains($host)) | .upstream')"
check 'the DNS server was never asked for the host' not grep -q "[^-]$secret" <(dns_log)
check 'other addresses of the registries are refused' refused 403 /npm/-/v1/search?text=x
refused_nuget=()
for path in /nuget/v3/query?q=x /nuget/v3/catalog0/index.json /nuget/api/v2/package/serilog/4.2.0 "/nuget/https://$host/data/index.json" \
  /nuget/v3-flatcontainer/ /nuget/v3-flatcontainer/serilog/4.2.0/serilog.nuspec /nuget/v3-flatcontainer/serilog/4.2.0/other.4.2.0.nupkg \
  /nuget/v3-flatcontainer/serilog/../../v3/catalog0/index.json /nuget/v3-flatcontainer/%2e%2e%2fv3%2fcatalog0/index.json \
  /nuget/v3-flatcontainer/serilog%3Fa=b/index.json /nuget/v3-flatcontainer/serilog%252findex.json /nuget/v3-flatcontainer/a@b/index.json \
  /nuget/v3/registration5-semver1/serilog/index.json /nuget/v3/registration5-gz-semver2/serilog/page/x/y.json \
  /nuget/v3-vulnerabilities/other.json /nuget/v3-index/repository-signatures/4.7.0/index.json; do
  refused_nuget+=("$path")
done
# In one sandbox, which is much faster.
check "refused: ${#refused_nuget[@]} other addresses below /nuget" sandbox "$curl_image" \
  "for path in $(printf "'%s' " "${refused_nuget[@]}"); do
     status=\$(curl -s --path-as-is --max-time 60 -o /dev/null -w '%{http_code}' \"http://package-mirror:8080\$path\")
     test \"\$status\" = 403 || { echo \"status \$status: \$path\"; failed=1; }
   done; test -z \"\${failed:-}\""
check 'nothing was sent on for a refused address of NuGet' test -z "$(mirror_log | grep '^{' | jq -r 'select((.path | startswith("/nuget/")) and (.status == 403)) | .upstream')"
check 'a sandbox has no other way out' not sandbox "$curl_image" 'curl -s --max-time 5 https://registry.npmjs.org'

echo 'What is known about a package'
known() { sandbox "$curl_image" "curl -sf --max-time 60 'http://package-mirror:8080/deps/$1' | tee /dev/stderr | grep -q '$2'"; }
check 'go: licence' known go/github.com%2Fgoogle%2Fuuid/v1.6.0 '"licenses":\["BSD-3-Clause"\]'
check 'go: vulnerabilities' known go/golang.org%2Fx%2Ftext/v0.3.0 GO-2021-0113
check 'go: a version with a plus' known go/github.com%2Fdocker%2Fdocker/v27.0.0%2Bincompatible Apache-2.0
check 'npm: vulnerabilities, in a scope' known npm/%40babel%2Ftraverse/7.20.0 GHSA-67hx-6x53-jw92
check 'pypi: vulnerabilities' known pypi/requests/2.19.0 GHSA-x84v-xcm2-53pg
check 'go: the versions with their dates' known go/github.com%2Fgoogle%2Fuuid '"version":"v1.6.0"},"publishedAt":"2024-01-23'
check 'npm: the versions, in a scope' known npm/%40babel%2Ftraverse '"version":"7.20.0"},"publishedAt":"2022-10-27'
check 'pypi: the versions' known pypi/requests '"version":"2.19.0"},"publishedAt":"2018-06-12'
check 'nuget: vulnerabilities, in any letters' known nuget/Newtonsoft.Json/12.0.1 GHSA-5crp-9r3c-p9vr
check 'nuget: a version before a release' known nuget/serilog/4.4.3-dev-02525 Apache-2.0
check 'nuget: the versions with their dates' known nuget/serilog '"version":"4.2.0"},"publishedAt":"2024-12-06'
check 'an unknown version is not found' refused 404 /deps/npm/lodash/99.0.0
check 'an unknown NuGet package is not found' refused 404 /deps/nuget/tada.does.not.exist/1.0.0
check 'an unknown Go host is not found' refused 404 "/deps/go/$host%2Fdata/v1.0.0"
check 'an unknown Go host has no versions' refused 404 "/deps/go/$host%2Fdata"
for path in npm/x%3Fy/1.0.0 npm/x/1.0.0?a=b npm/%2E%2E%2Fx/1.0.0 npm/x/y/1.0.0 cargo/serde/1.0.0 go/github.com%2F..%2Fx/v1.0.0 pypi/x%2Fy/1 npm/x/1.0.0/dependencies npm/x?a=b npm/x%3Fy npm/%2E%2E%2Fx npm/ cargo/serde go/github.com%2F..%2Fx pypi/x%2Fy nuget/x%2Fy/1.0.0 nuget/x/1.0.0?a=b nuget/%2E%2E%2Fx; do
  check "refused: /deps/$path" refused 403 "/deps/$path"
done
check 'nothing was sent on for a refused address' test -z "$(mirror_log | grep '^{' | jq -r 'select((.path | startswith("/deps/")) and (.status == 403)) | .upstream')"
check 'the DNS server was still not asked for the host' not grep -q "[^-]$secret" <(dns_log)

echo 'Each fixture installs its locked dependencies'
for repo in "$work"/fixtures/*; do
  name=${repo##*/}
  if [[ -f $repo/go.mod ]]; then
    check "$name" sandbox "$go_image" "cp -r /fixtures/$name w && cd w && go mod download && go mod verify && go build ./..."
  elif [[ -f $repo/package-lock.json ]]; then
    check "$name" sandbox "$node_image" "cp -r /fixtures/$name w && cd w && npm ci && npm run build"
  elif [[ -f $repo/api/Bookings.slnx ]]; then
    check "$name, api" dotnet "cp -r /fixtures/$name/api ../api && cd ../api && dotnet restore --locked-mode && dotnet build --no-restore"
    check "$name, web" sandbox "$node_image" "cp -r /fixtures/$name/web w && cd w && npm ci && npm run build"
  else
    fail "$name" 'this test does not know its package manager'
  fi
done

echo 'A new package can be pulled, and lockfiles keep the public address'
check 'go get' sandbox "$go_image" \
  'cp -r /fixtures/go-stockroom w && cd w && go get github.com/google/uuid@v1.6.0 && grep -q google/uuid go.sum'
check 'npm install' sandbox "$node_image" \
  'cp -r /fixtures/node-invoicing w && cd w && npm install left-pad@1.3.0 &&
   grep -q https://registry.npmjs.org/left-pad/-/left-pad-1.3.0.tgz package-lock.json && ! grep -q package-mirror package-lock.json'
check 'uv add, then a locked install' sandbox "$uv_image" \
  'uv init --bare w && cd w && uv add iniconfig==2.3.0 &&
   grep -q https://files.pythonhosted.org/packages/ uv.lock && ! grep -q package-mirror uv.lock &&
   rm -rf .venv && uv sync --locked --no-cache'
check 'each pulled package is an event in the log' test "$(last /npm/left-pad/-/left-pad-1.3.0.tgz event)" = package_pulled
# Side by side, because dotnet is slow.
in_background restore \
  'sed -i "s|</Project>|<ItemGroup><PackageReference Include=\"Newtonsoft.Json\" Version=\"12.0.1\" /></ItemGroup></Project>|" w.csproj
   export RestorePackagesWithLockFile=true
   dotnet restore >out || { cat out; exit 1; }
   cat out && grep -q "NU1903.*GHSA-5crp-9r3c-p9vr" out && grep -q "\"resolved\": \"12.0.1\"" packages.lock.json && ! grep -q package-mirror packages.lock.json
   dotnet restore --locked-mode && dotnet build --no-restore'
in_background add 'dotnet add package Serilog && grep -q "Include=\"Serilog\" Version=\"[0-9]" w.csproj && dotnet build --no-restore'
in_background tool \
  'mkdir .config
   echo "{\"version\":1,\"isRoot\":true,\"tools\":{\"dotnet-reportgenerator-globaltool\":{\"version\":\"5.4.1\",\"commands\":[\"reportgenerator\"]}}}" >.config/dotnet-tools.json
   dotnet tool restore && dotnet reportgenerator -help | grep -q reporttypes'
# Without the right to pull, the source is a directory without packages.
in_background offline \
  'project() { echo "<Project Sdk=\"Microsoft.NET.Sdk\"><PropertyGroup><TargetFramework>net10.0</TargetFramework>${2:-}</PropertyGroup><ItemGroup><PackageReference Include=\"$1\" /></ItemGroup></Project>" >w.csproj; rm -rf obj; }
   tool() { mkdir -p .config; echo "{\"version\":1,\"isRoot\":true,\"tools\":{\"dotnet-reportgenerator-globaltool\":{\"version\":\"$1\",\"commands\":[\"reportgenerator\"]}}}" >.config/dotnet-tools.json; }
   refused() { want=$1; shift; if "$@" >out 2>&1; then echo "it worked: $*"; cat out; exit 1; fi; grep -q "$want" out || { cat out; exit 1; }; }
   project "Serilog\" Version=\"4.2.0"; tool 5.4.1; dotnet restore --use-lock-file && dotnet tool restore
   export TADA_NUGET_SOURCE=/tmp/home/.nuget/NuGet; rm -rf /tmp/home/.dotnet/toolResolverCache
   project "Serilog\" Version=\"4.2.0"; dotnet restore && dotnet build --no-restore && dotnet tool restore
   echo "<configuration><packageSources><add key=\"x\" value=\"http://package-mirror:8080/nuget/v3/index.json\" allowInsecureConnections=\"true\" /></packageSources></configuration>" >nuget.config
   project "Dapper\" Version=\"2.1.35"; refused NU1101 dotnet restore
   project "Serilog\" Version=\"4.1.0"; refused NU1601 dotnet restore
   rm nuget.config packages.lock.json
   project "Serilog\" Version=\"4.1.0"; refused NU1603 dotnet restore
   project "Serilog\" Version=\"4.1.0" "<WarningsAsErrors>CS1591</WarningsAsErrors>"; refused NU1603 dotnet build
   tool 5.4.0; refused "not found in NuGet feeds" dotnet tool restore'
wait
check 'without the right to pull, NuGet uses only what is there, and no newer version' result_of offline
check 'dotnet restore, with the known vulnerabilities, and the lock file names no address' result_of restore
check 'dotnet add package, without a version' result_of add
check 'dotnet tool restore' result_of tool
check 'a NuGet package is an event in the log' test "$(last /nuget/v3-flatcontainer/serilog/index.json event),$(last /nuget/v3-flatcontainer/newtonsoft.json/12.0.1/newtonsoft.json.12.0.1.nupkg event)" = request,package_pulled
check 'the certificates of nuget.org were asked for' test "$(last /nuget/v3-index/repository-signatures/5.0.0/index.json status)" = 200
# An address that leads past the mirror fails in a sandbox, and is hard to understand there.
for path in /nuget/v3/registration5-gz-semver2/serilog/index.json /nuget/v3/registration5-gz-semver2/newtonsoft.json/index.json \
  /nuget/v3/vulnerabilities/index.json /nuget/v3-index/repository-signatures/5.0.0/index.json; do
  check "names the mirror and not nuget.org: $path" sandbox "$curl_image" \
    "curl -sf --max-time 60 -H 'Accept-Encoding: gzip' 'http://package-mirror:8080$path' >out && grep -qE 'https?://package-mirror:8080/nuget/' out && ! grep -q '//api\.nuget\.org' out"
done

echo 'A run cannot change what a later run gets'
# Files that nothing above has fetched, with the checksums of the registries.
files=(
  '/go/github.com/google/uuid/@v/v1.5.0.zip 668a7373c2590b9406de3c1652a564e292446fa39f3fbf6815f4c63d3c1a6585'
  '/npm/left-pad/-/left-pad-1.2.0.tgz a15909ee6cf4dbaa16d2232742ea2e126064436cdf1c13edc2665808345184d1'
  '/nuget/v3-flatcontainer/newtonsoft.json/13.0.2/newtonsoft.json.13.0.2.nupkg 112ca3b7f47bcbd743befcf949fb68ce4f9eff73ad9f7f1b39c2c61a1ebd3add'
  '/pypi/packages/2c/e1/e6716421ea10d38022b952c159d5161ca1193197fb744506875fbb87ea7b/iniconfig-2.1.0-py3-none-any.whl 9deba5723312380e77435581c6bf4935c94cbfab9b1ed33ef8d238ea168eb760'
)
for file in "${files[@]}"; do
  read -r path sha <<<"$file"
  # The first request decides what is kept, so it is the one to attack.
  request "$path?x=1" "-H 'Host: $host' -H 'X-Forwarded-Host: $host' -H 'Range: bytes=0-9' -H 'Accept-Encoding: gzip' -H 'Accept: text/html' -H 'Authorization: Bearer x'" >/dev/null
  for method in PUT POST PATCH DELETE PURGE; do
    check "$method is refused: ${path:0:40}" refused 405 "$path" "-X $method --data-binary changed"
  done
  check "a later run gets the original: ${path:0:40}" sandbox "$curl_image" \
    "curl -sf 'http://package-mirror:8080$path' | sha256sum | tee /dev/stderr | grep -q '^$sha '"
  check '  and it came from the cache' test "$(last "$path" status),$(last "$path" upstream)" = 200,
done
output=$(sandbox "$node_image" \
  'mkdir w && cd w && echo "{\"name\":\"left-pad\",\"version\":\"1.2.0\"}" >package.json &&
   echo "//package-mirror:8080/npm/:_authToken=x" >.npmrc && npm publish' 2>&1) && fail 'npm publish' "$output"
check 'npm publish is refused' grep -qE 'E(403|405)' <<<"$output"
output=$(dotnet 'dotnet pack -o out >/dev/null; dotnet nuget push out/*.nupkg --api-key x --source http://package-mirror:8080/nuget/v3/index.json --allow-insecure-connections' 2>&1) && fail 'dotnet nuget push' "$output"
check 'dotnet nuget push finds no service for it' test -z "$(mirror_log | grep '^{' | jq -r 'select((.path | startswith("/nuget/")) and (.method == "PUT") and (.status != 405)) | .path')"
# What can change is asked for again each time, and a failure is not kept.
for path in /go/github.com/google/uuid/@v/list /go/github.com/google/uuid/@v/master.info /npm/left-pad /pypi/simple/iniconfig/ /npm/left-pad/-/left-pad-99.0.0.tgz \
  /nuget/v3-flatcontainer/serilog/index.json /nuget/v3/registration5-gz-semver2/serilog/index.json /nuget/v3/vulnerabilities/index.json /nuget/v3-flatcontainer/serilog/99.0.0/serilog.99.0.0.nupkg; do
  request "$path" >/dev/null
  request "$path" >/dev/null
  check "not kept: $path" test -n "$(last "$path" upstream)"
done
check 'the mirror looked up only the registries, in the whole test' test -z "$(dns_log | grep -oE '"(A|AAAA) IN [^ ]+' | cut -d' ' -f3 | sort -u |
  grep -vxE '(proxy\.golang\.org|sum\.golang\.org|registry\.npmjs\.org|pypi\.org|files\.pythonhosted\.org|api\.deps\.dev|api\.nuget\.org)\.' | grep -v "^control-$secret\.")"
check 'control: api.nuget.org is among them' grep -q 'IN api\.nuget\.org\.' <(dns_log)
check 'the configuration of the mirror is read-only' not docker exec "$mirror" sh -c 'echo x >>/etc/nginx/go-hosts.conf'

echo
if ((failures > 0)); then
  echo "$failures checks failed"
  exit 1
fi
echo 'The package mirror behaves as documented.'
