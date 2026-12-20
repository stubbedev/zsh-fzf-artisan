# Agent instructions

## Literals

A rune or string literal appears only in a `const` declaration, never anywhere
else: not in expressions, function calls, `var` tables, struct literals, map
keys or tests. Each constant is declared once, in the package that owns it, and
every other package uses it:

- php-parser-go's `token.Char*` and `token.Text*` for characters, PHP words and
  the empty string (`token.TextNone`).
- `console` for Symfony and Laravel console names: commands, options, the
  Symfony input classes and attributes.
- `project` for the Laravel project layout, `autoload` for Composer's files.
- `phpsrc` for PHP functions and parameter names shared by several packages.
- `snapshot` for the record format of the cache file.

Tests take their inputs and expected outputs from files under the package's
`testdata` directory, read through `internal/casefile` and compared with
`internal/golden` (`go test ./internal/<package> -update` rewrites that
package's golden files).
`internal/literals` fails on any literal outside a `const` declaration.

## Development

Tools come from the Nix flake (`nix develop --command ...`). Every task is a
justfile recipe; `just check` runs vet, lint, tests, the shim tests and the
build.
