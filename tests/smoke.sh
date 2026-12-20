#!/usr/bin/env bash
set -euo pipefail

bin=$(realpath "$1")
app=$(realpath "$2")
export ARTISAN_CACHE_DIR
ARTISAN_CACHE_DIR=$(mktemp -d)
trap 'rm -rf "$ARTISAN_CACHE_DIR"' EXIT

complete() {
  "$bin" complete --cwd "$app" --current "$@"
}

expect() {
  local what=$1 pattern=$2 out=$3
  if ! grep -q -- "$pattern" <<<"$out"; then
    echo "missing $what ($pattern) in:" >&2
    echo "$out" >&2
    exit 1
  fi
}

check() {
  local cmds args
  cmds=$(complete 2 -- artisan "")
  for c in migrate make:model route:list config:show; do
    expect "command" "^$c	" "$cmds"
  done
  args=$(complete 3 -- artisan make:model "")
  expect "make:model options" "^--migration	" "$args"
  expect "User model" "--model=User" "$(complete 3 -- artisan make:controller --model=)"
  expect "migration file" "--path=database/migrations/" "$(complete 3 -- artisan migrate --path=)"
  expect "cache store" "^redis	" "$(complete 3 -- artisan cache:clear "")"
  expect "config key" "^app.name	" "$(complete 3 -- artisan config:show "")"
  expect "package provider" "--provider=Laravel.Tinker.TinkerServiceProvider" "$(complete 3 -- artisan vendor:publish --provider=)"
  expect "framework config" "^broadcasting	" "$(complete 3 -- artisan config:publish "")"
  expect "global option" "^-vvv	" "$(complete 3 -- artisan migrate -)"
  expect "help format" "--format=json" "$(complete 3 -- artisan help --format=)"
  expect "command after a global option" "^migrate	" "$(complete 4 -- artisan --env testing "")"
  expect "describe" "^make:model - " "$("$bin" describe --cwd "$app" -- make:model)"
}

echo "cold, from sources"
check
"$bin" refresh --cwd "$app" --current 2 -- artisan ""
"$bin" doctor --cwd "$app"
"$bin" doctor --cwd "$app" | grep -q 'from php' || { echo "refresh did not read artisan list" >&2; exit 1; }
echo "warm, from php"
check
echo "laravel smoke ok"
