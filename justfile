set shell := ["bash", "-euo", "pipefail", "-c"]

default:
    @just --list --unsorted

check: vet lint test test-shims build

vet:
    go vet ./...

lint:
    golangci-lint run

fmt:
    golangci-lint fmt

test:
    go test ./...

build:
    go build -trimpath -ldflags='-s -w' -o bin/artisan-comp ./cmd/artisan-comp

test-shims: build
    zsh tests/zsh/completion_test.zsh bin/artisan-comp
    fish -n artisan.fish
    sh -n update-binary.sh

bench:
    go test -run '^$' -bench . -benchmem ./...

install-hooks:
    git config core.hooksPath .githooks

clean:
    rm -rf bin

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

release-patch: (_release "patch")
release-minor: (_release "minor")
release-major: (_release "major")
