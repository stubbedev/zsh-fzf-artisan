<?php

use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Completion\CompletionInput;
use Symfony\Component\Console\Completion\CompletionSuggestions;
use Symfony\Component\Console\Input\InputArgument;
use Symfony\Component\Console\Input\InputDefinition;
use Symfony\Component\Console\Input\InputOption;

class RetryCommand extends Command
{
    public function complete(CompletionInput $input, CompletionSuggestions $suggestions): void
    {
        if ($input->mustSuggestArgumentValuesFor('id')) {
            $suggestions->suggestValues([]);
        }
        if ($input?->mustSuggestOptionValuesFor('format')) {
            $suggestions->suggestValues(['json', 'txt']);
        }
    }
}

class RetryOnQueueCommand extends RetryCommand
{
    public function complete(CompletionInput $input, CompletionSuggestions $suggestions): void
    {
        parent::complete($input, $suggestions);
        if ($input->mustSuggestOptionValuesFor('queue')) {
            $suggestions->suggestValues([]);
        }
    }
}

class OpaqueCommand extends Command
{
    public function complete(CompletionInput $input, CompletionSuggestions $suggestions): void
    {
        $suggestions->suggestValues(match ($input->getCompletionName()) {
            'format' => ['json'],
            default => [],
        });
    }
}

class OpaqueParentCommand extends OpaqueCommand
{
    public function complete(CompletionInput $input, CompletionSuggestions $suggestions): void
    {
        parent::complete($input, $suggestions);
    }
}

function definition(): InputDefinition
{
    return new InputDefinition(
        [new InputArgument('id'), new InputArgument('other')],
        [new InputOption('format'), new InputOption('queue'), new InputOption('tag', true)],
    );
}

function commands(): array
{
    return [
        new Command('plain', definition()),
        new RetryCommand('retry', definition()),
        new RetryOnQueueCommand('retry:queue', definition()),
        new OpaqueCommand('opaque', definition()),
        new OpaqueParentCommand('opaque:parent', definition()),
    ];
}
