#!/bin/sh
# One client of the measurement healthy.sh, run inside a client pod: the same command again and again until a moment or for a number
# of times, each time with an empty client cache. It appends one line per command to /work/<job>.tsv: start (unix seconds), seconds,
# exit code, the client's last word of an error; the last line is "done".
#
#   healthy-client.sh <job> <npm|docker|nuget|cut|full> <base URL> <repository> <token file or -> <start> <until> <times> <pause>
#
# start and until are unix seconds, times 0 is without a bound, pause is the seconds between two commands.
set -u
job=$1 what=$2 base=$3 repo=$4 token=$5 start=$6 until=$7 times=$8 pause=$9
host=${base#https://}
out=/work/$job.tsv
: >"$out"

npm_once() {
  cp /h/package.json "$dir/" &&
    sed -e "s|https://[^/]*/api/npm/e4/npm-local/|$base/api/npm/e4/$repo/|" /h/package-lock.json >"$dir/package-lock.json"
  {
    echo "registry=$base/api/npm/e4/$repo/"
    [ "$token" = - ] || echo "//$host/api/npm/e4/$repo/:_authToken=$(cat "$token")"
  } >"$dir/.npmrc"
  (cd "$dir" && npm11 ci --no-audit --no-fund --ignore-scripts --no-update-notifier --cache "$dir/cache" --userconfig "$dir/.npmrc") >"$dir/log" 2>&1
}

docker_once() {
  # every second pull goes without a credential
  if [ "$token" != - ] && [ $((n % 2)) = 0 ]; then
    docker login -u e4 --password-stdin "$host" <"$token" >"$dir/log" 2>&1 || return
  else
    docker logout "$host" >"$dir/log" 2>&1
  fi
  docker pull -q "$host/e4/docker-local/forty:1" >>"$dir/log" 2>&1
  rc=$?
  docker image rm "$host/e4/docker-local/forty:1" >>"$dir/log" 2>&1
  return $rc
}

nuget_source() { echo "<add key=\"$1\" value=\"$base/api/nuget/e4/$1/v3/index.json\" />"; }

# repo is one source or two, separated by a comma; packages is how many of the project's references stay.
nuget_once() {
  awk -v keep="${NUGET_PACKAGES_KEPT:-1000000}" '/PackageReference/ { if (++i > keep) next } { print }' /h/e4.csproj >"$dir/e4.csproj"
  {
    echo '<configuration><packageSources><clear />'
    for s in $(echo "$repo" | tr , ' '); do nuget_source "$s"; done
    echo '</packageSources>'
    if [ "$token" != - ]; then
      echo '<packageSourceCredentials>'
      for s in $(echo "$repo" | tr , ' '); do
        echo "<$s><add key=\"Username\" value=\"e4\" /><add key=\"ClearTextPassword\" value=\"$(cat "$token")\" /></$s>"
      done
      echo '</packageSourceCredentials>'
    fi
    echo '</configuration>'
  } >"$dir/nuget.config"
  (cd "$dir" && NUGET_PACKAGES="$dir/packages" NUGET_HTTP_CACHE_PATH="$dir/http" DOTNET_CLI_HOME="$dir" DOTNET_NOLOGO=1 \
    DOTNET_CLI_TELEMETRY_OPTOUT=1 timeout 600 dotnet restore -v q --disable-build-servers) >"$dir/log" 2>&1
}

# One blob of 128 MiB, cut after 1 MiB (cut) or read to its end (full).
blob_once() {
  # shellcheck disable=SC2046 # one digest per word
  set -- $(cat /h/blobs)
  shift $(((n + ${job##*-}) % $#))
  scope="scope=repository:e4/docker-local/big:pull&service=$host"
  if [ "$token" = - ]; then t=$(curl -sS "$base/v2/_token?$scope" 2>"$dir/log")
  else t=$(printf 'user = "e4:%s"\n' "$(cat "$token")" | curl -sS -K - "$base/v2/_token?$scope" 2>"$dir/log"); fi
  t=$(echo "$t" | sed 's/.*"token":"\([^"]*\)".*/\1/')
  printf 'header = "Authorization: Bearer %s"\n' "$t" >"$dir/auth"
  url="$base/v2/e4/docker-local/big/blobs/$1"
  if [ "$what" = cut ]; then
    got=$(curl -sS -K "$dir/auth" "$url" 2>>"$dir/log" | head -c 1048576 | wc -c)
    [ "$got" -eq 1048576 ]
  else
    curl -sS --fail -K "$dir/auth" -o /dev/null "$url" 2>>"$dir/log"
  fi
}

while [ "$(date +%s)" -lt "$start" ]; do sleep 0.2; done
n=0
while [ "$(date +%s)" -lt "$until" ] && { [ "$times" = 0 ] || [ "$n" -lt "$times" ]; }; do
  dir=$(mktemp -d /work/client.XXXXXX) || exit 1
  t0=$(date +%s.%N)
  case $what in
    npm) npm_once ;;
    docker) docker_once ;;
    nuget) nuget_once ;;
    cut | full) blob_once ;;
  esac
  rc=$?
  t1=$(date +%s.%N)
  word=-
  [ $rc = 0 ] || word=$(grep -oE 'E[0-9]{3}|E[A-Z]{5,}|NU[0-9]{4}|[45][0-9]{2} [A-Z][a-z]+|toomanyrequests|unauthorized' "$dir/log" | tail -1 | tr ' ' _)
  printf '%s\t%s\t%s\t%s\n' "$t0" "$(awk -v a="$t0" -v b="$t1" 'BEGIN { printf "%.2f", b - a }')" "$rc" "${word:-other}" >>"$out"
  [ $rc = 0 ] || cp "$dir/log" "/work/$job.lastfail"
  rm -r "$dir"
  n=$((n + 1))
  sleep "$pause"
done
echo 'done' >>"$out"
