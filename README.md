# zsh-fzf-artisan

Run Laravel Artisan commands from anywhere in your project, with tab completion. [fzf](https://github.com/junegunn/fzf) is optional — works without it too.

## Demo

Tab through commands, then through the values your code actually accepts — pulled from your command sources and Laravel conventions, not just the option list:

```text
$ artisan config:show <Tab>
╭──────────────────────────────────────────────────────────────────╮
│ Artisan Args >                    ┌────────────────────────────┐  │
│ > app.name                        │ (config value to display)  │  │
│   app.timezone                    │                            │  │
│   database.default                └────────────────────────────┘  │
│   database.connections.mysql                                      │
│   cache.stores.redis                                              │
│   5/128 ─────────────────────────────────────────────────────────│
╰──────────────────────────────────────────────────────────────────╯

$ artisan test --filter=<Tab>        # test classes, test* / #[Test] / @test methods, Pest descriptions
$ artisan app:sync <Tab>             # 'github', 'gitlab' — the values handle() compares against
$ artisan migrate --path=<Tab>       # migration files    $ artisan route:list --method=<Tab>  # GET, POST, …
```

Without fzf the same candidates come through native zsh completion, filtered by prefix.

## What it does

- Type `artisan` instead of `php artisan`, from any subdirectory of your project
- Press `Tab` to complete commands, arguments, and options of every command: your app's, Laravel's own, and those of installed packages
- Completes the options every command shares (`--help`/`-h`, `-q`, `-v`/`-vv`/`-vvv`, `--env`, `--ansi`/`--no-ansi`, `-n`, `--silent`, `-V`), as the installed Symfony and Laravel define them, also before the command name: `artisan --env=testing mi<Tab>` still completes `migrate`
- Works without php on the host: command definitions are read from the PHP sources of the app, the framework and its packages; when php is there (on the host, or in a container through `ARTISAN_PHP_COMMAND` or Sail), `artisan list` refreshes them in the background
- Completes **argument and option values** by parsing the PHP source of the command, its parent classes and the files they use. Candidates come from:
  - values the code compares an argument or option against: `===`, `==`, `!==`, `in_array`, `array_search`, `match`, `switch`, string and integer literals alike, also inside the methods the value is passed to: the command's own and inherited methods, and those of the services and actions it calls (`app(SyncAction::class)->handle($source)`, `(new Importer)->run($type)`, `$this->gateway->connect($driver)` on a typed property or promoted constructor parameter, a typed `handle(Mailer $mailer)` parameter, `Importer::format($type)`)
  - dispatch tables: `isset(self::HANDLERS[$type])`, `array_key_exists($type, $this->drivers)`, `self::MAP[$type] ?? ...` offer the table's keys
  - class constants (same file, parents, or imported), properties, backed enums (`Enum::Case->value`, `->name`, `Enum::from()`/`tryFrom()`, `Enum::cases()`, `array_column`, `pluck`, `array_map(fn ($c) => $c->name, ...)`) and static methods that return such sets (`Enum::values()`)
  - values traced through variables, casts, ternaries, `trim`/`strtolower`/`Str::lower`, `explode`, `array_map`/`array_filter`/`collect()->map()` callbacks and `foreach`
  - validation rules: `'mode' => 'required|in:fast,slow'`, `Rule::in([...])`, `new In([...])`, `Rule::enum(Mode::class)`
  - prompts: `$this->option('env') ?? $this->choice('Which?', [...])`, `$this->components->choice()`, `anticipate()`, Laravel Prompts `select()`/`multiselect()`/`suggest()`, a prompt assigned to the variable when the option is missing, and `promptForMissingArgumentsUsing()`
  - Symfony: `complete()` overrides (`mustSuggestOptionValuesFor()` + `suggestValues([...])`), `suggestedValues` of `InputOption`/`InputArgument`/`addOption()`/`addArgument()` (arrays or closures returning them), `$input->getOption()`, and invokable commands' `#[Argument]`/`#[Option]` parameters with their `suggestedValues` and backed-enum types
  - closure commands in `routes/console.php`, including their typed parameters
- Completes well-known Laravel values by argument/option name, all parsed statically from your project:
  - model classes (`--model=`, `make:controller --parent=`), seeder classes (`db:seed --class=`, `--seeder=`), event classes (`make:listener --event=`, `event:list --event=`)
  - service providers of the app and of installed packages (`vendor:publish --provider=`) and publish tags (`vendor:publish --tag=`)
  - config keys, dotted (`config:show app.name`), framework config files (`config:publish`), and connection/store/disk/guard/password-broker names (`db` and `db:*` complete database connections, `queue:*` queue connections)
  - test names for `test --filter=` and `--exclude-filter=` (PHPUnit classes, `test*`/`#[Test]`/`@test` methods, and Pest `it`/`test`/`describe` descriptions), suites for `test --testsuite=` and `--exclude-testsuite=` (phpunit.xml), groups for `test --group=` (`#[Group]`/`@group`, and Pest's `->group()` on `it`/`test`/`describe` and on `uses()`/`pest()`, in a test file or with `->in()` in `Pest.php`; each with the number of tests in it)
  - migration file paths (`migrate --path=`), described as `ran, batch N`, `pending` or `skipped` when php can reach the database; table names from `Schema::create()` (`db:table`, `make:migration --table=`)
  - route names (`route:list --name=`) and URIs (`route:list --path=`), queue names from config/queue.php (`--queue=`, `queue:monitor`)
  - HTTP methods (`route:list --method=`), environments (`--env=`)
  - command names for `help`, namespaces for `list`, the formats Symfony can describe them in (`help --format=`, `list --format=`), and the shells Symfony ships scripts for (`completion`)
- Path-shaped options with no known values (`--path=`, `--file=`) fall back to zsh file completion instead of a dead tab
- Repeatable options (`migrate --path=`) allow fzf multi-select — pick several with `Tab`, accept with `Enter`
- Values that only exist once Laravel boots (`suggestedValues` closures, `complete()` overrides) are collected by the background refresh, with their descriptions, and served from the cache like the rest — see Runtime values below
- With fzf: fuzzy picker with descriptions; commands preview their arguments, options and defaults
- Without fzf: native zsh completion; the engine already drops the candidates that cannot match the typed word, so a large list (thousands of test names) stays fast
- Also completes `php artisan ...`, `sail artisan ...`, and `herd php artisan ...` — non-artisan uses keep their original completions
- Fish shim included (`artisan.fish`) — same engine, fish's own pager
- Automatically opens files created by `artisan make:` in your editor (optional)

## Requirements

- **zsh**, **curl** (or wget)
- **fzf** _(optional)_ — enables the fuzzy picker; falls back to standard zsh completion without it

Completions are powered by a prebuilt binary (`artisan-comp`) that the plugin downloads automatically in the background on first load — no toolchain needed. Prebuilt targets: Linux (x86_64, aarch64, static) and macOS (aarch64, x86_64). On other platforms, build it yourself with Go (`just build`, or `go build -o bin/artisan-comp ./cmd/artisan-comp` in the plugin directory); the plugin picks up `bin/artisan-comp` automatically.

### Install fzf (optional)

| OS | Command |
|----|---------|
| macOS | `brew install fzf` |
| Ubuntu/Debian | `sudo apt install fzf` |
| Arch | `sudo pacman -S fzf` |

## Installation

### Oh My Zsh

```sh
git clone https://github.com/stubbedev/zsh-fzf-artisan ~/.oh-my-zsh/custom/plugins/artisan
```

Then add `artisan` to the plugins list in your `~/.zshrc`:

```sh
plugins=(git artisan)
```

Reload your shell:

```sh
source ~/.zshrc
```

### Zinit

```sh
zinit light stubbedev/zsh-fzf-artisan
```

### Antigen

```sh
antigen bundle stubbedev/zsh-fzf-artisan
```

### Manual

```sh
git clone https://github.com/stubbedev/zsh-fzf-artisan ~/path/to/plugins/zsh-fzf-artisan
```

Add to your `~/.zshrc`:

```sh
source ~/path/to/plugins/zsh-fzf-artisan/artisan.plugin.zsh
```

### Fish

```sh
git clone https://github.com/stubbedev/zsh-fzf-artisan ~/path/to/zsh-fzf-artisan
ln -s ~/path/to/zsh-fzf-artisan/artisan.fish ~/.config/fish/conf.d/artisan.fish
```

Same completion engine and cache; candidates render in fish's native pager (no fzf involved). The binary is kept fresh by `update-binary.sh` in the background, and entering a project warms its cache as the zsh plugin does.

## Usage

```sh
# Run any artisan command from anywhere inside your Laravel project
artisan migrate
artisan make:controller UserController

# Press Tab to complete commands
artisan ma<Tab>        # shows make:* commands
artisan migrate:<Tab>  # shows migrate:* subcommands

# Press Tab to complete arguments and options
artisan list --<Tab>   # shows available options

# Press Tab to complete values
artisan app:sync <Tab>            # values handle() actually checks for
artisan app:sync --mode=<Tab>     # from a switch/match/in_array/enum
artisan make:controller --model=<Tab>  # classes in app/Models
artisan cache:clear <Tab>         # store names from config/cache.php
artisan db:seed --class=<Tab>     # classes in database/seeders
artisan config:show <Tab>         # dotted config keys (app.name, ...)
artisan test --filter=<Tab>       # test classes/methods/descriptions
artisan migrate --path=<Tab>      # migration files
artisan route:list --method=<Tab> # GET, POST, ...
```

## Configuration

### Open generated files in your editor

Set `ARTISAN_OPEN_ON_MAKE_EDITOR` and any file created by `artisan make:*` will automatically open:

```sh
# ~/.zshrc
export ARTISAN_OPEN_ON_MAKE_EDITOR="code"    # VS Code
export ARTISAN_OPEN_ON_MAKE_EDITOR="nvim"    # Neovim
export ARTISAN_OPEN_ON_MAKE_EDITOR="phpstorm" # PhpStorm
```

### Cache location

Caches live in `~/.cache/artisan` by default, honoring `XDG_CACHE_HOME`. Override with `ARTISAN_CACHE_DIR`:

```sh
# ~/.zshrc, before the plugin loads
export ARTISAN_CACHE_DIR=~/some/where/artisan
```

### Troubleshooting

`artisan-comp doctor` prints everything the completer knows — binary version, the php command in effect and where it came from, cache freshness, per-catalog counts, how many runtime values and migration statuses were collected, and why the last collection came up short:

```sh
~/.cache/artisan/bin/artisan-comp doctor --cwd /path/to/your/project
```

### Custom fzf flags

Set `ARTISAN_FZF_OPTS` to pass extra flags to the fzf picker (they override the defaults):

```sh
# ~/.zshrc
export ARTISAN_FZF_OPTS="--height=60% --preview-window=down:3:wrap"
```

### Completing an alias

If you alias artisan (e.g. `alias a=artisan`), register the completer for the alias too:

```sh
# ~/.zshrc (after the plugin loads)
compdef _artisan a
```

### PHP command (Docker, Sail)

The `artisan` command and the background refresh run the same php. The refresh runs it to list commands, collect runtime values and read migration statuses; a tab press never runs php. Which php, first match wins:

1. `ARTISAN_PHP_COMMAND`: a command line, split into words like a shell would (quotes and backslashes work), but nothing in it is expanded or evaluated: no variables, globs or command substitution. A relative program path is resolved against the project root, which is also the directory the command runs in.
2. `_ARTISAN_PHP_BIN`: a single php binary path. The plugins set it to the `php` on `PATH` when they load.
3. Sail, detected when there is no `php` on `PATH`, `docker` is, and `vendor/bin/sail` exists: runs `vendor/bin/sail php`.
4. `php`.

```sh
# ~/.zshrc
export ARTISAN_PHP_COMMAND="docker compose exec -T app php"
export ARTISAN_PHP_COMMAND="./vendor/bin/sail php"
```

The command is run as `<command> -d display_errors=stderr artisan list ...` from the project root; the `-d` keeps PHP notices and deprecations off standard output, where they would corrupt the JSON. `artisan` is relative to the working directory of the php it reaches. That is the project root on the host and in Sail's container. When a container's working directory is somewhere else, set `ARTISAN_PHP_PROJECT_DIR` to the project root as the container sees it; the command then runs `<command> -d display_errors=stderr /var/www/html/artisan ...`:

```sh
export ARTISAN_PHP_COMMAND="docker exec -i my-app php"
export ARTISAN_PHP_PROJECT_DIR=/var/www/html
```

The runtime collection feeds a script to php on standard input, so a `docker exec` command line needs `-i`; `docker compose exec` passes standard input on by default, and `-T` turns off the pseudo-terminal a background process has no use for. `artisan-comp doctor` prints the command in effect and where it came from.

The `artisan` command runs `<command> artisan ARGS...` (`<command> $ARTISAN_PHP_PROJECT_DIR/artisan ARGS...` when that is set) from the project root, without `-d display_errors=stderr`, with your terminal as its standard input and output, so `artisan tinker` and the prompts of `make:` commands work in Sail and other containers too; in a Sail project without php on the host, `artisan migrate` runs `vendor/bin/sail php artisan migrate`. Because the command runs from the root, an argument typed in a subdirectory that names an existing file or directory relative to it and looks like a path (it contains a `/` or an extension, or is `.` or `..`) is passed relative to the root instead, as is such a value after `=` in an option: `artisan test Unit/FooTest.php` in `tests/` runs `artisan test tests/Unit/FooTest.php`. A bare word such as a class name is never rewritten, nor is an option name or anything that does not exist relative to the current directory. It asks the binary for that command line (`artisan-comp invocation --cwd DIR -- ARGS...` prints the project root, the command's words and the arguments, each ended by a NUL byte) and runs it itself. Until the binary is downloaded, or with a binary that predates `invocation`, it runs `$_ARTISAN_PHP_BIN /path/to/artisan ARGS...` from the current directory.

### Runtime values

Some values only exist once Laravel boots: `suggestedValues` closures of options and arguments, `complete()` overrides, packages that compute them from config. When php works, the background refresh boots the application once, in a single php process, and asks every command's own completion for the values of each of its arguments and options. The script is sent to php on standard input; nothing is installed in your app. A command whose completion throws is recorded and skipped; one that kills php is skipped and the rest are collected by a new process (at most three); each process gets 30 seconds. The values, with the descriptions Symfony provides, are stored in the cache and offered after the values parsed from source and the well-known Laravel values, without duplicates. They are collected again whenever the command definitions are re-listed.

The same php process reads the migration statuses (`ran, batch N`, `pending`, `skipped`), shown as the descriptions of `migrate --path=` values. They are read again when `database/` changes and at most once a minute while you complete. When the database can't be reached there are simply no statuses; `doctor` shows the reason as a warning.

#### Live completion

Values that depend on the words typed before them, or that change between refreshes (failed job IDs, rows of a table), can only come from asking Laravel at the moment you press Tab. The runtime collection notes every argument and option whose completion is a closure but found nothing with no other words typed: one with a `suggestedValues` closure, or one a `complete()` override asks for by name (`$input->mustSuggestArgumentValuesFor('name')`, `mustSuggestOptionValuesFor`, also through `parent::complete()`); an override that reads its input any other way counts for every argument and option of its command; Tab on one of those, when the sources, the well-known values and the runtime values all find nothing, calls Laravel's `_complete` with the whole command line. That costs an artisan boot (~200-400ms) on those Tabs and nothing on the rest; results are cached for 60 seconds per command line, so repeated Tabs on the same line don't re-boot. Without php there are no runtime values, so nothing is ever asked live.

`ARTISAN_COMP_NATIVE` changes where it applies:

```sh
# ~/.zshrc
export ARTISAN_COMP_NATIVE=1  # also for values with no completion closure, whenever every cached source is empty
export ARTISAN_COMP_NATIVE=0  # never run php on Tab
```

`1`, `true` and `yes` mean always; `0`, `false` and `no` mean never; unset or empty is the default above. `artisan-comp doctor` shows the setting in effect.

## How it works

`artisan.plugin.zsh` ensures the `artisan-comp` binary exists — downloading the newest published release into `~/.cache/artisan/bin` in the background (see Releasing below for how the version is resolved) — and delegates completion requests to it. Nothing to configure. Binaries are built in CI for every platform on tag push (`.github/workflows/release.yml`); the plugin never compiles anything on your machine.

The binary:

- Finds `artisan` by walking up the directory tree — no need to be in the project root
- Keeps one snapshot per project in `~/.cache/artisan`: the rendered command list, every command's definition, the values extracted from every command's sources, a project-wide catalog of well-known values (config keys, test names, migrations, models, providers, …), the runtime values Laravel's completion offered and the migration statuses. A tab press reads that one file and never parses, walks or boots anything; it takes about a millisecond
- Builds the snapshot without php: it reads the command classes of the app (any `Console` directory under `app/` or another PSR-4 root of `composer.json` (or the manifest `COMPOSER` names), such as `Modules/` or `src/`, plus classes registered in `bootstrap/app.php` or the console kernel), the closures of `routes/console.php`, Laravel's own commands and those of every package Laravel discovers (`vendor/composer/installed.json`) — signatures, `getArguments()`/`getOptions()`, Symfony's `configure()`, `#[AsCommand]` — with [phpkit](https://github.com/stubbedev/phpkit), resolving classes through Composer's autoloader. The first tab in a new project is served from that, even before php ran
- Refreshes in the background, at most once every three seconds per project and never while another refresh runs: `artisan list --format=json` replaces the static definitions when php is available (tried again every five minutes when it fails), and each part is rebuilt only when its sources changed — command sources (Console dirs, including which ones exist and where, so renaming or removing a module counts; the manifest and lock file, `composer.json` and `composer.lock` or the pair named by `COMPOSER`; Composer's `installed.json` in the vendor directory Composer would use, from `COMPOSER_VENDOR_DIR`, `config.vendor-dir` or Composer's global config; `routes/console.php`, `bootstrap/`, `config/`, `.env`, `.git/HEAD`, and the exported environment variables that package command registration reads through `env()`, which take precedence over `.env` as in Laravel, and the variables that shape Composer's layout: `COMPOSER`, `HOME` and every `COMPOSER_*` and `XDG_*` variable; deleting, renaming or creating one of these files counts as a change) for the definitions, the exact files each extraction read for the values, and `config/`, `database/`, `app/Models`, `app/Providers`, `app/Events`, `routes/`, `phpunit.xml`, and the entries of the project root (for `.env.*`) for the catalog, plus `tests/` when the refresh follows a Tab on `artisan test` (the only command whose values come from it) or runs as `artisan-comp refresh`, so other Tabs skip a stat per test file. A rebuild re-parses only the files that changed since the last one; what it learned from the others is kept per file in the cache, with the files each result depended on. Editing a test never triggers an artisan re-list
- Completes position-aware: already-supplied positional arguments and already-typed options drop out of the suggestions; hidden commands are not listed but still complete
- Offers the options `artisan test` forwards to the test runner without declaring them: every option of the installed PHPUnit (`LONG_OPTIONS` of its argument parser, described from its help text) and Pest (its help text, value modes from its `InputOption`s), read from vendor sources at refresh; `artisan test`'s own options win on a name clash. Without either installed, it offers `--filter`, `--group`, `--exclude-group` and `--testsuite`
- Offers zsh file completion for path-shaped options with no known values, and fzf multi-select for repeatable options
- After a php listing, collects every command's runtime completion values and the migration statuses in one background php process (see Runtime values)
- Bridges to Laravel's `_complete` live for values only a completion closure can produce (or for every empty value with `ARTISAN_COMP_NATIVE=1`, never with `0`), consulted only when every cached source comes up empty (results cached for 60s per command line)

`artisan-comp describe --cwd DIR -- COMMAND` prints a command's arguments and options from the snapshot; the fzf preview uses it.

## Development

Tools come from the Nix flake (`nix develop`, or `direnv allow`). Every task is a recipe in the justfile (`just --list`). `just check` runs vet, lint, the Go tests, the shell shim tests and the build; `just install-hooks` enables the pre-commit format check.

Against a real Laravel app:

```sh
just smoke path/to/app                    # completions, cold and after a refresh
just parity path/to/app                   # static definitions == artisan list
ARTISAN_BENCH_APP=path/to/app just bench  # refresh and tab benchmarks
```

## Releasing (maintainers)

`just release-patch` (or `-minor`, `-major`) bumps `VERSION`, tags the commit `v<version>` and pushes both. CI cross-compiles static binaries for Linux (x86_64, aarch64) and macOS (aarch64, x86_64) and attaches them to the GitHub release.

Installed plugins track the newest GitHub release automatically — no `git pull` required to receive a new binary. The shim resolves the latest release tag (via the `releases/latest` redirect, throttled to once a day) and silently downloads the matching binary in the background on a subsequent shell; the update is checksum-verified and invisible to the user. `VERSION` is only a fallback used before the first successful lookup (fresh clone, offline, or `curl` unavailable). Changes to the plugin's own `.zsh` script still require updating the checkout.

Release binaries carry signed GitHub build provenance. To verify one:

```sh
gh attestation verify artisan-comp-x86_64-unknown-linux-musl --repo stubbedev/zsh-fzf-artisan
```

## License

MIT — see [LICENSE](LICENSE).
