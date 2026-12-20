<?php

use Illuminate\Contracts\Console\Kernel;
use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Command\LazyCommand;
use Symfony\Component\Console\Completion\CompletionInput;
use Symfony\Component\Console\Completion\CompletionSuggestions;

ini_set('display_errors', 'stderr');

$artisan = realpath($argv[1]);
$args = array_slice($argv, 2);
$skip = [];
foreach ($args as $arg) {
    if (str_starts_with($arg, '--skip=')) {
        $skip[substr($arg, 7)] = true;
    }
}

$emit = static function (array $record): void {
    while (ob_get_level() > 0) {
        ob_end_clean();
    }
    echo json_encode($record, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_INVALID_UTF8_SUBSTITUTE), "\n";
    ob_start();
};

ob_start();
define('LARAVEL_START', microtime(true));
require dirname($artisan).'/vendor/autoload.php';
$app = require dirname($artisan).'/bootstrap/app.php';
$kernel = $app->make(Kernel::class);
$kernel->bootstrap();

$suggest = static function ($command, array $tokens, int $current): array {
    $input = CompletionInput::fromTokens($tokens, $current);
    $input->bind($command->getDefinition());
    $suggestions = new CompletionSuggestions();
    $command->complete($input, $suggestions);
    $values = [];
    foreach ($suggestions->getValueSuggestions() as $suggestion) {
        $values[] = is_object($suggestion) && method_exists($suggestion, 'getValue')
            ? [(string) $suggestion->getValue(), (string) $suggestion->getDescription()]
            : [(string) $suggestion, ''];
    }

    return $values;
};

$handled = static function (ReflectionMethod $method) use (&$handled): ?array {
    $class = $method->getDeclaringClass();
    if ($class->getName() === Command::class) {
        return [];
    }
    $start = $method->getStartLine();
    $source = implode('', array_slice(file($method->getFileName()), $start - 1, $method->getEndLine() - $start + 1));
    $tokens = array_values(array_filter(
        token_get_all('<?php '.$source),
        static fn ($t): bool => ! is_array($t) || ! in_array($t[0], [T_OPEN_TAG, T_WHITESPACE, T_COMMENT, T_DOC_COMMENT], true),
    ));
    [$input, $suggestions] = array_map(static fn (ReflectionParameter $p): string => '$'.$p->getName(), $method->getParameters());
    $text = static fn ($t): string => is_array($t) ? $t[1] : $t;
    $at = static function (int $i, array $want) use ($tokens, $text): bool {
        foreach ($want as $offset => $expected) {
            if (! isset($tokens[$i + $offset]) || strcasecmp($text($tokens[$i + $offset]), $expected) !== 0) {
                return false;
            }
        }

        return true;
    };
    $kinds = ['mustsuggestargumentvaluesfor' => 'argument', 'mustsuggestoptionvaluesfor' => 'option'];
    $out = [];
    $body = false;
    for ($i = 0, $n = count($tokens); $i < $n; $i++) {
        $t = $tokens[$i];
        if (! $body) {
            $body = $t === '{';
            continue;
        }
        if ($at($i, ['parent', '::', 'complete', '(', $input, ',', $suggestions, ')'])) {
            $parent = $class->getParentClass();
            $inherited = $parent === false ? [] : $handled($parent->getMethod('complete'));
            if ($inherited === null) {
                return null;
            }
            $out = array_replace_recursive($out, $inherited);
            $i += 7;
            continue;
        }
        if (is_array($t) && $t[0] === T_STRING && in_array(strtolower($t[1]), ['func_get_args', 'func_get_arg', 'get_defined_vars'], true)) {
            return null;
        }
        if ($text($t) !== $input) {
            continue;
        }
        $kind = $kinds[strtolower($text($tokens[$i + 2] ?? ''))] ?? null;
        $name = $tokens[$i + 4] ?? null;
        if ($kind === null || ! in_array($text($tokens[$i + 1] ?? ''), ['->', '?->'], true) || ! $at($i + 3, ['(']) || ! $at($i + 5, [')'])
            || ! is_array($name) || $name[0] !== T_CONSTANT_ENCAPSED_STRING || strpbrk($name[1], '\\$') !== false) {
            return null;
        }
        $out[$kind][substr($name[1], 1, -1)] = true;
        $i += 5;
    }

    return $out;
};

if (in_array('--values', $args, true) && class_exists(CompletionInput::class)) {
    $seen = [];
    foreach ($kernel->all() as $command) {
        $name = $command->getName();
        if ($name === null || isset($seen[$name]) || isset($skip[$name])) {
            continue;
        }
        $seen[$name] = true;
        $emit(['command', $name]);
        try {
            $command->mergeApplicationDefinition();
            $native = $command->getNativeDefinition();
            $answers = $handled(new ReflectionMethod($command instanceof LazyCommand ? $command->getCommand() : $command, 'complete'));
            $live = static fn (string $kind, $input): bool => $answers === null || isset($answers[$kind][$input->getName()])
                || (method_exists($input, 'hasCompletion') && $input->hasCompletion());
            $placeholders = [];
            foreach ($native->getArguments() as $argument) {
                $tokens = ['artisan', $name, ...$placeholders];
                $values = $suggest($command, $tokens, count($tokens));
                if ($values) {
                    $emit(['argument', $name, $argument->getName(), $values]);
                } elseif ($live('argument', $argument)) {
                    $emit(['live', 'argument', $name, $argument->getName()]);
                }
                $placeholders[] = '_';
            }
            foreach ($native->getOptions() as $option) {
                if (! $option->acceptValue()) {
                    continue;
                }
                $values = $suggest($command, ['artisan', $name, '--'.$option->getName().'='], 2);
                if ($values) {
                    $emit(['option', $name, $option->getName(), $values]);
                } elseif ($live('option', $option)) {
                    $emit(['live', 'option', $name, $option->getName()]);
                }
            }
        } catch (Throwable $e) {
            $emit(['error', $name, $e->getMessage()]);
        }
    }
}

if (in_array('--migrations', $args, true)) {
    $emit(['command', 'migrations']);
    try {
        $migrator = $app->make('migrator');
        $files = $migrator->getMigrationFiles(array_merge([$app->databasePath('migrations')], $migrator->paths()));
        $repository = $migrator->getRepository();
        $batches = $repository->repositoryExists() ? $repository->getMigrationBatches() : [];
        $pending = false;
        foreach ($files as $migration => $path) {
            if (isset($batches[$migration])) {
                $emit(['migration', $migration, 'ran', (int) $batches[$migration]]);
            } elseif (! $pending && method_exists($migrator, 'shouldSkip') && $migrator->shouldSkip($path)) {
                $emit(['migration', $migration, 'skipped', 0]);
            } else {
                $pending = true;
                $emit(['migration', $migration, 'pending', 0]);
            }
        }
    } catch (Throwable $e) {
        $emit(['error', 'migrations', $e->getMessage()]);
    }
}

$emit(['done']);
