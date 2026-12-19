<?php

namespace App\Console\Commands;

use Symfony\Component\Console\Attribute\Argument;
use Symfony\Component\Console\Attribute\Option;
use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Input\InputArgument;
use Symfony\Component\Console\Input\InputInterface;
use Symfony\Component\Console\Input\InputOption;
use App\Enums\Suit;

class Serve extends Command
{
    protected function configure(): void
    {
        $this->setName('app:serve')
            ->addArgument('host', InputArgument::OPTIONAL, 'Host', null, ['localhost', '0.0.0.0'])
            ->addOption('format', 'f', InputOption::VALUE_REQUIRED, 'Format', 'table', ['json', 'table']);
        $this->getDefinition()->addOption(new InputOption('color', null, InputOption::VALUE_REQUIRED, 'Color', null, ['red', 'blue']));
        $this->addOption('size', null, InputOption::VALUE_REQUIRED, 'Size', null, fn () => ['s', 'l']);
    }

    public function complete(CompletionInput $input, CompletionSuggestions $suggestions): void
    {
        if ($input->mustSuggestOptionValuesFor('format')) {
            $suggestions->suggestValues(['csv']);
        }
        if ($input->mustSuggestArgumentValuesFor('host')) {
            $suggestions->suggestValue('example.test');
        }
    }

    protected function execute(InputInterface $input, OutputInterface $output): int
    {
        if ($input->getOption('format') === 'yaml') {
            return 1;
        }
        return 0;
    }

    public function __invoke(
        #[Argument] string $target,
        #[Option(name: 'dry')] string $dryRun = 'no',
        #[Option] string $logLevel = 'info',
        #[Option('The zone', 'zone', null, ['eu', 'us'])] string $region = 'eu',
        #[Argument(suggestedValues: ['one', 'two'])] string $count = 'one',
        #[Option] ?Suit $suit = null,
    ): int
    {
        if ($target === 'prod' || $dryRun === 'yes' || $logLevel === 'debug') {
            return 1;
        }
        return 0;
    }
}
