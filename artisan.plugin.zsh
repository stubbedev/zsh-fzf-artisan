#--------------------------------------------------------------------------
# Laravel artisan plugin for zsh with fzf integration
#--------------------------------------------------------------------------
#
# Adds an `artisan` shell command that finds and executes Laravel's artisan
# from anywhere within the project, plus tab completions.
#
# Completions are served by the artisan-comp binary. This script's job is to
# ensure the binary exists — it downloads the prebuilt release matching this
# checkout's version from GitHub in the background — and to hand its output
# to zsh/fzf. No local toolchain is needed; `git pull` upgrades everything.
# fzf is optional — falls back to native zsh completion when not available.

# Cache setup — user-overridable, XDG-aware. Exported so the binary (which
# reads the same env var) agrees with the shim on where the cache lives.
ARTISAN_CACHE_DIR="${ARTISAN_CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/artisan}"
export ARTISAN_CACHE_DIR
mkdir -p "$ARTISAN_CACHE_DIR"

# Downloaded binary lives under the (writable) cache dir — NOT the plugin dir,
# which is often read-only (Nix store, system oh-my-zsh, Homebrew). Writing it
# there is what left installs stuck on "downloading" forever.
typeset -g _ARTISAN_BIN_DIR="${ARTISAN_CACHE_DIR}/bin"

# Load zsh/datetime for $EPOCHSECONDS and strftime — used for cross-platform
# timestamp handling in the make: editor hook. Silent load.
zmodload -s zsh/datetime

# Cache fzf availability at load time — avoids a fork on every tab press.
# When absent, keep re-checking per tab (forks only while fzf is missing) and
# latch to a constant true once it appears, so installing fzf mid-session works.
if command -v fzf >/dev/null 2>&1; then
  _artisan_fzf_available() { return 0 }
else
  _artisan_fzf_available() {
    command -v fzf >/dev/null 2>&1 || return 1
    _artisan_fzf_available() { return 0 }
    return 0
  }
fi

# Resolve PHP binary at load time — completion subshells may have a stripped PATH
# (NixOS, Herd Lite, etc.) that doesn't include the same php as the interactive shell.
_ARTISAN_PHP_BIN="${_ARTISAN_PHP_BIN:-$(command -v php 2>/dev/null)}"
export _ARTISAN_PHP_BIN

# Per-$PWD artisan path cache — avoids directory walk on repeated calls.
typeset -gA _ARTISAN_FIND_CACHE

typeset -g _ARTISAN_PLUGIN_DIR="${${(%):-%N}:A:h}"
typeset -g _ARTISAN_COMP_BIN=""
typeset -g _ARTISAN_REPO="stubbedev/zsh-fzf-artisan"
typeset -g _ARTISAN_TAG=values

#--------------------------------------------------------------------------
# artisan-comp binary management
#--------------------------------------------------------------------------

# Resolves the newest published release tag from GitHub and caches it, so the
# binary tracks releases without a git pull. Uses the `releases/latest`
# redirect (no API token, no rate limit, no jq). Curl-only; wget users keep the
# VERSION floor. Silent and best-effort — a failed lookup just refreshes the
# timestamp so we retry no more than once per TTL.
function _artisan_refresh_latest() {
  local stamp="$ARTISAN_CACHE_DIR/latest.stamp"
  local old="" ots=0
  [[ -f "$stamp" ]] && read -r old ots <"$stamp"
  local url="" ver=""
  if command -v curl >/dev/null 2>&1; then
    url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
           "https://github.com/${_ARTISAN_REPO}/releases/latest" 2>/dev/null)"
  fi
  ver="${url##*/tag/v}"
  [[ "$ver" == "$url" ]] && ver=""   # no `/tag/v` in the URL → lookup failed
  # Keep the previous version on failure; only the timestamp throttles retries.
  [[ "$ver" == <->.<->.<-> ]] || ver="$old"
  print -r -- "$ver ${EPOCHSECONDS:-0}" >"$stamp" 2>/dev/null
}

# Sets REPLY to the binary version to run: the newest published release
# (cached, refreshed in the background at most once a day so startup never
# blocks on the network), falling back to the checkout's VERSION when no release
# has been resolved yet (fresh clone, offline, or curl absent).
function _artisan_wanted_version() {
  REPLY=""
  local stamp="$ARTISAN_CACHE_DIR/latest.stamp"
  local cached="" ts=0
  [[ -f "$stamp" ]] && read -r cached ts <"$stamp"
  if (( ${EPOCHSECONDS:-0} - ${ts:-0} >= 86400 )); then
    _artisan_refresh_latest &!
  fi
  if [[ -n "$cached" ]]; then
    REPLY="$cached"
    return 0
  fi
  IFS= read -r REPLY <"$_ARTISAN_PLUGIN_DIR/VERSION" 2>/dev/null
  [[ -n "$REPLY" ]]
}

function _artisan_locate_binary() {
  local c
  # Prefer the downloaded binary in the cache dir; then a local build in the
  # plugin's bin/ (`just build`, or platforms without a prebuilt release).
  for c in "$_ARTISAN_BIN_DIR/artisan-comp" "$_ARTISAN_PLUGIN_DIR/bin/artisan-comp"; do
    if [[ -x "$c" ]]; then
      _ARTISAN_COMP_BIN="$c"
      return 0
    fi
  done
  return 1
}

# Download the release binary for this platform in the background. A stamp
# file records the attempted version so a failing download (offline, release
# missing) is retried only after `git pull` changes the wanted version, or
# after the stamp is deleted.
function _artisan_ensure_binary() {
  _artisan_wanted_version || return 1
  local wanted=$REPLY

  if _artisan_locate_binary; then
    # The downloaded copy records its version in a stamp (fork-free); a local
    # build has none, so ask it once.
    local vfile="" have=""
    [[ "$_ARTISAN_COMP_BIN" == "$_ARTISAN_BIN_DIR/"* ]] && vfile="$_ARTISAN_BIN_DIR/.version"
    if [[ -n "$vfile" && -f "$vfile" ]]; then
      have="$(<$vfile)"
    else
      have=$("$_ARTISAN_COMP_BIN" version 2>/dev/null)
      [[ -n "$have" && -n "$vfile" ]] && print -r -- "$have" >"$vfile" 2>/dev/null
    fi
    # Match → keep it. Mismatch → fall through and (re)download into the cache.
    [[ "$have" == "$wanted" ]] && return 0
  fi

  # The stamp throttles retries so a failing download isn't re-attempted on
  # every tab press. It is NOT a permanent block: failures are often transient
  # (offline, release not published yet), so retry once the TTL lapses. This
  # self-heals without a git pull. Success (below) deletes the stamp outright.
  local stamp="$ARTISAN_CACHE_DIR/download.stamp"
  if [[ -f "$stamp" ]]; then
    local sver sts
    read -r sver sts <"$stamp"
    (( ${EPOCHSECONDS:-0} - ${sts:-0} < 3600 )) && [[ "$sver" == "$wanted" ]] && return 1
  fi

  local target
  case "$OSTYPE:$(uname -m)" in
    darwin*:arm64|darwin*:aarch64) target="aarch64-apple-darwin" ;;
    darwin*:x86_64)                target="x86_64-apple-darwin" ;;
    linux*:arm64|linux*:aarch64)   target="aarch64-unknown-linux-musl" ;;
    linux*:x86_64|linux*:amd64)    target="x86_64-unknown-linux-musl" ;;
    *) return 1 ;;
  esac

  print -r -- "$wanted ${EPOCHSECONDS:-0}" >"$stamp"
  # Silent, background, best-effort: the user never sees the update happen.
  (
    local base="https://github.com/${_ARTISAN_REPO}/releases/download/v${wanted}/artisan-comp-${target}"
    local dest="$_ARTISAN_BIN_DIR/artisan-comp"
    local tmp="$_ARTISAN_BIN_DIR/.artisan-comp.$$.$RANDOM"
    local sum="$tmp.sha256"
    mkdir -p "$_ARTISAN_BIN_DIR"

    local fetch
    if command -v curl >/dev/null 2>&1; then
      fetch() { curl -fsSL -o "$1" "$2" }
    elif command -v wget >/dev/null 2>&1; then
      fetch() { wget -qO "$1" "$2" }
    else
      exit 1
    fi

    { fetch "$tmp" "$base" && fetch "$sum" "${base}.sha256" } || { rm -f "$tmp" "$sum"; exit 1 }

    # Verify the SHA-256 published alongside the binary before trusting it.
    # Refuse (rather than install unverified) if no checksum tool is available.
    local expected actual
    expected="${$(<"$sum")%% *}"
    if command -v sha256sum >/dev/null 2>&1; then
      actual="$(sha256sum "$tmp")"; actual="${actual%% *}"
    elif command -v shasum >/dev/null 2>&1; then
      actual="$(shasum -a 256 "$tmp")"; actual="${actual%% *}"
    fi
    rm -f "$sum"
    if [[ -z "$expected" || -z "$actual" || "$actual" != "$expected" ]]; then
      rm -f "$tmp"
      exit 1
    fi

    chmod +x "$tmp"
    # Only install a binary that also runs and reports the expected version.
    if [[ "$("$tmp" version 2>/dev/null)" == "$wanted" ]]; then
      mv -f "$tmp" "$dest"
      print -r -- "$wanted" >"$_ARTISAN_BIN_DIR/.version"
      rm -f "$stamp"
    else
      rm -f "$tmp"
    fi
  ) &>/dev/null &!
  return 1
}

_artisan_ensure_binary

#--------------------------------------------------------------------------
# artisan command wrapper
#--------------------------------------------------------------------------

# Sets REPLY to the absolute artisan path. Returns 0 on success, 1 if not found.
# Cached per $PWD — directory walk only runs once per location per session.
# Re-validates the cached path on each hit to handle moves/deletes.
function _artisan_find() {
  if [[ "${+_ARTISAN_FIND_CACHE[$PWD]}" == "1" ]]; then
    REPLY="${_ARTISAN_FIND_CACHE[$PWD]}"
    if [[ -z "$REPLY" || -f "$REPLY" ]]; then
      [[ -n "$REPLY" ]] && return 0 || return 1
    fi
  fi
  local dir=.
  until [[ $dir -ef / ]]; do
    if [[ -f "$dir/artisan" ]]; then
      REPLY="${dir}/artisan"
      REPLY="${REPLY:A}"  # absolutize via :A — resolves . and .. without forking
      _ARTISAN_FIND_CACHE[$PWD]="$REPLY"
      return 0
    fi
    dir+=/..
  done
  _ARTISAN_FIND_CACHE[$PWD]=""
  REPLY=""
  return 1
}

#--------------------------------------------------------------------------
# background pre-warm on directory change
#--------------------------------------------------------------------------

# The first `artisan <Tab>` in a project has no cache to serve, so it would
# otherwise block on `php artisan list`. Kick a background build when entering a
# project so that first tab is warm instead. Gated to once per project root per
# shell; the binary itself skips the php run when the cache is already fresh, so
# re-entering a warm project only costs a cheap stat walk.
typeset -gA _ARTISAN_WARMED

function _artisan_prewarm() {
  [[ -n "$_ARTISAN_COMP_BIN" ]] || _artisan_locate_binary || return
  _artisan_find || return
  local root="${REPLY:h}"
  [[ -n "${_ARTISAN_WARMED[$root]:-}" ]] && return
  _ARTISAN_WARMED[$root]=1
  "$_ARTISAN_COMP_BIN" refresh --cwd "$root" --current 2 -- artisan "" &>/dev/null &!
}

autoload -Uz add-zsh-hook 2>/dev/null && add-zsh-hook chpwd _artisan_prewarm
# Warm the directory the shell started in, too.
_artisan_prewarm

function _artisan_run() {
  local artisan_path=$1
  shift
  if [[ -n "$_ARTISAN_COMP_BIN" ]] || _artisan_locate_binary; then
    local out
    out=$("$_ARTISAN_COMP_BIN" invocation --cwd "$PWD" -- "$@" 2>/dev/null)
    local st=$?
    if (( st == 0 )); then
      local -a run=("${(@0)${out%$'\0'}}")
      ( builtin cd -q -- "$run[1]" && exec "${(@)run[2,-1]}" )
      return
    fi
    if (( st != 2 )); then
      "$_ARTISAN_COMP_BIN" invocation --cwd "$PWD" -- "$@" >/dev/null
      return $st
    fi
  fi
  "${_ARTISAN_PHP_BIN:-php}" "$artisan_path" "$@"
}

function artisan() {
  _artisan_find || {
    >&2 echo "zsh-artisan: artisan not found. Are you in a Laravel directory?"
    return 1
  }
  local artisan_path=$REPLY

  # Use $EPOCHSECONDS (no fork) when zsh/datetime is loaded, else fall back to date.
  local artisan_start_time=${EPOCHSECONDS:-$(date +%s)}

  _artisan_run "$artisan_path" "$@"

  local artisan_exit_status=$?

  if [[ ${1-} = "make:"* && -n "${ARTISAN_OPEN_ON_MAKE_EDITOR-}" ]]; then
    local project_dir=${artisan_path:h}
    # BSD find (macOS) does not support GNU's -newermt flag. Cross-platform fix:
    # create a temp reference file stamped to artisan_start_time and use -newer.
    local ref time_str
    ref=$(mktemp) && {
      # strftime is a fork-free zsh builtin from zsh/datetime. Fall back to date
      # with the appropriate platform flag if the module was not loaded.
      if strftime -s time_str '%Y%m%d%H%M.%S' "$artisan_start_time" 2>/dev/null; then
        touch -t "$time_str" "$ref" 2>/dev/null
      elif [[ "$OSTYPE" == "darwin"* ]]; then
        touch -t "$(date -r "$artisan_start_time" +%Y%m%d%H%M.%S)" "$ref" 2>/dev/null
      else
        touch -d "@$artisan_start_time" "$ref" 2>/dev/null
      fi
      find "$project_dir/app" "$project_dir/tests" "$project_dir/database" \
        -type f -newer "$ref" \
        -exec "$ARTISAN_OPEN_ON_MAKE_EDITOR" {} \; 2>/dev/null
      rm -f "$ref"
    }
  fi

  return $artisan_exit_status
}

#--------------------------------------------------------------------------
# completions
#--------------------------------------------------------------------------

# Present tab-separated "name\tdescription" items as completions.
# With fzf: opens fuzzy picker. Without fzf: falls back to zsh _describe.
# $4 = 1 allows multi-select (repeatable options — each pick a full token).
function _artisan_complete() {
  local prompt="$1" query="$2" items="$3" multi="${4:-0}"
  [[ -z "$items" ]] && return

  if _artisan_fzf_available; then
    # Commands preview their full definition (arguments, options, defaults)
    # from the engine's cache; values preview their description, as do
    # commands when the binary predates `describe`.
    local preview='echo {2..}'
    if [[ "$prompt" == "Artisan Command" || "$prompt" == "Artisan Namespace" ]]; then
      preview="${(q)_ARTISAN_COMP_BIN} describe --cwd ${(q)PWD} -- {1} 2>/dev/null || $preview"
    fi
    # With multi-select tab must keep its native toggle role; enter accepts.
    local -a flags
    if [[ "$multi" == 1 ]]; then
      flags=(--multi)
    else
      flags=(--bind='tab:accept')
    fi
    # ARTISAN_FZF_OPTS: user-supplied fzf flags, split shell-style; later
    # flags win in fzf, so these override the defaults above.
    local selected
    selected=$(fzf \
      --preview "$preview" \
      --preview-window=right:50%:wrap \
      --height=40% \
      --reverse \
      --prompt="$prompt > " \
      --delimiter=$'\t' \
      --with-nth=1 \
      "${flags[@]}" \
      ${(z)ARTISAN_FZF_OPTS} \
      --query="$query" \
      <<< "$items")
    if [[ -n "$selected" ]]; then
      local -a sels
      sels=("${(@f)selected}")
      sels=("${sels[@]%%$'\t'*}")
      if (( ${#sels} > 1 )); then
        # Multiple picks: insert them space-joined, unquoted (-Q) — each is
        # already a complete token like `--path=x`.
        compadd -Q -U -- "${(j: :)sels}"
      elif [[ "$sels[1]" == *= ]]; then
        # Suppress the auto-added space for options that take a value (end with =).
        compadd -S '' -U -- "$sels[1]"
      else
        compadd -U -- "$sels[1]"
      fi
    fi
  else
    local -a eq_names eq_descs reg_entries
    while IFS=$'\t' read -r name desc; do
      [[ -z "$name" ]] && continue
      if [[ "$name" == *= ]]; then
        eq_names+=("$name")
        eq_descs+=("${desc:-$name}")
      else
        reg_entries+=("${name//:/\\:}:${desc:-$name}")
      fi
    done <<< "$items"
    # Options ending with = need -S '' to suppress the auto-inserted trailing space.
    [[ ${#eq_names} -gt 0 ]] && compadd -S '' -d eq_descs -- "${eq_names[@]}"
    [[ ${#reg_entries} -gt 0 ]] && _describe -t "$_ARTISAN_TAG" "$prompt" reg_entries
  fi
}

function _artisan_filter() {
  reply=()
  _artisan_fzf_available && return 1
  [[ -n ${compstate[pattern_match]:-} || -n ${_comp_correct:-} || -o glob_complete ]] && return 1
  reply=(prefix "${(Q)${PREFIX:-}}")
  local tag_matcher
  if [[ -n ${_matcher:-} ]] || zstyle -s ":completion:${curcontext}:${_ARTISAN_TAG}" matcher tag_matcher; then
    reply[1]=subsequence
  fi
  return 0
}

function _artisan() {
  # The binary may have finished downloading since plugin load — or still be
  # missing, in which case (re)trigger the background download and offer
  # nothing rather than block the prompt. Hint once per session so a dead tab
  # isn't a mystery.
  if [[ -z "$_ARTISAN_COMP_BIN" ]] && ! _artisan_locate_binary; then
    _artisan_ensure_binary
    if (( ! ${+_ARTISAN_DOWNLOAD_HINTED} )); then
      typeset -g _ARTISAN_DOWNLOAD_HINTED=1
      (( $+functions[_message] )) && _message "artisan completions: binary not ready yet (downloading in background)"
    fi
    return 1
  fi

  if _artisan_filter; then
    local -x _ARTISAN_COMP_MATCH=$reply[1] _ARTISAN_COMP_WORD=$reply[2]
  fi
  local out
  if ! out=$("$_ARTISAN_COMP_BIN" complete --cwd "$PWD" --current "$CURRENT" -- "${words[@]}" 2>/dev/null); then
    # Most common cause when the binary is present but fails: no php on PATH.
    # php may have been installed after plugin load — re-resolve and retry once.
    if [[ -z "$_ARTISAN_PHP_BIN" ]]; then
      _ARTISAN_PHP_BIN="$(command -v php 2>/dev/null)"
      export _ARTISAN_PHP_BIN
      [[ -n "$_ARTISAN_PHP_BIN" ]] && \
        out=$("$_ARTISAN_COMP_BIN" complete --cwd "$PWD" --current "$CURRENT" -- "${words[@]}" 2>/dev/null)
    fi
    if [[ -z "$out" ]]; then
      if [[ -z "$_ARTISAN_PHP_BIN" ]] && (( ! ${+_ARTISAN_PHP_HINTED} )); then
        typeset -g _ARTISAN_PHP_HINTED=1
        (( $+functions[_message] )) && _message "artisan completions: php not found in PATH"
      fi
      return 1
    fi
  fi

  # First line is the prompt title (optionally prefixed "MULTI\t"), the rest
  # are "candidate\tdescription" items.
  local prompt="${out%%$'\n'*}"
  local items="${out#*$'\n'}"
  [[ -z "$out" || -z "$items" || "$items" == "$out" ]] && return 0

  local multi=0
  if [[ "$prompt" == MULTI$'\t'* ]]; then
    multi=1
    prompt="${prompt#MULTI$'\t'}"
  fi

  # File-path fallback: the engine found a path-shaped option with no known
  # values — complete files. compset strips an inline `--opt=` prefix first.
  if [[ "$items" == "__ARTISAN_FILES__"* ]]; then
    compset -P '*='
    _files
    return
  fi

  local last_word=$words[-1]
  if (( CURRENT == 2 )); then
    [[ $last_word = "artisan" || -z $last_word ]] && last_word=$words[-2]
    [[ $last_word = "artisan" ]] && last_word=""
  fi
  _artisan_complete "$prompt" "$last_word" "$items" "$multi"
}

compdef _artisan artisan

# ./artisan — zsh strips path prefix for basename lookup, but register explicitly as fallback.
compdef _artisan './artisan'

# Retain whatever completer php/sail already had, so non-artisan uses
# (`php script.php`, `sail up`) keep their original completions instead of
# being demoted to plain file completion.
typeset -gA _ARTISAN_PREV_COMPS
() {
  local c
  for c in php sail herd; do
    if [[ -n "${_comps[$c]:-}" && "${_comps[$c]}" != _artisan_php_wrapper ]]; then
      _ARTISAN_PREV_COMPS[$c]="${_comps[$c]}"
    fi
  done
}

# `php artisan ...` — find artisan in the word list and delegate.
function _artisan_php_wrapper() {
  local artisan_idx=0 i
  for (( i = 2; i <= ${#words}; i++ )); do
    if [[ "${words[$i]}" == "artisan" || "${words[$i]}" == *"/artisan" ]]; then
      artisan_idx=$i
      break
    fi
  done

  if (( artisan_idx > 0 )); then
    if (( CURRENT > artisan_idx )); then
      words=("artisan" "${words[@]:$artisan_idx}")
      (( CURRENT -= artisan_idx - 1 ))
      _artisan
    fi
    return
  fi

  # Not an artisan invocation — hand back to the displaced completer.
  local prev="${_ARTISAN_PREV_COMPS[$service]:-}"
  if [[ -n "$prev" ]]; then
    "$prev"
  else
    _default
  fi
}
compdef _artisan_php_wrapper php

# `sail artisan ...` / `herd php artisan ...` — same word-scan delegation.
compdef _artisan_php_wrapper sail
compdef _artisan_php_wrapper herd
