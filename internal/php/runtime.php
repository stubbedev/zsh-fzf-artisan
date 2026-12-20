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
            $completes = (new ReflectionMethod($command instanceof LazyCommand ? $command->getCommand() : $command, 'complete'))
                ->getDeclaringClass()->getName() !== Command::class;
            $closure = static fn ($input): bool => $completes || (method_exists($input, 'hasCompletion') && $input->hasCompletion());
            $placeholders = [];
            foreach ($native->getArguments() as $argument) {
                $tokens = ['artisan', $name, ...$placeholders];
                $values = $suggest($command, $tokens, count($tokens));
                if ($values) {
                    $emit(['argument', $name, $argument->getName(), $values]);
                } elseif ($closure($argument)) {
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
                } elseif ($closure($option)) {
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
