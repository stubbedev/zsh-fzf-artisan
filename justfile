set shell := ["bash", "-euo", "pipefail", "-c"]

bin := "bin/artisan-comp"
shim_fixture := justfile_directory() / "test" / "shims"
dist := "dist"

[doc("List all recipes")]
default:
    @just --list --unsorted

[doc("Run every gate in order: vet, lint, test, shims, build")]
check: vet lint test test-shims build

[doc("Static analysis of every package with go vet")]
vet:
    go vet ./...

[doc("Lint every package; settings live in .golangci.yml")]
lint:
    golangci-lint run

[doc("Format every Go source in place")]
fmt:
    golangci-lint fmt

[doc("Fail when a Go source is not formatted; what the pre-commit hook runs")]
fmt-check:
    golangci-lint fmt --diff

[doc("Run the test suite of every package, passing extra go test flags through")]
test *flags:
    go test {{flags}} ./...

[doc("Run the benchmarks, against the Laravel app in ARTISAN_BENCH_APP when set")]
bench:
    go test -run '^$' -bench . -benchmem ./...

[doc("Build the completion engine into bin/")]
build:
    go build -trimpath -ldflags='-s -w' -o {{bin}} ./cmd/artisan-comp

[doc("Cross-compile the engine for one GOOS/GOARCH target, discarding the output")]
cross target:
    GOOS={{quote(parent_directory(target))}} GOARCH={{quote(file_name(target))}} CGO_ENABLED=0 go build -o /dev/null ./cmd/artisan-comp

[doc("Build the Nix package with its tests, re-fetching the Go modules so a stale vendorHash fails")]
nix:
    nix build --print-build-logs .#default.goModules
    nix build --print-build-logs --rebuild .#default.goModules
    nix build --print-build-logs .#default

[doc("Recompute vendorHash in nix/package.nix after a change to go.mod or go.sum")]
vendor-hash:
    nix run github:stubbedev/dependabot-fixes/6c16bdc2e23b3b52f076d188d6acb206888cb4f9#vendor-hash -- nix/package.nix .#default.goModules

[doc("Check the shell shims: the zsh and fish completion tests and syntax of the sh script")]
test-shims: test-zsh test-fish
    sh -n update-binary.sh

[doc("Drive the fish shim headlessly against the built engine through complete -C")]
test-fish: build
    #!/usr/bin/env -S fish --no-config --interactive
    set -g bin {{quote(absolute_path(bin))}}
    set -l plugin {{quote(justfile_directory() / "artisan.fish")}}
    test -x $bin; or begin
        echo "binary not executable: $bin" >&2
        exit 1
    end

    set -g work (mktemp -d)
    function __test_cleanup --on-event fish_exit
        rm -rf $work
    end

    set -l proj {{quote(shim_fixture / "project")}}
    set -l listing {{quote(shim_fixture / "list.json")}}

    set -gx ARTISAN_CACHE_DIR $work/cache
    set -gx _ARTISAN_PHP_BIN {{quote(shim_fixture / "bin" / "php")}}
    mkdir -p $ARTISAN_CACHE_DIR/bin
    ln -s $bin $ARTISAN_CACHE_DIR/bin/artisan-comp
    set -l binver ($bin version)
    echo $binver >$ARTISAN_CACHE_DIR/bin/.version
    echo $binver (date +%s) >$ARTISAN_CACHE_DIR/latest.stamp

    cd $work
    source $plugin

    set -g fail 0
    function assert --argument-names name
        if $argv[2..]
            echo "ok - $name"
        else
            echo "FAIL - $name: $argv[2..]"
            set -g fail 1
        end
    end
    function candidates --argument-names line
        complete -C $line | string replace -r '\t.*' ''
    end

    assert "no prewarm outside a project" test (count $__artisan_warmed) -eq 0

    cd $proj
    assert "prewarm on PWD change marks the project" contains -- $proj $__artisan_warmed
    set -l snapshots
    for attempt in (seq 50)
        set snapshots $ARTISAN_CACHE_DIR/*.snapshot
        test (count $snapshots) -gt 0; and break
        sleep 0.1
    end
    assert "prewarm builds the snapshot in the background" test (count $snapshots) -gt 0

    assert "command list offers app:sync" contains -- app:sync (candidates 'artisan ')
    assert "command list offers migrate" contains -- migrate (candidates 'artisan ')
    assert "global option offered before the command" contains -- -vvv (candidates 'artisan -')
    assert "positional value extracted from source" contains -- github (candidates 'artisan app:sync ')
    assert "option listed" contains -- --mode= (candidates 'artisan app:sync ')
    assert "inline option value" contains -- --mode=fast (candidates 'artisan app:sync --mode=')
    assert "files directive completes paths" contains -- --path=database/ (candidates 'artisan app:sync --path=d')
    assert "typed value keeps its match" contains -- --mode=fast (candidates 'artisan app:sync --mode=f')
    assert "typed value matches regardless of case" contains -- --mode=fast (candidates 'artisan app:sync --mode=F')
    assert "artisan wrapper runs php on the project's artisan" test (artisan | string collect) = (cat $listing | string collect)

    set -l shims {{quote(shim_fixture)}}
    set -l sail $shims/sail
    set -l nophp
    for d in $PATH
        test -x $d/php; or set -a nophp $d
    end
    function output_is --argument-names name want got
        if test "$got" = "$want"
            echo "ok - $name"
        else
            echo "FAIL - $name: got '$got', want '$want'"
            set -g fail 1
        end
    end

    pushd app
    output_is "artisan runs the resolved php from a subdirectory" (cat $listing | string collect) (artisan 2>&1 | string collect)
    output_is "artisan runs ARTISAN_PHP_COMMAND in the project with every word kept" \
        (string join \n -- $proj -n artisan 'a b' '' --x=1 | string collect) \
        (ARTISAN_PHP_COMMAND=(string escape -- $shims/bin/argv)' -n' artisan 'a b' '' --x=1 2>&1 | string collect)
    output_is "artisan passes paths typed in a subdirectory relative to the project" \
        (string join \n -- $proj artisan app/Console/Commands --path=database/migrations Console | string collect) \
        (ARTISAN_PHP_COMMAND=(string escape -- $shims/bin/argv) artisan Console/Commands --path=../database/migrations Console 2>&1 | string collect)
    popd
    output_is "artisan keeps stdin" piped (echo piped | ARTISAN_PHP_COMMAND='sh -c cat stdin' artisan 2>&1 | string collect)
    set -a __artisan_warmed $sail
    pushd $sail/vendor
    output_is "artisan runs through Sail without host php" \
        (string join \n -- sail $sail php artisan --version | string collect) \
        (_ARTISAN_PHP_BIN= PATH=$shims/sail-path:(string join : $nophp) artisan --version 2>&1 | string collect)
    popd
    functions -c __artisan_bin __artisan_bin_current
    function __artisan_bin
        echo {{quote(shim_fixture / "bin" / "old-artisan-comp")}}
    end
    output_is "a binary without invocation falls back to host php, silently" (cat $listing | string collect) (artisan 2>&1 | string collect)
    functions -e __artisan_bin
    functions -c __artisan_bin_current __artisan_bin
    set -l unresolved (ARTISAN_PHP_COMMAND="'unclosed" artisan 2>&1 | string collect)
    output_is "an unresolvable command fails with its status" 1 $pipestatus[1]
    output_is "an unresolvable command names its cause" 1 (string match -q '*ARTISAN_PHP_COMMAND*' -- $unresolved; and echo 1)

    if test $fail -ne 0
        echo "fish shim tests FAILED" >&2
        exit 1
    end
    echo "fish shim tests passed"

[doc("Drive the zsh shim headlessly against the built engine with stubbed compsys")]
test-zsh: build
    #!/usr/bin/env zsh
    emulate -L zsh
    setopt no_unset pipe_fail

    BIN={{quote(absolute_path(bin))}}
    PLUGIN={{quote(justfile_directory() / "artisan.plugin.zsh")}}
    [[ -x $BIN ]] || { print -u2 "binary not executable: $BIN"; exit 1 }

    WORK=${$(mktemp -d):A}
    trap 'rm -rf "$WORK"' EXIT

    PROJ={{quote(shim_fixture / "project")}}

    export ARTISAN_CACHE_DIR=$WORK/cache
    export _ARTISAN_PHP_BIN={{quote(shim_fixture / "bin" / "php")}}
    mkdir -p $ARTISAN_CACHE_DIR/bin
    ln -s $BIN $ARTISAN_CACHE_DIR/bin/artisan-comp
    BINVER=$($BIN version)
    print -r -- "$BINVER" >$ARTISAN_CACHE_DIR/bin/.version
    zmodload zsh/datetime
    print -r -- "$BINVER $EPOCHSECONDS" >$ARTISAN_CACHE_DIR/latest.stamp

    typeset -ga COMPADDED MESSAGES
    typeset -g FILES_CALLED=0 DEFAULT_CALLED=0 PREV_PHP_CALLED=0

    compadd() {
      while (( $# )); do
        case $1 in
          --) shift; COMPADDED+=("$@"); return 0 ;;
          -d) shift 2 ;;
          *) shift ;;
        esac
      done
      return 0
    }
    _describe() {
      [[ $1 == -t ]] && shift 2
      local -a entries
      entries=("${(@P)2}")
      local e n
      for e in "${entries[@]}"; do
        n=${e//\\:/$'\0'}
        n=${n%%:*}
        COMPADDED+=("${n//$'\0'/:}")
      done
    }
    _message() { MESSAGES+=("$*") }
    _files()   { FILES_CALLED=1 }
    _default() { DEFAULT_CALLED=1 }
    compset()  { return 0 }
    compdef()  { return 0 }
    _prev_php() { PREV_PHP_CALLED=1 }
    typeset -gA _comps compstate
    _comps[php]=_prev_php

    cd $WORK
    source $PLUGIN
    _artisan_fzf_available() { return 1 }

    cd $PROJ

    "$BIN" complete --cwd $PROJ --current 2 -- artisan "" | grep -q '^app:sync' ||
      { print -u2 "cold tab lacks the source-defined command"; exit 1 }
    "$BIN" refresh --cwd $PROJ

    typeset -g fail=0
    reset_recording() { COMPADDED=(); MESSAGES=(); FILES_CALLED=0; DEFAULT_CALLED=0; PREV_PHP_CALLED=0 }
    assert_contains() {
      local name=$1 needle=$2
      if (( ${COMPADDED[(Ie)$needle]} )); then
        print "ok - $name"
      else
        print "FAIL - $name: wanted '$needle' in: ${COMPADDED[*]:-<empty>}"
        fail=1
      fi
    }
    assert_lacks() {
      local name=$1 needle=$2
      if (( ${COMPADDED[(Ie)$needle]} )); then
        print "FAIL - $name: unwanted '$needle' in: ${COMPADDED[*]}"
        fail=1
      else
        print "ok - $name"
      fi
    }
    assert_flag() {
      local name=$1 actual=$2
      if [[ $actual == 1 ]]; then
        print "ok - $name"
      else
        print "FAIL - $name"
        fail=1
      fi
    }

    typeset -ga words
    typeset -g CURRENT service PREFIX="" _matcher="" curcontext=:complete:artisan:

    reset_recording
    words=(artisan "") CURRENT=2
    _artisan || true
    assert_contains "command list offers app:sync" "app:sync"
    assert_contains "command list offers migrate" "migrate"

    reset_recording
    words=(artisan app:sync "") CURRENT=3
    _artisan || true
    assert_contains "positional value extracted from source" "github"
    assert_contains "option listed" "--mode="

    reset_recording
    words=(artisan app:sync --mode=) CURRENT=3
    _artisan || true
    assert_contains "inline option value" "--mode=fast"

    reset_recording
    words=(artisan app:sync --mode=f) CURRENT=3 PREFIX=--mode=f
    _artisan || true
    assert_contains "typed value keeps its prefix match" "--mode=fast"
    assert_lacks "typed value drops what cannot match" "--mode=slow"

    reset_recording
    words=(artisan app:sync --mode=F) CURRENT=3 PREFIX=--mode=F _matcher='m:{a-z}={A-Z}'
    _artisan || true
    assert_contains "a matcher widens the filter" "--mode=fast"
    PREFIX="" _matcher=""

    reset_recording
    zstyle ':completion:*:values' matcher 'm:{a-z}={A-Z}'
    words=(artisan app:sync --mode=F) CURRENT=3 PREFIX=--mode=F
    _artisan || true
    assert_contains "a per-tag matcher widens the filter" "--mode=fast"
    zstyle -d ':completion:*:values' matcher
    PREFIX=""

    reset_recording
    words=(artisan app:sync --path=) CURRENT=3
    _artisan || true
    assert_flag "FILES directive falls back to _files" $FILES_CALLED

    reset_recording
    words=(artisan -) CURRENT=2
    _artisan || true
    assert_contains "global option offered before the command" "-vvv"

    reset_recording
    words=(artisan --env testing "") CURRENT=4
    _artisan || true
    assert_contains "command list after leading global options" "app:sync"

    reset_recording
    words=(php artisan -n app:sync "") CURRENT=5 service=php
    _artisan_php_wrapper || true
    assert_contains "args after a leading global option" "github"

    reset_recording
    words=(php artisan app:sync "") CURRENT=4 service=php
    _artisan_php_wrapper || true
    assert_contains "php wrapper delegates to artisan" "github"

    reset_recording
    words=(php script.php) CURRENT=2 service=php
    _artisan_php_wrapper || true
    assert_flag "non-artisan php falls back to previous completer" $PREV_PHP_CALLED

    SHIMS={{quote(shim_fixture)}}
    SAIL=$SHIMS/sail
    typeset -ga nophp
    for d in $path; do
      [[ -x $d/php ]] || nophp+=$d
    done
    assert_output() {
      local name=$1 want=$2 got=$3
      if [[ $got == "$want" ]]; then
        print "ok - $name"
      else
        print "FAIL - $name: got '$got', want '$want'"
        fail=1
      fi
    }

    assert_output "artisan runs the resolved php from a subdirectory" \
      "$(<$SHIMS/list.json)" "$(builtin cd -q app && artisan 2>&1)"
    assert_output "artisan runs ARTISAN_PHP_COMMAND in the project with every word kept" \
      "$PROJ"$'\n'-n$'\n'artisan$'\n''a b'$'\n'$'\n'--x=1 \
      "$(builtin cd -q app && ARTISAN_PHP_COMMAND="${(q)SHIMS}/bin/argv -n" artisan 'a b' '' --x=1 2>&1)"
    assert_output "artisan passes paths typed in a subdirectory relative to the project" \
      "$PROJ"$'\n'artisan$'\n'app/Console/Commands$'\n'--path=database/migrations$'\n'Console \
      "$(builtin cd -q app && ARTISAN_PHP_COMMAND="${(q)SHIMS}/bin/argv" artisan Console/Commands --path=../database/migrations Console 2>&1)"
    assert_output "artisan keeps stdin" piped \
      "$(print -r -- piped | ARTISAN_PHP_COMMAND='sh -c cat stdin' artisan 2>&1)"
    assert_output "artisan runs through Sail without host php" \
      sail$'\n'"$SAIL"$'\n'php$'\n'artisan$'\n'--version \
      "$(builtin cd -q $SAIL/vendor && _ARTISAN_PHP_BIN= PATH=$SHIMS/sail-path:${(j.:.)nophp} artisan --version 2>&1)"
    assert_output "a binary without invocation falls back to host php, silently" \
      "$(<$SHIMS/list.json)" "$(_ARTISAN_COMP_BIN=$SHIMS/bin/old-artisan-comp artisan 2>&1)"
    unresolved=$(ARTISAN_PHP_COMMAND="'unclosed" artisan 2>&1)
    assert_output "an unresolvable command fails with its status" 1 $?
    [[ $unresolved == *ARTISAN_PHP_COMMAND* ]]
    assert_output "an unresolvable command names its cause" 0 $?
    cp -Rp $PROJ $WORK/made
    assert_output "make: opens what the command created" "$WORK/made/app/Made.php" \
      "$(builtin cd -q $WORK/made && ARTISAN_OPEN_ON_MAKE_EDITOR=echo ARTISAN_PHP_COMMAND="sh -c 'touch app/Made.php' make" artisan make:thing 2>&1)"

    if (( fail )); then
      print -u2 "zsh shim tests FAILED"
      exit 1
    fi
    print "zsh shim tests passed"

[doc("Static command definitions must equal `artisan list` of a real Laravel app, run through the configured php")]
parity app:
    ARTISAN_PARITY_APP={{quote(absolute_path(app))}} go test -count=1 -run Parity -v ./internal/discover

[doc("Complete against a real Laravel app, cold from sources and warm from php")]
smoke app: build
    #!/usr/bin/env bash
    set -euo pipefail
    bin={{quote(absolute_path(bin))}}
    app={{quote(absolute_path(app))}}
    scratch=$(mktemp -d)
    trap 'rm -rf "$scratch"' EXIT
    export ARTISAN_CACHE_DIR=$scratch/cache
    mkdir "$ARTISAN_CACHE_DIR"
    complete() {
      "$bin" complete --cwd "$app" --current "$@"
    }
    fail() {
      printf 'missing %s (%s) in:\n%s\n' "$1" "$2" "$3" >&2
      exit 1
    }
    line() {
      local what=$1 prefix=$2 out=$3 l
      while IFS= read -r l; do
        [[ $l == "$prefix"* ]] && return 0
      done <<<"$out"
      fail "$what" "$prefix" "$out"
    }
    has() {
      [[ $3 == *"$2"* ]] || fail "$1" "$2" "$3"
    }
    lacks() {
      local what=$1 prefix=$2 out=$3 l
      while IFS= read -r l; do
        if [[ $l == "$prefix"* ]]; then
          printf 'unexpected %s (%s) in:\n%s\n' "$what" "$prefix" "$out" >&2
          exit 1
        fi
      done <<<"$out"
    }
    defines() {
      local run=() word
      "$bin" invocation --cwd "$app" -- help "$1" >"$scratch/invocation" || exit
      while IFS= read -r -d '' word; do
        run+=("$word")
      done <"$scratch/invocation"
      (cd "${run[0]}" && "${run[@]:1}") >/dev/null 2>&1
    }
    config_publish=false
    if defines config:publish; then
      config_publish=true
    fi
    check() {
      local cmds
      cmds=$(complete 2 -- artisan "")
      for c in migrate make:model route:list config:show; do
        line "command" "$c"$'\t' "$cmds"
      done
      line "make:model options" $'--migration\t' "$(complete 3 -- artisan make:model "")"
      has "User model" "--model=User" "$(complete 3 -- artisan make:controller --model=)"
      has "migration file" "--path=database/migrations/" "$(complete 3 -- artisan migrate --path=)"
      line "cache store" $'redis\t' "$(complete 3 -- artisan cache:clear "")"
      line "config key" $'app.name\t' "$(complete 3 -- artisan config:show "")"
      has "package provider" '--provider=Laravel\Tinker\TinkerServiceProvider' "$(complete 3 -- artisan vendor:publish --provider=)"
      if "$config_publish"; then
        line "command" $'config:publish\t' "$cmds"
        line "framework config" $'broadcasting\t' "$(complete 3 -- artisan config:publish "")"
      else
        lacks "command" $'config:publish\t' "$cmds"
      fi
      line "global option" $'-vvv\t' "$(complete 3 -- artisan migrate -)"
      has "help format" "--format=json" "$(complete 3 -- artisan help --format=)"
      line "command after a global option" $'migrate\t' "$(complete 4 -- artisan --env testing "")"
      line "describe" "make:model - " "$("$bin" describe --cwd "$app" -- make:model)"
    }
    echo "cold, from sources"
    check
    "$bin" refresh --cwd "$app"
    report=$("$bin" doctor --cwd "$app")
    echo "$report"
    has "php refresh" "from php" "$report"
    runtime=$(grep '^runtime:' <<<"$report")
    if [[ $runtime == *" 0 values"* || -z $runtime ]]; then
      fail "runtime values from php" "runtime: N values, N > 0" "$report"
    fi
    echo "warm, from php"
    check
    echo "laravel smoke ok"

[doc("Build every release asset with its checksum into dist/, named by the targets the shims download")]
dist:
    #!/usr/bin/env bash
    set -euo pipefail
    rm -rf {{dist}}
    mkdir -p {{dist}}/bin {{dist}}/sum
    while read -r goos goarch target; do
      asset="artisan-comp-$target"
      GOOS=$goos GOARCH=$goarch CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "{{dist}}/bin/$asset" ./cmd/artisan-comp
      (cd {{dist}}/bin && sha256sum "$asset" > "../sum/$asset.sha256")
    done <<'TARGETS'
    linux amd64 x86_64-unknown-linux-musl
    linux arm64 aarch64-unknown-linux-musl
    darwin amd64 x86_64-apple-darwin
    darwin arm64 aarch64-apple-darwin
    TARGETS
    test "$({{dist}}/bin/artisan-comp-x86_64-unknown-linux-musl version)" = "$(<VERSION)"

[doc("Fail unless the tag names the version in VERSION")]
verify-tag tag:
    test {{quote(tag)}} = "v$(<VERSION)"

[doc("Run fmt-check before every commit")]
install-hooks:
    #!/usr/bin/env bash
    set -euo pipefail
    if git config --local core.hooksPath >/dev/null; then
      git config --local --unset core.hooksPath
    fi
    hook="$(git rev-parse --git-path hooks)/pre-commit"
    printf '#!/bin/sh\nexec just fmt-check\n' > "$hook"
    chmod +x "$hook"

[doc("Remove build outputs")]
clean:
    rm -rf bin {{dist}}

[doc("Show the version each release recipe would publish")]
release-preview:
    #!/usr/bin/env bash
    set -euo pipefail
    current=$(<VERSION)
    IFS=. read -r major minor patch <<<"$current"
    echo "Current: v$current"
    echo "  release-major: v$((major + 1)).0.0"
    echo "  release-minor: v${major}.$((minor + 1)).0"
    echo "  release-patch: v${major}.${minor}.$((patch + 1))"

_release bump:
    #!/usr/bin/env bash
    set -euo pipefail
    branch=$(git rev-parse --abbrev-ref HEAD)
    default=$(git rev-parse --abbrev-ref origin/HEAD | sed 's|^origin/||')
    if [ "$branch" != "$default" ]; then
        echo "not on the default branch '$default' (on '$branch')" >&2
        exit 1
    fi
    if [ -n "$(git status --porcelain)" ]; then
        echo "working tree is not clean" >&2
        exit 1
    fi
    just check
    IFS=. read -r major minor patch <VERSION
    case "{{bump}}" in
        major) next="$((major + 1)).0.0" ;;
        minor) next="${major}.$((minor + 1)).0" ;;
        patch) next="${major}.${minor}.$((patch + 1))" ;;
        *) echo "unknown bump kind: {{bump}}" >&2; exit 1 ;;
    esac
    echo "$next" > VERSION
    git add VERSION
    git commit -m "chore: bump to v${next}"
    git tag -a "v${next}" -m "v${next}"
    git push origin HEAD
    git push origin "v${next}"

[doc("Tag and push the next patch release")]
release-patch: (_release "patch")
[doc("Tag and push the next minor release")]
release-minor: (_release "minor")
[doc("Tag and push the next major release")]
release-major: (_release "major")
